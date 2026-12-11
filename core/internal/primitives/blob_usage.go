package primitives

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"agent-nexus-core/internal/blob"
)

const blobUsageTotalsRowID = 1

// blobLedgerWritePlan sizes a blob before its write transaction. Whether it
// adds storage is decided inside that transaction (blobGrowthBytes).
type blobLedgerWritePlan struct {
	contentHash string
	sizeBytes   int64
}

type BlobUsageLedgerRebuildResult struct {
	CanonicalHashes    int64  `json:"canonical_hash_count"`
	MissingBlobObjects int64  `json:"missing_blob_objects"`
	BlobBytes          int64  `json:"blob_bytes"`
	BlobObjects        int64  `json:"blob_objects"`
	RebuiltAt          string `json:"rebuilt_at"`
}

// blobGrowthBytes is the storage growth of a planned blob write, measured
// from the ledger visible to q. In the write transaction this is
// authoritative: a blob counts until its ledger row exists in that
// transaction, whatever the backend already holds (an object stored by a
// concurrent upload that has not committed its ledger row is still unpaid).
func blobGrowthBytes(ctx context.Context, q quotaReader, p blobLedgerWritePlan) (int64, error) {
	if strings.TrimSpace(p.contentHash) == "" {
		return 0, nil
	}
	var present bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM blob_usage_ledger WHERE content_hash=?)`, p.contentHash).Scan(&present); err != nil {
		return 0, fmt.Errorf("query blob usage ledger entry: %w", err)
	}
	if present {
		return 0, nil
	}
	return p.sizeBytes, nil
}

// needsLedgerInsert is true even when the plan saw a ledger entry: plans are
// prepared before the write transaction, and a purge may have collected the
// blob and removed its entry since. The insert is idempotent.
func (p blobLedgerWritePlan) needsLedgerInsert() bool {
	return strings.TrimSpace(p.contentHash) != ""
}

func (s *Store) prepareBlobLedgerWritePlan(ctx context.Context, contentHash string, uploadBytes int64) (blobLedgerWritePlan, error) {
	contentHash = strings.TrimSpace(contentHash)
	if contentHash == "" {
		return blobLedgerWritePlan{}, nil
	}
	sizeBytes, found, err := s.lookupBlobLedgerEntry(ctx, contentHash)
	if err != nil {
		return blobLedgerWritePlan{}, err
	}
	if found {
		return blobLedgerWritePlan{contentHash: contentHash, sizeBytes: sizeBytes}, nil
	}

	if s.blob == nil {
		return blobLedgerWritePlan{}, fmt.Errorf("blob backend is not configured")
	}

	stat, err := s.blob.Stat(ctx, contentHash)
	if err == nil {
		return blobLedgerWritePlan{contentHash: contentHash, sizeBytes: stat.Bytes}, nil
	}
	if !errors.Is(err, blob.ErrBlobNotFound) {
		return blobLedgerWritePlan{}, fmt.Errorf("check blob existence: %w", err)
	}

	return blobLedgerWritePlan{
		contentHash: contentHash,
		sizeBytes:   uploadBytes,
	}, nil
}

func (s *Store) ensureBlobUsageLedgerInitialized(ctx context.Context) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("primitives store database is not initialized")
	}
	if s.blob == nil {
		return fmt.Errorf("blob backend is not configured")
	}

	var present int
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT 1 FROM blob_usage_totals WHERE id = ?`,
		blobUsageTotalsRowID,
	).Scan(&present); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("query blob usage totals: %w", err)
	}

	_, err := s.rebuildBlobUsageLedger(ctx, true)
	return err
}

func (s *Store) lookupBlobLedgerEntry(ctx context.Context, contentHash string) (int64, bool, error) {
	var sizeBytes int64
	err := s.db.QueryRowContext(
		ctx,
		`SELECT size_bytes FROM blob_usage_ledger WHERE content_hash = ?`,
		contentHash,
	).Scan(&sizeBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("query blob usage ledger entry: %w", err)
	}
	return sizeBytes, true, nil
}

func (s *Store) loadBlobUsageTotals(ctx context.Context) (blob.Usage, error) {
	if err := s.ensureBlobUsageLedgerInitialized(ctx); err != nil {
		return blob.Usage{}, err
	}

	var usage blob.Usage
	if _, scoped := accessScopeFrom(ctx); scoped {
		// Reader totals count each visible content hash once; quota enforcement
		// and ledger maintenance explicitly use canonical scope instead.
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes),0),COUNT(*) FROM blob_usage_ledger l WHERE EXISTS (SELECT 1 FROM artifacts a WHERE a.content_hash=l.content_hash)`).Scan(&usage.Bytes, &usage.Objects)
		return usage, err
	}

	err := s.db.QueryRowContext(
		ctx,
		`SELECT blob_bytes, blob_objects FROM blob_usage_totals WHERE id = ?`,
		blobUsageTotalsRowID,
	).Scan(&usage.Bytes, &usage.Objects)
	if errors.Is(err, sql.ErrNoRows) {
		return blob.Usage{}, fmt.Errorf("blob usage totals are not initialized")
	}
	if err != nil {
		return blob.Usage{}, fmt.Errorf("query blob usage totals: %w", err)
	}

	return usage, nil
}

func (s *Store) applyBlobLedgerWritePlanTx(ctx context.Context, tx *accessTx, plan blobLedgerWritePlan) error {
	if !plan.needsLedgerInsert() {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO blob_usage_ledger(content_hash, size_bytes, created_at, updated_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(content_hash) DO NOTHING`,
		plan.contentHash,
		plan.sizeBytes,
		now,
		now,
	)
	if err != nil {
		return fmt.Errorf("insert blob usage ledger entry: %w", err)
	}

	inserted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read blob usage ledger insert result: %w", err)
	}
	if inserted == 0 {
		return nil
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE blob_usage_totals
		    SET blob_bytes = blob_bytes + ?,
		        blob_objects = blob_objects + 1,
		        updated_at = ?
		  WHERE id = ?`,
		plan.sizeBytes,
		now,
		blobUsageTotalsRowID,
	); err != nil {
		return fmt.Errorf("update blob usage totals: %w", err)
	}

	return nil
}

func (s *Store) removeBlobLedgerEntryTx(ctx context.Context, tx *accessTx, contentHash string) error {
	contentHash = strings.TrimSpace(contentHash)
	if contentHash == "" {
		return nil
	}

	var sizeBytes int64
	err := tx.QueryRowContext(
		ctx,
		`SELECT size_bytes FROM blob_usage_ledger WHERE content_hash = ?`,
		contentHash,
	).Scan(&sizeBytes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("query blob ledger entry for removal: %w", err)
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM blob_usage_ledger WHERE content_hash = ?`, contentHash)
	if err != nil {
		return fmt.Errorf("delete blob usage ledger entry: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("read blob ledger delete rows: %w", err)
	}
	if n == 0 {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE blob_usage_totals
		    SET blob_bytes = blob_bytes - ?,
		        blob_objects = blob_objects - 1,
		        updated_at = ?
		  WHERE id = ?`,
		sizeBytes,
		now,
		blobUsageTotalsRowID,
	); err != nil {
		return fmt.Errorf("decrement blob usage totals: %w", err)
	}

	return nil
}

func (s *Store) RebuildBlobUsageLedger(ctx context.Context) (BlobUsageLedgerRebuildResult, error) {
	if s == nil || s.db == nil {
		return BlobUsageLedgerRebuildResult{}, fmt.Errorf("primitives store database is not initialized")
	}
	if s.blob == nil {
		return BlobUsageLedgerRebuildResult{}, fmt.Errorf("blob backend is not configured")
	}
	result, err := s.rebuildBlobUsageLedger(ctx, false)
	if err != nil {
		return result, err
	}
	if _, scoped := accessScopeFrom(ctx); scoped {
		hashes, e := listCanonicalBlobHashes(ctx, s.db)
		if e != nil {
			return BlobUsageLedgerRebuildResult{}, e
		}
		usage, e := s.loadBlobUsageTotals(ctx)
		if e != nil {
			return BlobUsageLedgerRebuildResult{}, e
		}
		result.CanonicalHashes = int64(len(hashes))
		result.BlobBytes = usage.Bytes
		result.BlobObjects = usage.Objects
		result.MissingBlobObjects = result.CanonicalHashes - usage.Objects
	}
	return result, nil
}

// rebuildBlobUsageLedger recomputes the ledger in its own write transaction.
// With onlyIfMissing it is the lazy bootstrap: the totals row is re-checked
// under the writer, so concurrent bootstraps run the rebuild once.
func (s *Store) rebuildBlobUsageLedger(ctx context.Context, onlyIfMissing bool) (BlobUsageLedgerRebuildResult, error) {
	ctx = CanonicalMaintenanceContext(ctx)
	var result BlobUsageLedgerRebuildResult
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		if onlyIfMissing {
			var present bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM blob_usage_totals WHERE id=?)`, blobUsageTotalsRowID).Scan(&present); err != nil {
				return fmt.Errorf("query blob usage totals: %w", err)
			}
			if present {
				return nil
			}
		}
		var err error
		result, err = s.rebuildBlobUsageLedgerTx(ctx, tx)
		return err
	})
	return result, err
}

// rebuildBlobUsageLedgerTx rebuilds inside tx. Canonical hashes are listed in
// the same write transaction, so a blob write committed by another writer can
// never be wiped by the clear below.
func (s *Store) rebuildBlobUsageLedgerTx(ctx context.Context, tx *accessTx) (BlobUsageLedgerRebuildResult, error) {
	ctx = CanonicalMaintenanceContext(ctx)
	if s.blob == nil {
		return BlobUsageLedgerRebuildResult{}, fmt.Errorf("blob backend is not configured")
	}
	hashes, err := listCanonicalBlobHashes(ctx, tx)
	if err != nil {
		return BlobUsageLedgerRebuildResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM blob_usage_ledger`); err != nil {
		return BlobUsageLedgerRebuildResult{}, fmt.Errorf("clear blob usage ledger: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM blob_usage_totals WHERE id = ?`, blobUsageTotalsRowID); err != nil {
		return BlobUsageLedgerRebuildResult{}, fmt.Errorf("clear blob usage totals: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var blobBytes, blobObjects, missingBlobObjects int64
	for _, contentHash := range hashes {
		stat, err := s.blob.Stat(ctx, contentHash)
		if errors.Is(err, blob.ErrBlobNotFound) {
			missingBlobObjects++
			continue
		}
		if err != nil {
			return BlobUsageLedgerRebuildResult{}, fmt.Errorf("inspect blob %s during rebuild: %w", contentHash, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO blob_usage_ledger(content_hash, size_bytes, created_at, updated_at) VALUES (?, ?, ?, ?)`, contentHash, stat.Bytes, now, now); err != nil {
			return BlobUsageLedgerRebuildResult{}, fmt.Errorf("insert blob usage ledger rebuild entry: %w", err)
		}
		blobBytes += stat.Bytes
		blobObjects++
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO blob_usage_totals(id, blob_bytes, blob_objects, rebuilt_at, updated_at) VALUES (?, ?, ?, ?, ?)`, blobUsageTotalsRowID, blobBytes, blobObjects, now, now); err != nil {
		return BlobUsageLedgerRebuildResult{}, fmt.Errorf("insert blob usage totals rebuild row: %w", err)
	}
	return BlobUsageLedgerRebuildResult{
		CanonicalHashes:    int64(len(hashes)),
		MissingBlobObjects: missingBlobObjects,
		BlobBytes:          blobBytes,
		BlobObjects:        blobObjects,
		RebuiltAt:          now,
	}, nil
}

func listCanonicalBlobHashes(ctx context.Context, q quotaReader) ([]string, error) {
	rows, err := q.QueryContext(
		ctx,
		`SELECT DISTINCT content_hash
		   FROM artifacts
		  WHERE TRIM(COALESCE(content_hash, '')) != ''
		  ORDER BY content_hash ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("query canonical blob hashes: %w", err)
	}
	defer rows.Close()

	hashes := make([]string, 0)
	for rows.Next() {
		var contentHash string
		if err := rows.Scan(&contentHash); err != nil {
			return nil, fmt.Errorf("scan canonical blob hash: %w", err)
		}
		hashes = append(hashes, contentHash)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate canonical blob hashes: %w", err)
	}

	return hashes, nil
}
