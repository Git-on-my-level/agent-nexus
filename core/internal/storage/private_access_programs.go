package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// privateAccessPrograms is every generated matcher, queue and view program for
// one workspace schema, plus the key each scanned input table is paged by.
type privateAccessPrograms struct {
	list        []string
	fingerprint string
	hasPM       bool
	tables      []*privateAccessMatchTable
	pages       map[string]string
}

func privateAccessMatcherProgramSet(ctx context.Context, tx *sql.Tx) (privateAccessPrograms, error) {
	var set privateAccessPrograms
	var err error
	if set.hasPM, err = privateAccessSchemaHasTable(ctx, tx, "pm_records"); err != nil {
		return set, err
	}
	set.pages = map[string]string{}
	var markers []string
	for _, table := range privateAccessMatchTables(set.hasPM) {
		exists, err := privateAccessSchemaHasTable(ctx, tx, table.name)
		if err != nil {
			return set, err
		}
		if !exists {
			// A table created later changes the fingerprint and restarts
			// the scan with its programs installed.
			markers = append(markers, "-- absent "+table.name)
			continue
		}
		key, err := privateAccessPageKey(ctx, tx, table.name)
		if err != nil {
			return set, err
		}
		set.pages[table.name] = key
		set.tables = append(set.tables, table)
		markers = append(markers, "-- page "+table.name+" by "+key)
	}
	set.list = append(set.list, privateAccessMatcherSchema...)
	set.list = append(set.list, privateAccessRefreshPrograms()...)
	set.list = append(set.list, privateAccessMatcherSpellingTriggers(), privateAccessArtifactHistoryTriggers())
	set.list = append(set.list, privateAccessReceiptVisibility...)
	for _, table := range set.tables {
		set.list = append(set.list, table.triggers()...)
	}
	set.list = append(set.list, privateAccessSeriesMatcherTriggers()...)
	set.list = append(set.list, privateAccessIndependentHistoryTriggers()...)
	set.list = append(set.list, privateAccessMatcherRootTriggers()...)
	set.list = append(set.list, privateAccessIndependentQueuePrograms()...)
	present := map[string]bool{}
	for _, table := range []string{"document_revisions", "documents", "card_revisions", "cards"} {
		present[table] = true
	}
	for _, source := range privateAccessIdentitySources() {
		exists, err := privateAccessSchemaHasTable(ctx, tx, source.table)
		if err != nil {
			return set, err
		}
		present[source.table] = exists
		if !exists {
			markers = append(markers, "-- absent identity "+source.table)
		}
	}
	set.list = append(set.list, privateAccessIdentityPrograms(func(table string) bool { return present[table] })...)
	if set.hasPM {
		for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
			set.list = append(set.list, `CREATE TRIGGER access_epoch_pm_records_`+strings.ToLower(op)+
				` AFTER `+op+` ON pm_records BEGIN UPDATE resource_access_epoch SET version=version+1 WHERE singleton=1; END`)
		}
	}
	sorted := append(slices.Clone(set.list), markers...)
	slices.Sort(sorted)
	digest := sha256.New()
	for _, program := range sorted {
		digest.Write([]byte(program))
		digest.Write([]byte{0})
	}
	set.fingerprint = hex.EncodeToString(digest.Sum(nil))
	return set, nil
}

func (set privateAccessPrograms) install(ctx context.Context, tx *sql.Tx) error {
	for _, program := range set.list {
		if _, err := tx.ExecContext(ctx, program); err != nil {
			name := strings.Fields(program)
			if len(name) > 2 {
				return fmt.Errorf("install private access program %s: %w", name[2], err)
			}
			return err
		}
	}
	return nil
}

// privateAccessSchemaHasTable also finds a table in an attached schema, so a
// scratch projection can read a live database it does not copy.
func privateAccessSchemaHasTable(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, name string) (bool, error) {
	var exists bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_list WHERE name=? AND type='table' AND schema<>'temp')`, name).Scan(&exists)
	return exists, err
}

// privateAccessPageKey is the stable key a scan pages a table by. A rowid
// table pages by rowid. A WITHOUT ROWID table has no rowid, so it pages by its
// primary key, which must be a single column: a composite key would need a
// row-value cursor this scan does not keep, so it fails closed at install.
func privateAccessPageKey(ctx context.Context, tx *sql.Tx, table string) (string, error) {
	var withoutRowID bool
	if err := tx.QueryRowContext(ctx, `SELECT wr FROM pragma_table_list WHERE name=? AND type='table' AND schema<>'temp'
ORDER BY schema='main' DESC LIMIT 1`, table).Scan(&withoutRowID); err != nil {
		return "", fmt.Errorf("inspect private access input %s: %w", table, err)
	}
	order, err := privateAccessTableOrder(ctx, tx, table, withoutRowID)
	if err != nil {
		return "", err
	}
	if order == "" || strings.Contains(order, ",") {
		return "", fmt.Errorf("private access input %s has no single-column primary key to page by (%q)", table, order)
	}
	return order, nil
}
