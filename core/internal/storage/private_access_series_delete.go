package storage

import (
	"context"
	"errors"

	"agent-nexus-core/internal/resourceaccess"
)

// DeleteAdapterAccessHistory retires access history in the authorized
// adapter-delete transaction, after deleting live labels and before deleting
// the series definitions. History may outlive the canonical label rows.
func DeleteAdapterAccessHistory(ctx context.Context, tx *resourceaccess.Tx, adapter string) error {
	var legacy, private, independent bool
	if err := tx.QueryRowContext(ctx, `SELECT
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='resource_access_series_refs'),
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='ra_private_series_unknown')`).
		Scan(&legacy, &private); err != nil {
		return err
	}
	if !legacy && !private {
		return errors.New("series access history schema is missing")
	}
	if legacy {
		for _, table := range []string{"resource_access_series_refs", "resource_access_series_unknown"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+`
WHERE series IN (SELECT name FROM series_definitions WHERE adapter=?)`, adapter); err != nil {
				return err
			}
		}
	}
	if !private {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ra_private_series_unknown
WHERE series IN (SELECT name FROM series_definitions WHERE adapter=?)`, adapter); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT enabled FROM ra_private_independent WHERE singleton=1`).Scan(&independent); err != nil || !independent {
		return err
	}
	// The source key is json_array(series, labels). Include every label for
	// this series with a primary-key range, including labels removed earlier.
	// A comma is immediately below a dash in SQLite's binary text order.
	const ranges = `WITH prefixes(key) AS MATERIALIZED (
	SELECT '['||json_quote(name) FROM series_definitions WHERE adapter=?
)`
	if _, err := tx.ExecContext(ctx, ranges+`
DELETE FROM ra_private_provenance_atoms WHERE (source_kind,source_id,stored_ref) IN (
	SELECT a.source_kind,a.source_id,a.stored_ref
	FROM prefixes p CROSS JOIN ra_private_provenance_atoms a
	WHERE a.source_kind='series' AND a.source_id>=p.key||',' AND a.source_id<p.key||'-'
)`, adapter); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, ranges+`
DELETE FROM ra_private_matches WHERE (target_kind,target_id,source_kind,source_id) IN (
	SELECT m.target_kind,m.target_id,m.source_kind,m.source_id
	FROM prefixes p CROSS JOIN ra_private_matches m INDEXED BY ra_private_matches_source
	WHERE m.source_kind='series' AND m.source_id>=p.key||',' AND m.source_id<p.key||'-'
)`, adapter); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, ranges+`
INSERT INTO ra_private_refresh_closure
SELECT DISTINCT c.kind,c.id FROM prefixes p CROSS JOIN ra_private_closure c
WHERE c.kind='series' AND c.id>=p.key||',' AND c.id<p.key||'-'`, adapter)
	return err
}
