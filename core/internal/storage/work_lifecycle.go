package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// Only inactive card identities are routed here. Payloads and authorization
// remain canonical and are hydrated after indexed page selection.
func installWorkLifecycle(ctx context.Context, tx *sql.Tx) error {
	class, owner := admissionOwnerClass("l.value", "'card'", "c.id")
	queries := []string{
		`DROP TABLE IF EXISTS work_lifecycle_positions`,
		`CREATE TABLE work_lifecycle_positions(ledger INTEGER NOT NULL,id TEXT NOT NULL,availability INTEGER NOT NULL,owner NOT NULL,PRIMARY KEY(ledger,id)) WITHOUT ROWID`,
		`CREATE INDEX idx_work_lifecycle_public ON work_lifecycle_positions(ledger,id) WHERE availability=0`,
		`CREATE INDEX idx_work_lifecycle_owner ON work_lifecycle_positions(ledger,owner,id) WHERE availability=1`,
		`CREATE INDEX idx_work_lifecycle_pm ON work_lifecycle_positions(ledger,id) WHERE availability<>3`,
		workLifecycleRefresh(class, owner, `SELECT id FROM cards`),
	}
	for _, op := range []string{"insert", "delete"} {
		p := "NEW."
		if op == "delete" {
			p = "OLD."
		}
		class, owner := admissionOwnerClass(p+"ledger", p+"kind", p+"id")
		queries = append(queries, `CREATE TRIGGER admission_work_lifecycle_owner_`+op+` AFTER `+strings.ToUpper(op)+` ON resource_access_admission_owners WHEN `+p+`kind='card' BEGIN UPDATE work_lifecycle_positions SET availability=`+class+`,owner=`+owner+` WHERE ledger=`+p+`ledger AND id=`+p+`id AND (availability IS NOT (`+class+`) OR owner IS NOT (`+owner+`)); END`)
	}
	for _, source := range workLifecycleSources() {
		for _, op := range []string{"insert", "update", "delete"} {
			queries = append(queries, `DROP TRIGGER IF EXISTS admission_work_lifecycle_`+source.table+`_`+op)
		}
		queries = append(queries, workLifecycleSourceTriggers("admission_work_lifecycle_", source, class, owner)...)
	}
	for _, q := range queries {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("work lifecycle routing: %w", err)
		}
	}
	return nil
}

const workLifecycleHidden = `(COALESCE(c.archived_at,'')<>'' OR COALESCE(c.trashed_at,'')<>'' OR EXISTS(SELECT 1 FROM boards b WHERE b.id=c.board_id AND (COALESCE(b.archived_at,'')<>'' OR COALESCE(b.trashed_at,'')<>'')) OR EXISTS(SELECT 1 FROM work_metadata m JOIN topics t ON t.id=substr(json_extract(m.metadata_json,'$.project_ref'),7) OR (t.handle=substr(json_extract(m.metadata_json,'$.project_ref'),7) AND t.handle IS NOT NULL AND trim(t.handle)<>'') WHERE m.card_id=c.id AND substr(json_extract(m.metadata_json,'$.project_ref'),1,6)='topic:' AND (COALESCE(t.archived_at,'')<>'' OR COALESCE(t.trashed_at,'')<>'')))`

func workLifecycleRefresh(class, owner, ids string) string {
	return `DELETE FROM work_lifecycle_positions WHERE id IN (` + ids + `) AND NOT EXISTS(SELECT 1 FROM cards c WHERE c.id=work_lifecycle_positions.id AND ` + workLifecycleHidden + `); INSERT INTO work_lifecycle_positions SELECT l.value,c.id,` + class + `,` + owner + ` FROM json_each('[-1,1,2]') l CROSS JOIN cards c WHERE c.id IN (` + ids + `) AND ` + workLifecycleHidden + ` ON CONFLICT(ledger,id) DO UPDATE SET availability=excluded.availability,owner=excluded.owner WHERE work_lifecycle_positions.availability IS NOT excluded.availability OR work_lifecycle_positions.owner IS NOT excluded.owner;`
}

type workLifecycleSource struct{ table, cols, oldIDs, newIDs string }

func workLifecycleSources() []workLifecycleSource {
	topicCards := func(p string) string {
		return `SELECT card_id FROM work_metadata WHERE ` + resourceaccess.ReferenceSQL(`json_extract(metadata_json,'$.project_ref')`) + ` COLLATE NOCASE IN ('topic:'||` + p + `id,'topic:'||` + p + `handle)`
	}
	return []workLifecycleSource{
		{"cards", "id,board_id,archived_at,trashed_at", `SELECT OLD.id`, `SELECT NEW.id`},
		{"work_metadata", "card_id,metadata_json", `SELECT OLD.card_id`, `SELECT NEW.card_id`},
		{"boards", "id,archived_at,trashed_at", `SELECT id FROM cards WHERE board_id=OLD.id`, `SELECT id FROM cards WHERE board_id=NEW.id`},
		{"topics", "id,handle,archived_at,trashed_at", topicCards("OLD."), topicCards("NEW.")},
	}
}

func workLifecycleSourceTriggers(prefix string, source workLifecycleSource, class, owner string) []string {
	return []string{
		`CREATE TRIGGER ` + prefix + source.table + `_insert AFTER INSERT ON ` + source.table + ` BEGIN ` + workLifecycleRefresh(class, owner, source.newIDs) + ` END`,
		`CREATE TRIGGER ` + prefix + source.table + `_update AFTER UPDATE OF ` + source.cols + ` ON ` + source.table + ` BEGIN ` + workLifecycleRefresh(class, owner, source.oldIDs+` UNION `+source.newIDs) + ` END`,
		`CREATE TRIGGER ` + prefix + source.table + `_delete AFTER DELETE ON ` + source.table + ` BEGIN ` + workLifecycleRefresh(class, owner, source.oldIDs) + ` END`,
	}
}

// independentOwnerClass is admissionOwnerClass over the independent closure,
// which keeps one projection for every ledger position.
func independentOwnerClass(kind, id string) (string, string) {
	from := ` FROM ra_private_closure o WHERE o.kind=` + kind + ` AND o.id=` + id
	count := `(SELECT count(*) FROM (SELECT 1` + from + ` AND unconditional=0 LIMIT 2))`
	class := `CASE WHEN EXISTS(SELECT 1` + from + ` AND unconditional=1) THEN 3 WHEN ` + count + `>1 THEN 2 WHEN ` + count + `=1 THEN 1 ELSE 0 END`
	owner := `CASE WHEN (` + class + `)=1 THEN (SELECT owner` + from + ` AND unconditional=0 LIMIT 1) ELSE '' END`
	return class, owner
}

// workLifecycleIndependentTriggers replace admission_work_lifecycle_* with
// work_lifecycle_* routed by the independent owner projection.
func workLifecycleIndependentTriggers() map[string][]string {
	out := map[string][]string{}
	class, owner := independentOwnerClass("'card'", "c.id")
	for _, source := range workLifecycleSources() {
		ddl := workLifecycleSourceTriggers("work_lifecycle_", source, class, owner)
		for i, op := range []string{"insert", "update", "delete"} {
			out["admission_work_lifecycle_"+source.table+"_"+op] = []string{ddl[i]}
		}
	}
	for _, op := range []string{"insert", "delete"} {
		p := "NEW."
		if op == "delete" {
			p = "OLD."
		}
		class, owner := independentOwnerClass(p+"kind", p+"id")
		out["admission_work_lifecycle_owner_"+op] = []string{`CREATE TRIGGER work_lifecycle_owner_` + op + ` AFTER ` + strings.ToUpper(op) +
			` ON ra_private_closure WHEN ` + p + `kind='card' BEGIN UPDATE work_lifecycle_positions SET availability=` + class + `,owner=` + owner +
			` WHERE id=` + p + `id AND (availability IS NOT (` + class + `) OR owner IS NOT (` + owner + `)); END`}
	}
	return out
}

// refreshIndependentWorkLifecycle recomputes the stored hidden-card positions
// from the independent closure in the fence transaction. It touches only the
// inactive cards the table already routes.
func refreshIndependentWorkLifecycle(ctx context.Context, tx *sql.Tx) error {
	exists, err := sqliteTableExists(ctx, tx, "work_lifecycle_positions")
	if err != nil || !exists {
		return err
	}
	class, owner := independentOwnerClass("'card'", "work_lifecycle_positions.id")
	_, err = tx.ExecContext(ctx, `UPDATE work_lifecycle_positions SET availability=`+class+`,owner=`+owner+
		` WHERE availability IS NOT (`+class+`) OR owner IS NOT (`+owner+`)`)
	return err
}
