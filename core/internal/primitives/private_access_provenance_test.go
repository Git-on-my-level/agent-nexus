package primitives

import (
	"context"
	"database/sql"
)

func privateShadowHasTable(ctx context.Context, q privateShadowQuery, name string) (bool, error) {
	var exists bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM main.sqlite_schema WHERE type='table' AND name=?)`, name).Scan(&exists)
	return exists, err
}

func privateShadowProvenanceComplete(ctx context.Context, q privateShadowQuery) bool {
	var complete bool
	return q.QueryRowContext(ctx, `SELECT phase=3 FROM main.ra_private_migration`).Scan(&complete) == nil && complete
}

func privateShadowTombstones(ctx context.Context, q privateShadowQuery) string {
	if privateShadowProvenanceComplete(ctx, q) {
		return "main.ra_private_provenance_tombstones"
	}
	return "main.resource_access_tombstones"
}

func privateShadowScanProvenance(ctx context.Context, db *sql.DB, matcher *privateShadowMatcher) error {
	has, err := privateShadowHasTable(ctx, db, "ra_private_provenance_atoms")
	if err != nil || !has {
		return err
	}
	var cursor []any
	for {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		next, err := privateShadowProvenancePage(ctx, tx, matcher, cursor)
		if err == nil {
			err = tx.Commit()
		}
		_ = tx.Rollback()
		if err != nil || next == nil {
			return err
		}
		cursor = next
	}
}

func privateShadowProvenancePage(ctx context.Context, tx *sql.Tx, matcher *privateShadowMatcher, cursor []any) ([]any, error) {
	query := `SELECT source_kind,source_id,stored_ref,atom FROM main.ra_private_provenance_atoms`
	if cursor != nil {
		query += ` WHERE (source_kind,source_id,stored_ref)>(?,?,?)`
	}
	rows, err := tx.QueryContext(ctx, query+` ORDER BY source_kind,source_id,stored_ref LIMIT ?`, append(cursor, privateShadowChunk)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var kind, id, stored, atom string
	var next []any
	for rows.Next() {
		if err := rows.Scan(&kind, &id, &stored, &atom); err != nil {
			return nil, err
		}
		next = []any{kind, id, stored}
		found := map[denialTarget]bool{}
		matcher.match(found, kind, atom, false)
		for target := range found {
			if _, err := tx.ExecContext(ctx, privateShadowInsertMatch+`VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, kind, id, target.kind, target.id); err != nil {
				return nil, err
			}
		}
	}
	return next, rows.Err()
}
