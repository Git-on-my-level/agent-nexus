package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const (
	admissionLedger1Version = 163
	admissionLedger1State   = "resource_access_admission_ledger1_retirement"
)

// Migration 163 switches the serving schema in a single transaction. The
// retirement worker owns all data work, including the historical link repair.
func prepareAdmissionLedger1Retirement(ctx context.Context, tx *sql.Tx) error {
	// Keep the legacy migration definitions intact. Replace only the relevant
	// installed programs, preserving update guards and unrelated link origins.
	// The key-delete predicate still matches the existing partial via index.
	for _, op := range []string{"insert", "update", "delete"} {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER admission_exact_`+op); err != nil {
			return err
		}
	}
	for _, name := range []string{"admission_key_insert", "admission_compact_source_insert", "admission_compact_source_update", "admission_compact_source_delete"} {
		var program string
		if err := tx.QueryRowContext(ctx, `SELECT sql FROM sqlite_schema WHERE type='trigger' AND name=?`, name).Scan(&program); err != nil {
			return err
		}
		const exactInsert = "INSERT OR IGNORE INTO resource_access_admission_links(origin,origin_id,via_id,parent_kind,parent_id,child_kind,child_id,ledger) SELECT 'exact',"
		if name != "admission_compact_source_delete" {
			before, body, found := strings.Cut(program, exactInsert)
			_, after, ended := strings.Cut(body, "; ")
			if !found || !ended {
				return fmt.Errorf("exact insert missing from %s", name)
			}
			program = before + after
		}
		program = strings.ReplaceAll(program, "origin IN ('exact','compact')", "origin='compact'")
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER `+name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, program); err != nil {
			return err
		}
	}

	if err := installAdmissionLedger1Guards(ctx, tx); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `CREATE TABLE `+admissionLedger1State+`(
		phase INTEGER NOT NULL,k1,k2,k3,k4,k5,k6,k7,k8
	); INSERT INTO `+admissionLedger1State+`(phase) VALUES(0)`)
	return err
}

// Keep every live cascade installed. Exclude retired rows from root handoffs,
// rebuild work, and graph vertex checks while the worker deletes them.
func installAdmissionLedger1Guards(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT name,sql FROM sqlite_schema WHERE type='trigger' AND (
		name IN ('admission_key_delete','admission_graph_delete','admission_owner_reach_delete','admission_reach_root_delete',
			'admission_work_lifecycle_owner_delete','admission_spelling_resource_access_admission_graph_delete',
			'admission_spelling_resource_access_admission_graph_update','admission_spelling_resource_access_admission_roots_delete',
			'admission_spelling_resource_access_admission_roots_update')
		OR (name GLOB 'admission_*' AND instr(sql,'json_each(''[-1,1,2]'')')>0)) ORDER BY rowid`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type trigger struct{ name, sql string }
	var triggers []trigger
	for rows.Next() {
		var t trigger
		if err := rows.Scan(&t.name, &t.sql); err != nil {
			return err
		}
		triggers = append(triggers, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	rewrite := strings.NewReplacer(
		"json_each('[-1,1,2]')", "json_each('[-1,2]')",
		"WHERE ledger=1 AND kind=NEW.kind", "WHERE ledger=2 AND kind=NEW.kind",
		"FROM resource_access_admission_reach WHERE root_kind=", "FROM resource_access_admission_reach WHERE ledger IN (-1,2) AND root_kind=",
		"FROM resource_access_admission_rebuild", "FROM resource_access_admission_rebuild WHERE ledger IN (-1,2)",
		"FROM resource_access_admission_graph WHERE parent_kind=", "FROM resource_access_admission_graph WHERE ledger IN (0,2) AND parent_kind=",
		"FROM resource_access_admission_graph WHERE child_kind=", "FROM resource_access_admission_graph WHERE ledger IN (0,2) AND child_kind=",
		"DELETE FROM work_lifecycle_positions WHERE id IN", "DELETE FROM work_lifecycle_positions WHERE ledger IN (-1,2) AND id IN",
	)
	for _, t := range triggers {
		program := rewrite.Replace(t.sql)
		switch t.name {
		case "admission_graph_delete":
			program = strings.Replace(program, " BEGIN ", " WHEN OLD.ledger<>1 AND OLD.origin<>'exact' BEGIN ", 1)
		case "admission_reach_graph_delete", "admission_owner_reach_delete", "admission_spelling_resource_access_admission_graph_delete":
			program = strings.Replace(program, " BEGIN ", " WHEN OLD.ledger<>1 BEGIN ", 1)
		case "admission_work_lifecycle_owner_delete":
			program = strings.Replace(program, " WHEN ", " WHEN OLD.ledger<>1 AND ", 1)
		case "admission_key_delete":
			// Keep the original predicate so SQLite can seek the partial via index.
			program = strings.Replace(program, "AND via_id=OLD.key_id", "AND origin IN ('compact','external','ref','project') AND ledger<>1 AND via_id=OLD.key_id", 1)
		}
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER "`+strings.ReplaceAll(t.name, `"`, `""`)+`"`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, program); err != nil {
			return err
		}
	}
	return nil
}

func verifyAdmissionLedger1Retired(ctx context.Context, tx *sql.Tx) error {
	var incomplete bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND (
		name IN ('admission_exact_insert','admission_exact_update','admission_exact_delete')
		OR (name GLOB 'admission_*' AND (instr(sql,'json_each(''[-1,1,2]'')')>0
			OR instr(sql,'SELECT ''exact'',')>0 OR instr(sql,'WHERE ledger=1 AND kind=NEW.kind')>0))
	)) OR (SELECT count(*) FROM sqlite_schema WHERE type='trigger' AND name IN (
		'admission_graph_delete','admission_reach_graph_delete','admission_owner_reach_delete',
		'admission_work_lifecycle_owner_delete','admission_spelling_resource_access_admission_graph_delete'
	) AND instr(sql,'WHEN OLD.ledger<>1')>0)<>5`).Scan(&incomplete); err != nil {
		return err
	}
	if incomplete {
		return errors.New("admission ledger 1 writers are still active")
	}
	return nil
}
