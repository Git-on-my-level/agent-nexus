package primitives

import (
	"context"
	"errors"
	"testing"
)

// Blob growth is decided by the ledger row visible to the write transaction,
// never by whether the backend already holds the object: a concurrent upload
// may have stored it without yet committing (and paying for) its ledger row.
func TestQuotaCountsBlobUntilLedgerRowExistsInTransaction(t *testing.T) {
	ctx, s := newBlobGCTestStore(t)
	s.quota = WorkspaceQuota{MaxBlobBytes: 1 << 40}
	const hash = "0000000000000000000000000000000000000000000000000000000000000abc"
	plan := blobLedgerWritePlan{contentHash: hash, sizeBytes: 100}
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		usage, ready, err := s.workspaceQuotaUsage(ctx, tx)
		if err != nil || !ready.storage {
			t.Fatalf("usage %+v ready %+v err %v", usage, ready, err)
		}
		s.quota.MaxBlobBytes = usage.storageBytes() + 50
		var violation *QuotaViolation
		if err := s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{}, plan); !errors.As(err, &violation) || violation.Projected-violation.Current != 100 {
			t.Fatalf("unledgered blob was not charged: %v", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO blob_usage_ledger(content_hash,size_bytes,created_at,updated_at) VALUES(?,100,'t','t')`, hash); err != nil {
			return err
		}
		if err := s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{}, plan); err != nil {
			t.Fatalf("ledgered blob charged again: %v", err)
		}
		return errors.New("rollback")
	})
	if err == nil || err.Error() != "rollback" {
		t.Fatal(err)
	}
}

// The first quota-enforced write bootstraps the blob ledger inside its own
// transaction: a failed mutation leaves no ledger rows behind.
func TestBlobLedgerBootstrapRollsBackWithMutation(t *testing.T) {
	ctx, s := newBlobGCTestStore(t)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM blob_usage_totals`); err != nil {
		t.Fatal(err)
	}
	s.quota = WorkspaceQuota{MaxBlobBytes: 1 << 40}
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		if err := s.checkWorkspaceWriteQuota(ctx, tx, 0, quotaWriteDelta{dbBytes: 1}, blobLedgerWritePlan{}); err != nil {
			return err
		}
		return errors.New("mutation failed")
	})
	if err == nil || err.Error() != "mutation failed" {
		t.Fatal(err)
	}
	var n int
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM blob_usage_totals`).Scan(&n); err != nil || n != 0 {
		t.Fatal("bootstrap escaped the failed mutation", n, err)
	}
	// Outside a write transaction the early pre-check defers to the in-tx check.
	if err = s.checkWorkspaceWriteQuota(ctx, nil, 0, quotaWriteDelta{dbBytes: 1}, blobLedgerWritePlan{}); err != nil {
		t.Fatal(err)
	}
	if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM blob_usage_totals`).Scan(&n); err != nil || n != 0 {
		t.Fatal("pre-check wrote the ledger", n, err)
	}
}
