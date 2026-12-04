package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type PrivateAccessCopyParityProgress struct {
	Phase     string `json:"phase"`
	Batches   int64  `json:"batches,omitempty"`
	Stage     int    `json:"stage,omitempty"`
	Input     int    `json:"input,omitempty"`
	Relation  string `json:"relation,omitempty"`
	Copied    int64  `json:"copied_bytes,omitempty"`
	Evaluated int64  `json:"evaluated,omitempty"`
	Decisions int64  `json:"decisions,omitempty"`
	Complete  bool   `json:"complete"`
}

type privateAccessCopySource struct {
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// RunPrivateAccessCopyParity keeps the source immutable. Its private staging
// workspace owns the migration, provenance and scan cursors across invocations.
func RunPrivateAccessCopyParity(ctx context.Context, source, state string, report func(PrivateAccessCopyParityProgress) error) error {
	source, err := canonicalPrivateAccessPath(source)
	if err != nil {
		return err
	}
	root, cleanup, err := privateAccessParityScratch(state)
	if err != nil {
		return err
	}
	defer cleanup()
	lock, err := acquireScopeProcessLock(filepath.Join(root, ".qualification.lock"))
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := stagePrivateAccessParitySource(ctx, source, root, report); err != nil {
		return err
	}
	if err := report(PrivateAccessCopyParityProgress{Phase: "workspace_migrations"}); err != nil {
		return err
	}
	ws, err := initializeWorkspace(ctx, root, workspaceInitOptions{offline: true})
	if err != nil {
		return err
	}
	defer ws.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ws.InitializePrivateAccessIndex(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	if _, err := ws.db.ExecContext(ctx, `UPDATE ra_private_control SET mode='compare' WHERE mode='off'`); err != nil {
		return err
	}
	if err := ws.drainPrivateAccessCopyParity(ctx, "provenance", ws.MaintainPrivateAccessProvenanceBatch, report); err != nil {
		return err
	}
	if err := ws.drainPrivateAccessCopyParity(ctx, "projection", ws.MaintainPrivateAccessBatch, report); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ws.preparePrivateAccessScratch(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	if err := ws.drainPrivateAccessCopyParity(ctx, "independent_projection", ws.MaintainPrivateAccessBatch, report); err != nil {
		return err
	}
	if err := ws.comparePrivateAccessCopyPages(ctx, report); err != nil {
		return err
	}
	result, err := ws.privateAccessCopyParityCounts(ctx)
	if err != nil {
		return err
	}
	return report(result)
}

func privateAccessParityScratch(state string) (string, func(), error) {
	if state == "" {
		root, err := os.MkdirTemp("", "anx-private-access-parity-")
		return root, func() { _ = os.RemoveAll(root) }, err
	}
	// An explicit scratch path is created once and identified by its source
	// record. Refuse any pre-existing ordinary workspace.
	state, err := filepath.Abs(state)
	if err != nil {
		return "", nil, err
	}
	if err := os.Mkdir(state, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", nil, err
	}
	state, err = canonicalPrivateAccessPath(state)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(state)
	if err != nil {
		return "", nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", nil, errors.New("parity state must be a private directory")
	}
	return state, func() {}, nil
}

func stagePrivateAccessParitySource(ctx context.Context, source, root string, report func(PrivateAccessCopyParityProgress) error) error {
	if err := checkPrivateAccessBackupSidecars(source); err != nil {
		return err
	}
	in, err := openPrivateAccessBackupFile(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	now := privateAccessCopySource{source, info.Size(), info.ModTime().UTC()}
	data, err := json.Marshal(now)
	if err != nil {
		return err
	}
	dbPath := NewLayout(root).DatabasePath
	record := filepath.Join(root, "source.json")
	saved, err := os.ReadFile(record)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if _, err := os.Lstat(dbPath); !errors.Is(err, os.ErrNotExist) {
			return errors.New("parity state already contains a workspace without a source record")
		}
		if err := writePrivateAccessCopyRecord(record, data); err != nil {
			return err
		}
	case err != nil:
		return err
	case string(saved) != string(data):
		return errors.New("parity source changed since the saved cursor")
	}
	if staged, err := os.Lstat(dbPath); err == nil {
		if !staged.Mode().IsRegular() || os.SameFile(info, staged) {
			return errors.New("parity copy must be a separate regular file")
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	partial := dbPath + ".partial"
	out, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if errors.Is(err, os.ErrExist) {
		out, err = openPrivateAccessBackupFile(partial)
		if err == nil {
			stat, statErr := out.Stat()
			out.Close()
			if statErr != nil || os.SameFile(info, stat) {
				return errors.New("unsafe partial parity copy")
			}
			out, err = os.OpenFile(partial, os.O_RDWR, 0600)
		}
	}
	if err != nil {
		return err
	}
	defer out.Close()
	offset, err := out.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if offset > info.Size() {
		return errors.New("partial parity copy is larger than the source")
	}
	if _, err := in.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	for offset < info.Size() {
		if err := report(PrivateAccessCopyParityProgress{Phase: "copy", Copied: offset}); err != nil {
			return err
		}
		n, err := io.CopyN(out, privateAccessBackupReader{ctx, in}, min(128<<20, info.Size()-offset))
		offset += n
		if err != nil {
			return err
		}
	}
	after, err := in.Stat()
	if err != nil || after.Size() != now.Size || !after.ModTime().Equal(now.Modified) {
		return errors.New("parity source changed while copying")
	}
	if err := checkPrivateAccessBackupSidecars(source); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(partial, dbPath)
}

func writePrivateAccessCopyRecord(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".source-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (w *Workspace) drainPrivateAccessCopyParity(ctx context.Context, phase string, batch func(context.Context) (bool, error), report func(PrivateAccessCopyParityProgress) error) error {
	var last time.Time
	for i := int64(0); ; i++ {
		if time.Since(last) >= time.Second {
			progress := PrivateAccessCopyParityProgress{Phase: phase, Batches: i}
			if err := w.db.QueryRowContext(ctx, `SELECT stage,input FROM ra_private_independent WHERE singleton=1`).Scan(&progress.Stage, &progress.Input); err != nil {
				return err
			}
			if err := report(progress); err != nil {
				return err
			}
			last = time.Now()
		}
		done, err := batch(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", phase, err)
		}
		if done {
			return nil
		}
	}
}

func (w *Workspace) privateAccessCopyParityCounts(ctx context.Context) (PrivateAccessCopyParityProgress, error) {
	result := PrivateAccessCopyParityProgress{Phase: "complete", Complete: true}
	tx, err := w.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var principals, sources int64
	if err := tx.QueryRowContext(ctx, `SELECT
(SELECT count(*) FROM ra_private_roots)+(SELECT count(*) FROM ra_private_closure)+
(SELECT count(*) FROM ra_private_spellings WHERE mode='selector'),
(SELECT count(DISTINCT actor_id) FROM agents WHERE actor_id<>'')+1`).Scan(&result.Evaluated, &principals); err != nil {
		return result, err
	}
	for _, table := range privateAccessScanTables {
		var count int64
		if table.name == "pm_records" {
			present, err := sqliteTableExists(ctx, tx, table.name)
			if err != nil {
				return result, err
			}
			if !present {
				continue
			}
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM `+quoteSQLiteIdent(table.name)).Scan(&count); err != nil {
			return result, err
		}
		sources += count
	}
	result.Decisions = principals * sources
	return result, tx.Commit()
}
