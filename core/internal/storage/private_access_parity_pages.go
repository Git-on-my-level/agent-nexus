package storage

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"time"
)

const privateAccessParityPageSize = 1024

const privateAccessParityPageSchema = `
DROP TABLE IF EXISTS ra_private_copy_parity;
CREATE TABLE IF NOT EXISTS ra_private_copy_parity_v2(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	epoch INTEGER NOT NULL,
	relation INTEGER NOT NULL DEFAULT 0,
	evaluated INTEGER NOT NULL DEFAULT 0,
	k1,k2,k3,k4
);
CREATE INDEX IF NOT EXISTS ra_private_copy_selector_cursor
ON ra_private_spellings(ref,is_ref,kind,id) WHERE mode='selector';`

func (w *Workspace) comparePrivateAccessCopyPages(ctx context.Context, report func(PrivateAccessCopyParityProgress) error) error {
	// Both owner relations already use their comparison keys. The released
	// selector has a ref-first covering index and the scratch copy installs
	// the same order on the private selector relation.
	if _, err := w.db.ExecContext(ctx, privateAccessParityPageSchema); err != nil {
		return err
	}
	var previous string
	var lastReport time.Time
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		done, progress, err := w.comparePrivateAccessCopyPage(context.WithoutCancel(ctx))
		if err != nil {
			return err
		}
		if progress.Relation != previous || time.Since(lastReport) >= time.Second {
			if err := report(progress); err != nil {
				return err
			}
			previous = progress.Relation
			lastReport = time.Now()
		}
		if done {
			return nil
		}
	}
}

func (w *Workspace) comparePrivateAccessCopyPage(ctx context.Context) (bool, PrivateAccessCopyParityProgress, error) {
	progress := PrivateAccessCopyParityProgress{Phase: "compare_relations"}
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return false, progress, err
	}
	defer tx.Rollback()
	epoch, err := privateAccessParityEpoch(ctx, tx)
	if err != nil {
		return false, progress, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_copy_parity_v2(singleton,epoch) VALUES(1,?)
ON CONFLICT(singleton) DO UPDATE SET epoch=excluded.epoch,relation=0,evaluated=0,k1=NULL,k2=NULL,k3=NULL,k4=NULL
WHERE epoch<>excluded.epoch`, epoch); err != nil {
		return false, progress, err
	}
	var relation int
	var key [4]any
	if err := tx.QueryRowContext(ctx, `SELECT relation,evaluated,k1,k2,k3,k4 FROM ra_private_copy_parity_v2 WHERE singleton=1`).
		Scan(&relation, &progress.Evaluated, &key[0], &key[1], &key[2], &key[3]); err != nil {
		return false, progress, err
	}
	if relation == len(privateAccessParityRelations) {
		if err := recordPrivateAccessParity(ctx, tx, epoch); err != nil {
			return false, progress, err
		}
		return true, progress, tx.Commit()
	}
	if relation < 0 || relation > len(privateAccessParityRelations) {
		return false, progress, fmt.Errorf("invalid copy parity relation %d", relation)
	}
	pair := privateAccessParityRelations[relation]
	progress.Relation = pair.name
	keyColumns := "kind,id,unconditional,owner"
	if pair.name == "selector" {
		keyColumns = "ref,is_ref,kind,id"
	}
	legacy, err := privateAccessParityPage(ctx, tx, pair.legacy, keyColumns, key)
	if err != nil {
		return false, progress, fmt.Errorf("read legacy %s parity: %w", pair.name, err)
	}
	independent, err := privateAccessParityPage(ctx, tx, pair.independent, keyColumns, key)
	if err != nil {
		return false, progress, fmt.Errorf("read independent %s parity: %w", pair.name, err)
	}
	if !reflect.DeepEqual(legacy, independent) {
		return false, progress, fmt.Errorf("private access %s parity mismatch after %d compared facts", pair.name, progress.Evaluated)
	}
	for _, fact := range legacy {
		progress.Evaluated += fact.count
	}
	if len(legacy) < privateAccessParityPageSize {
		relation++
		key = [4]any{}
	} else {
		key = legacy[len(legacy)-1].key
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_copy_parity_v2 SET relation=?,evaluated=?,k1=?,k2=?,k3=?,k4=?
WHERE singleton=1`, relation, progress.Evaluated, key[0], key[1], key[2], key[3]); err != nil {
		return false, progress, err
	}
	return false, progress, tx.Commit()
}

type privateAccessParityFact struct {
	key   [4]any
	count int64
}

func privateAccessParityPage(ctx context.Context, tx *sql.Tx, relation, columns string, after [4]any) ([]privateAccessParityFact, error) {
	// Count each run of identical facts once. The grouped cursor is a total
	// order shared by both projections, even if their physical keys differ.
	query := "SELECT " + columns + ",count(*) FROM (" + relation + ")"
	var args []any
	if after[0] != nil {
		query += " WHERE (" + columns + ")>(?,?,?,?)"
		args = append(args, after[:]...)
	}
	query += " GROUP BY " + columns + " ORDER BY " + columns + " LIMIT ?"
	rows, err := tx.QueryContext(ctx, query, append(args, privateAccessParityPageSize)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var page []privateAccessParityFact
	for rows.Next() {
		var fact privateAccessParityFact
		if err := rows.Scan(&fact.key[0], &fact.key[1], &fact.key[2], &fact.key[3], &fact.count); err != nil {
			return nil, err
		}
		for _, value := range fact.key {
			if value == nil {
				return nil, fmt.Errorf("invalid parity key for %s", columns)
			}
		}
		page = append(page, fact)
	}
	return page, rows.Err()
}
