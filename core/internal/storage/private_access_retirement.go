package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// privateAccessRetirementVersion is the private-access journal version of a
// workspace whose legacy resource_access_* ledger has been retired. It is a
// journal version in ra_private_migration, like 166 and 176, not a row in the
// migration registry. Builds that only know journal 176 refuse to open it.
const privateAccessRetirementVersion = 177

// privateAccessRetainedLegacy are the resource_access_* tables that outlive
// the drop: the shared authorization epoch, and the external atom bodies that
// card-update manifests and retained provenance atoms still reference.
var privateAccessRetainedLegacy = []string{"resource_access_atom_bodies", "resource_access_epoch"}

const privateAccessRetirementJournal = `
CREATE TABLE IF NOT EXISTS ra_private_retirement(
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	phase TEXT NOT NULL CHECK(phase IN ('fenced','draining','atoms','reclaim','complete')),
	database_before INTEGER NOT NULL,
	backup_id TEXT NOT NULL,
	backup_sha256 TEXT NOT NULL,
	backup_manifest_sha256 TEXT NOT NULL,
	snapshot_sha256 TEXT NOT NULL,
	atom_cursor BLOB,
	started_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	finished_at TEXT
);
CREATE TABLE IF NOT EXISTS ra_private_retirement_steps(
	object_name TEXT PRIMARY KEY,
	rows_deleted INTEGER NOT NULL DEFAULT 0,
	finished_at TEXT
) WITHOUT ROWID;`

// privateAccessLegacyObject is one sqlite_schema row the drop selector matched.
type privateAccessLegacyObject struct {
	Type, Name, Table, SQL string
	// Refs are the retired tables the object is defined on or names.
	Refs []string
}

// privateAccessDisposition is the classification of one matched object:
// retire (drop it) or replace (drop it and install DDL that names only the
// independent projection). An unclassified object aborts the drop.
type privateAccessDisposition struct {
	Object  privateAccessLegacyObject
	Retire  bool
	Replace []string // DDL installed in the fence transaction
	Reason  string
}

var privateAccessLegacyName = regexp.MustCompile(`(?i)\bresource_access_[a-z0-9_]+\b`)

func privateAccessRetiredTable(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, "resource_access_") && !slices.Contains(privateAccessRetainedLegacy, name)
}

// selectPrivateAccessLegacyObjects returns every table, index, view and
// trigger that is, is defined on, or names a retired resource_access_* table.
// Objects naming only the retained epoch or atom-body tables do not match.
func selectPrivateAccessLegacyObjects(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]privateAccessLegacyObject, error) {
	rows, err := q.QueryContext(ctx, `SELECT type,name,tbl_name,COALESCE(sql,'') FROM main.sqlite_schema
WHERE type IN ('table','index','view','trigger') ORDER BY type,name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var objects []privateAccessLegacyObject
	for rows.Next() {
		var o privateAccessLegacyObject
		if err := rows.Scan(&o.Type, &o.Name, &o.Table, &o.SQL); err != nil {
			return nil, err
		}
		refs := map[string]bool{}
		for _, name := range []string{o.Name, o.Table} {
			if privateAccessRetiredTable(name) {
				refs[strings.ToLower(name)] = true
			}
		}
		for _, name := range privateAccessLegacyName.FindAllString(o.SQL, -1) {
			if privateAccessRetiredTable(name) {
				refs[strings.ToLower(name)] = true
			}
		}
		if len(refs) == 0 {
			continue
		}
		for name := range refs {
			o.Refs = append(o.Refs, name)
		}
		slices.Sort(o.Refs)
		objects = append(objects, o)
	}
	return objects, rows.Err()
}

// privateAccessRetireFamilies are trigger families on canonical tables that
// only maintain the legacy ledger. The independent writer installs its own
// ra_private_* programs for the same inputs.
var privateAccessRetireFamilies = []string{
	"access_",    // legacy edge, external-edge and document-history writers
	"admission_", // legacy admission graph, keys, roots, spellings and owners
	"mention_",   // legacy identity and mention writers
}

// classifyPrivateAccessLegacyObjects decides every matched object. It fails
// closed: an object that is neither a known legacy family nor a known
// replacement aborts the drop before anything is changed.
func classifyPrivateAccessLegacyObjects(objects []privateAccessLegacyObject, replacements privateAccessReplacements) ([]privateAccessDisposition, error) {
	var out []privateAccessDisposition
	var unknown []string
	for _, o := range objects {
		d := privateAccessDisposition{Object: o}
		onLegacy := privateAccessRetiredTable(o.Table)
		switch {
		case o.Type == "table" && privateAccessRetiredTable(o.Name):
			d.Retire, d.Reason = true, "legacy table (drained, then dropped)"
		case o.Type == "index" && onLegacy:
			d.Retire, d.Reason = true, "index on a legacy table"
		case o.Type == "view" && strings.HasPrefix(strings.ToLower(o.Name), "resource_access_"):
			d.Retire, d.Reason = true, "legacy view"
		case o.Type == "trigger":
			if ddl, ok := replacements[o.Name]; ok {
				d.Retire, d.Replace, d.Reason = true, ddl, "replaced by an independent trigger"
			} else if onLegacy {
				d.Retire, d.Reason = true, "trigger on a legacy table"
			} else if o.Name == "brief_loop_card_delete" {
				d.Retire, d.Reason = true, "brief loop ledger edge cleanup"
			} else {
				for _, prefix := range privateAccessRetireFamilies {
					if strings.HasPrefix(o.Name, prefix) && !strings.HasPrefix(o.Name, "access_epoch_") {
						d.Retire, d.Reason = true, "legacy "+strings.TrimSuffix(prefix, "_")+" writer"
					}
				}
			}
		}
		if !d.Retire {
			unknown = append(unknown, o.Type+" "+o.Name+" (references "+strings.Join(o.Refs, ",")+")")
			continue
		}
		out = append(out, d)
	}
	if len(unknown) != 0 {
		return nil, fmt.Errorf("legacy access retirement aborted: unclassified objects reference the legacy ledger: %s", strings.Join(unknown, "; "))
	}
	return out, nil
}

// requireNoPrivateAccessLegacyReferences is the post-sweep assertion: no
// trigger or view may name a retired table. With tables set it also requires
// that no retired table or index remains (the final, post-drain check).
func requireNoPrivateAccessLegacyReferences(ctx context.Context, tx *sql.Tx, tables bool) error {
	objects, err := selectPrivateAccessLegacyObjects(ctx, tx)
	if err != nil {
		return err
	}
	var remaining []string
	for _, o := range objects {
		if !tables && (o.Type == "table" || o.Type == "index") && privateAccessRetiredTable(o.Table) {
			continue
		}
		remaining = append(remaining, o.Type+" "+o.Name)
	}
	if len(remaining) != 0 {
		return fmt.Errorf("legacy access retirement left references to the legacy ledger: %s", strings.Join(remaining, ", "))
	}
	return nil
}

// startPrivateAccessDropTx is the fence transaction. It classifies every
// matched object, drops legacy triggers and views, installs the exact
// replacements, verifies them, records the tables to drain and moves the
// journal to 177. Nothing is committed unless every step succeeds.
func startPrivateAccessDropTx(ctx context.Context, tx *sql.Tx, proof PrivateAccessBackup, databaseBytes int64) ([]privateAccessDisposition, error) {
	objects, err := selectPrivateAccessLegacyObjects(ctx, tx)
	if err != nil {
		return nil, err
	}
	replacements, err := privateAccessRetirementReplacements(ctx, tx)
	if err != nil {
		return nil, err
	}
	plan, err := classifyPrivateAccessLegacyObjects(objects, replacements)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, privateAccessRetirementJournal); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_retirement
(singleton,phase,database_before,backup_id,backup_sha256,backup_manifest_sha256,snapshot_sha256)
VALUES(1,'fenced',?,?,?,?,?)`, databaseBytes, proof.ID, proof.SHA256, proof.ManifestSHA256, proof.SnapshotSHA256); err != nil {
		return nil, err
	}
	// Triggers first: a view or table cannot be dropped while a trigger
	// still names it, and draining must not fire legacy maintenance.
	for _, kind := range []string{"trigger", "view"} {
		for _, d := range plan {
			if d.Object.Type != kind {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DROP "+kind+" IF EXISTS "+quoteSQLiteIdent(d.Object.Name)); err != nil {
				return nil, fmt.Errorf("retire legacy access %s %s: %w", kind, d.Object.Name, err)
			}
		}
	}
	installed := map[string]bool{}
	for _, d := range plan {
		for _, ddl := range d.Replace {
			name := privateAccessDDLName(ddl)
			if installed[name] {
				continue
			}
			if refs := privateAccessLegacyName.FindAllString(ddl, -1); slices.ContainsFunc(refs, privateAccessRetiredTable) {
				return nil, fmt.Errorf("replacement %s names the legacy ledger", name)
			}
			if _, err := tx.ExecContext(ctx, ddl); err != nil {
				return nil, fmt.Errorf("install replacement %s: %w", name, err)
			}
			installed[name] = true
		}
	}
	if err := refreshIndependentWorkLifecycle(ctx, tx); err != nil {
		return nil, err
	}
	if err := installResourceAccessEpochTriggers(ctx, tx, privateAccessEpochFilterSources); err != nil {
		return nil, err
	}
	if err := requirePrivateAccessReplacements(ctx, tx, plan); err != nil {
		return nil, err
	}
	if err := requireNoPrivateAccessLegacyReferences(ctx, tx, false); err != nil {
		return nil, err
	}
	for _, d := range plan {
		if d.Object.Type != "table" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ra_private_retirement_steps(object_name) VALUES(?)`, d.Object.Name); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ra_private_migration SET version=?;
UPDATE ra_private_retirement SET phase='draining' WHERE singleton=1;
UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1;`, privateAccessRetirementVersion); err != nil {
		return nil, err
	}
	return plan, nil
}

// privateAccessEpochFilterSources are filter inputs whose epoch triggers the
// drop reinstalls unchanged: they name only resource_access_epoch.
var privateAccessEpochFilterSources = []string{"actors", "hosts", "secrets", "standing_rulings"}

// requirePrivateAccessReplacements verifies every replacement the plan
// installed, and the epoch triggers of each present filter source, exist.
func requirePrivateAccessReplacements(ctx context.Context, tx *sql.Tx, plan []privateAccessDisposition) error {
	want := map[string]bool{}
	for _, d := range plan {
		for _, ddl := range d.Replace {
			want[privateAccessDDLName(ddl)] = true
		}
	}
	for _, table := range privateAccessEpochFilterSources {
		exists, err := sqliteTableExists(ctx, tx, table)
		if err != nil {
			return err
		}
		if exists {
			for _, op := range []string{"insert", "update", "delete"} {
				want["access_epoch_"+table+"_"+op] = true
			}
		}
	}
	var missing []string
	for name := range want {
		var present bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name=?)`, name).Scan(&present); err != nil {
			return err
		}
		if !present {
			missing = append(missing, name)
		}
	}
	if len(missing) != 0 {
		slices.Sort(missing)
		return fmt.Errorf("legacy access retirement is missing required triggers: %s", strings.Join(missing, ", "))
	}
	return nil
}

func privateAccessDDLName(ddl string) string {
	fields := strings.Fields(ddl)
	for i := 0; i+1 < len(fields); i++ {
		if strings.EqualFold(fields[i], "TRIGGER") {
			name := fields[i+1]
			if strings.EqualFold(name, "IF") && i+4 < len(fields) {
				name = fields[i+4]
			}
			return name
		}
	}
	return ""
}

// readPrivateAccessRetirementPhase returns "" before retirement starts.
func readPrivateAccessRetirementPhase(ctx context.Context, q queryRower) (string, error) {
	exists, err := sqliteTableExists(ctx, q, "ra_private_retirement")
	if err != nil || !exists {
		return "", err
	}
	var phase string
	err = q.QueryRowContext(ctx, `SELECT phase FROM ra_private_retirement WHERE singleton=1`).Scan(&phase)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return phase, err
}
