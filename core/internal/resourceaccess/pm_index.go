package resourceaccess

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var independentPMWriter func(context.Context, *sql.Tx) (bool, error)

// RegisterIndependentPMWriter connects storage's optional matcher to PM
// schema installation. Storage registers it during package initialization.
func RegisterIndependentPMWriter(install func(context.Context, *sql.Tx) (bool, error)) {
	independentPMWriter = install
}

// InstallPMAccess runs on the schema/write connection. PM can also be used with
// a standalone database; only canonical workspaces have the authorization ledger.
// A record's complete body is parsed once at a write, never during point reads.
func InstallPMAccess(ctx context.Context, tx *sql.Tx, rebuild bool) error {
	var independent bool
	if independentPMWriter != nil {
		var err error
		independent, err = independentPMWriter(ctx, tx)
		if err != nil {
			return err
		}
	}
	var hasPM, legacy, workspace bool
	if err := tx.QueryRowContext(ctx, `SELECT
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='pm_records'),
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='resource_access_edges'),
EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='resource_access_epoch')`).Scan(&hasPM, &legacy, &workspace); err != nil {
		return err
	}
	if !hasPM || !legacy {
		if hasPM && workspace && !independent {
			return errors.New("workspace PM access writer is missing")
		}
		return nil
	}
	var installed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='access_pm_records_insert')`).Scan(&installed); err != nil {
		return err
	}
	if installed && !rebuild {
		return nil
	}
	// PM uses (kind,id) keys, while the historical privacy policy follows IDs
	// across kinds. Keep each contributor separately so replacing one row never
	// removes another row's private evidence for the shared ID.
	var externalEdges int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM pragma_table_info('resource_access_edges') WHERE name='ref_external'`).Scan(&externalEdges); err != nil {
		return err
	}
	statements := []string{
		`CREATE TABLE IF NOT EXISTS resource_access_pm_refs(kind TEXT NOT NULL,id TEXT NOT NULL,target_ref TEXT NOT NULL COLLATE NOCASE,PRIMARY KEY(kind,id,target_ref))`,
		`CREATE INDEX IF NOT EXISTS idx_access_pm_refs_source ON resource_access_pm_refs(id,target_ref)`,
	}
	statements = append(statements, PMRefEdgeStatements(externalEdges > 0)...)
	statements = append(statements,
		`DROP TRIGGER IF EXISTS access_pm_records_insert`,
		`DROP TRIGGER IF EXISTS access_pm_records_update`,
		`DROP TRIGGER IF EXISTS access_pm_records_delete`,
		`DELETE FROM resource_access_pm_refs`,
		`DELETE FROM resource_access_edges WHERE source_kind='pm'`,
	)
	insert := func(prefix, from string) string {
		body := prefix + "body"
		return `INSERT INTO resource_access_pm_refs SELECT ` + prefix + `kind,` + prefix + `id,j.value FROM ` + from + `json_each(` + ReferenceSQLAtoms(body, true) + `) j WHERE j.value<>''
 UNION SELECT ` + prefix + `kind,` + prefix + `id,CAST(j.atom AS TEXT) FROM ` + from + `json_tree(CASE WHEN json_valid(CAST(` + body + ` AS TEXT)) THEN CAST(` + body + ` AS TEXT) ELSE 'null' END) j WHERE j.atom IS NOT NULL ON CONFLICT DO NOTHING;`
	}
	clear := `DELETE FROM resource_access_pm_refs WHERE kind=OLD.kind AND id=OLD.id;`
	statements = append(statements,
		insert("r.", "pm_records r, "),
		`CREATE TRIGGER access_pm_records_insert AFTER INSERT ON pm_records BEGIN `+insert("NEW.", "")+` END`,
		`CREATE TRIGGER access_pm_records_update AFTER UPDATE OF kind,id,body ON pm_records BEGIN `+clear+insert("NEW.", "")+` END`,
		`CREATE TRIGGER access_pm_records_delete AFTER DELETE ON pm_records BEGIN `+clear+` END`,
	)
	// Even a write without reference atoms invalidates the request boundary.
	for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
		statements = append(statements, `CREATE TRIGGER IF NOT EXISTS access_epoch_pm_records_`+op+` AFTER `+op+` ON pm_records BEGIN UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1; END`)
	}
	for _, q := range statements {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("index PM authorization: %w", err)
		}
	}
	return nil
}

// PMRefEdgeStatements copies PM reference atoms into the central edge ledger.
// Externalized atoms are deleted by their original spelling, not the sentinel.
func PMRefEdgeStatements(external bool) []string {
	match := "target_ref=OLD.target_ref"
	if external {
		match = EdgeMatchesOriginalAtomSQL("target_ref", "ref_external", "OLD.target_ref")
	}
	insert := `INSERT INTO resource_access_edges(source_kind,source_id,target_ref) VALUES('pm',NEW.id,NEW.target_ref) ON CONFLICT DO NOTHING;`
	del := `DELETE FROM resource_access_edges WHERE source_kind='pm' AND source_id=OLD.id AND ` + match + ` AND NOT EXISTS(SELECT 1 FROM resource_access_pm_refs WHERE id=OLD.id AND target_ref=OLD.target_ref);`
	return []string{
		`DROP TRIGGER IF EXISTS access_pm_ref_insert`,
		`DROP TRIGGER IF EXISTS access_pm_ref_delete`,
		`DROP TRIGGER IF EXISTS access_pm_ref_update`,
		`CREATE TRIGGER access_pm_ref_insert AFTER INSERT ON resource_access_pm_refs BEGIN ` + insert + ` END`,
		`CREATE TRIGGER access_pm_ref_delete AFTER DELETE ON resource_access_pm_refs BEGIN ` + del + ` END`,
		`CREATE TRIGGER access_pm_ref_update AFTER UPDATE ON resource_access_pm_refs BEGIN ` + del + insert + ` END`,
	}
}
