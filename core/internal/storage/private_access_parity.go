package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// PrivateAccessParityScratchEnv names the directory verify-parity builds its
// projection in when no --scratch-dir is given.
const PrivateAccessParityScratchEnv = "ANX_PARITY_SCRATCH_DIR"

// PrivateAccessParity reports whether the independent writer, run from
// scratch over the live sources, reproduces the legacy ledger's owners.
type PrivateAccessParity struct {
	LegacyOwners    int64    `json:"legacy_owners"`
	ProjectedOwners int64    `json:"projected_owners"`
	Missing         int64    `json:"missing"`
	Extra           int64    `json:"extra"`
	Matches         bool     `json:"matches"`
	Examples        []string `json:"examples,omitempty"`
	ScratchBytes    int64    `json:"scratch_bytes"`
}

// The projection state the scan writes. Each is created empty in scratch from
// the live definition, so it shadows any live copy; every other relation the
// matcher names (sources, provenance) resolves to the attached live database.
var privateAccessParityState = []string{
	"ra_private_control", "ra_private_roots", "ra_private_closure", "ra_private_spellings",
	"ra_private_prose_prefixes", "ra_private_matches", "ra_private_pending_scan", "ra_private_change_log",
}

var (
	parityTemporaryProgram = regexp.MustCompile(`^\s*CREATE\s+(TRIGGER|VIEW)\b`)
	parityProgramView      = regexp.MustCompile(`^\s*CREATE\s+VIEW\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)`)
	parityWriteTarget      = regexp.MustCompile(`(?i)\b(?:INSERT\s+(?:OR\s+\w+\s+)?INTO|UPDATE|DELETE\s+FROM)\s+(\w+)`)
	parityTriggerTarget    = regexp.MustCompile(`(?is)^\s*CREATE\s+TRIGGER\s+(?:IF\s+NOT\s+EXISTS\s+)?\w+\s+.*?\bON\s+(\w+)`)
)

// VerifyPrivateAccessParity builds the independent projection in a new SQLite
// file inside scratchDir and compares it with the live legacy owners. The
// live database is attached read-only and never copied: scratch holds only
// the projection (closure, spellings, matches, identities, retained history
// atoms) and SQLite's own
// temporary b-trees, so a large workspace needs scratch space proportional to
// its private projection rather than a second full copy of the database.
func VerifyPrivateAccessParity(ctx context.Context, root, scratchDir string, batch int) (PrivateAccessParity, error) {
	var result PrivateAccessParity
	if strings.TrimSpace(scratchDir) == "" {
		return result, fmt.Errorf("verify-parity needs an explicit scratch directory (--scratch-dir or %s)", PrivateAccessParityScratchEnv)
	}
	if batch < 1 {
		batch = 2048
	}
	live, err := filepath.Abs(NewLayout(root).DatabasePath)
	if err != nil {
		return result, err
	}
	if _, err := os.Stat(live); err != nil {
		return result, fmt.Errorf("workspace database: %w", err)
	}
	if err := os.MkdirAll(scratchDir, 0o700); err != nil {
		return result, fmt.Errorf("scratch directory: %w", err)
	}
	file, err := os.CreateTemp(scratchDir, "anx-parity-*.sqlite")
	if err != nil {
		return result, fmt.Errorf("scratch directory: %w", err)
	}
	scratch := file.Name()
	file.Close()
	defer func() {
		for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
			os.Remove(scratch + suffix)
		}
	}()

	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: scratch, RawQuery: "mode=rw&_pragma=busy_timeout(20000)"}).String())
	if err != nil {
		return result, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	liveURI := (&url.URL{Scheme: "file", Path: live, RawQuery: "mode=ro"}).String()
	// Sorts and temporary indexes spill to scratch, not the system temp dir.
	for _, statement := range []string{
		`PRAGMA journal_mode=OFF`, `PRAGMA synchronous=OFF`, `PRAGMA temp_store=FILE`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return result, err
		}
	}
	if _, err := db.ExecContext(ctx, `PRAGMA temp_store_directory=`+quoteSQLiteString(scratchDir)); err != nil {
		return result, err
	}
	if _, err := db.ExecContext(ctx, `ATTACH DATABASE ? AS live`, liveURI); err != nil {
		return result, fmt.Errorf("attach live database read-only: %w", err)
	}
	// One transaction spans prepare, scan and comparison, so the attached
	// live database is read from a single snapshot: a concurrent commit can
	// never land on one side of the comparison only, and no live write or
	// checkpoint can make the run fail. Scratch runs with journal_mode=OFF,
	// so the run commits (ROLLBACK is undefined there) and the file is
	// removed afterwards. The serving core keeps writing; its checkpoints
	// cannot pass this snapshot until the run ends, so the WAL may grow by
	// the writes made meanwhile.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err := preparePrivateAccessParityScratch(ctx, tx); err != nil {
		return result, err
	}
	stationary, err := readLiveStationaryMark(ctx, tx)
	if err != nil {
		return result, err
	}
	for {
		done, err := parityScanBatch(ctx, tx, batch)
		if err != nil {
			return result, err
		}
		if done {
			break
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
	}
	if privateAccessParityAfterScan != nil {
		privateAccessParityAfterScan()
	}
	if err := comparePrivateAccessParity(ctx, tx, &result); err != nil {
		return result, err
	}
	// The snapshot proof: data_version cannot change inside one read
	// transaction. A change means the snapshot was not held.
	if err := requireLiveStationary(ctx, tx, stationary); err != nil {
		return PrivateAccessParity{}, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	if info, err := os.Stat(scratch); err == nil {
		result.ScratchBytes = info.Size()
	}
	return result, nil
}

func preparePrivateAccessParityScratch(ctx context.Context, tx *sql.Tx) error {
	var legacy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM live.sqlite_schema WHERE type='table' AND name='resource_access_admission_owners')`).Scan(&legacy); err != nil {
		return err
	}
	if !legacy {
		return errors.New("verify-parity: the legacy access ledger is already retired; there is nothing to compare")
	}
	var provenance bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM live.ra_private_migration WHERE phase=?)`, len(privateAccessProvenancePages)).Scan(&provenance); err != nil || !provenance {
		if err == nil {
			err = errors.New("private-access provenance is not complete; run the Release A index first")
		}
		return fmt.Errorf("verify-parity: %w", err)
	}
	quoted := make([]string, len(privateAccessParityState))
	for i, name := range privateAccessParityState {
		quoted[i] = quoteSQLiteString(name)
	}
	rows, err := tx.QueryContext(ctx, `SELECT sql FROM live.sqlite_schema WHERE sql IS NOT NULL
AND type IN ('table','index') AND tbl_name IN (`+strings.Join(quoted, ",")+`)
AND name NOT IN ('ra_private_matches_source','ra_private_identity_key') ORDER BY type='index',name`)
	if err != nil {
		return err
	}
	var ddl []string
	for rows.Next() {
		var statement string
		if err := rows.Scan(&statement); err != nil {
			rows.Close()
			return err
		}
		ddl = append(ddl, statement)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// The scan records series atoms into the provenance it also reads back,
	// so scratch keeps its own copy of the retained atoms (history only).
	var atoms string
	if err := tx.QueryRowContext(ctx, `SELECT sql FROM live.sqlite_schema WHERE type='table' AND name='ra_private_provenance_atoms'`).Scan(&atoms); err != nil {
		return fmt.Errorf("verify-parity provenance atoms: %w", err)
	}
	ddl = append(ddl, atoms,
		`INSERT INTO main.ra_private_provenance_atoms SELECT * FROM live.ra_private_provenance_atoms`,
		`CREATE TABLE resource_access_epoch(singleton INTEGER PRIMARY KEY,version INTEGER NOT NULL)`,
		`INSERT INTO resource_access_epoch VALUES(1,0)`,
		`INSERT INTO ra_private_control(singleton,mode) VALUES(1,'compare')`,
		privateAccessIndependentSchema, privateAccessIdentitySchema,
	)
	var liveUnknown bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM live.sqlite_schema WHERE type='table' AND name='ra_private_series_unknown')`).Scan(&liveUnknown); err != nil {
		return err
	}
	if !liveUnknown {
		// Before the writer is prepared, its unknown-series set is the legacy one.
		ddl = append(ddl, `INSERT INTO main.ra_private_series_unknown SELECT series,labels FROM live.resource_access_series_unknown WHERE true ON CONFLICT DO NOTHING`)
	} else {
		ddl = append(ddl, `DROP TABLE main.ra_private_series_unknown`)
	}
	for _, statement := range ddl {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("verify-parity scratch schema: %w", err)
		}
	}
	programs, err := privateAccessMatcherProgramSet(ctx, tx)
	if err != nil {
		return err
	}
	// Scratch-local programs may not reference the attached schema unless
	// they are temporary; tables and indexes stay in the scratch file.
	// Triggers on live source tables only maintain the projection on writes,
	// and the scratch run never writes a live table, so they are left out.
	local := map[string]bool{}
	names, err := privateAccessScanStrings(ctx, tx, `SELECT name FROM main.sqlite_schema WHERE type IN ('table','view')`)
	if err != nil {
		return err
	}
	for _, name := range names {
		local[name] = true
	}
	// The scan only needs the set's tables and pages; cache it with the
	// original programs so a serving process never sees the scratch list.
	privateAccessProgramCache.Store(programs.fingerprint, programs)
	scratchPrograms := programs.list[:0:0]
	for _, program := range programs.list {
		if match := parityProgramView.FindStringSubmatch(program); match != nil {
			local[match[1]] = true
		}
		if match := parityTriggerTarget.FindStringSubmatch(program); match != nil && !local[match[1]] {
			continue
		}
		scratchPrograms = append(scratchPrograms, parityTemporaryProgram.ReplaceAllString(program, "CREATE TEMP $1"))
	}
	programs.list = scratchPrograms
	// A counter a kept trigger bumps (such as a visibility epoch) gets a
	// scratch copy, so the scan never writes the attached live database.
	for _, program := range programs.list {
		for _, match := range parityWriteTarget.FindAllStringSubmatch(program, -1) {
			if local[match[1]] {
				continue
			}
			var table string
			if err := tx.QueryRowContext(ctx, `SELECT sql FROM live.sqlite_schema WHERE type='table' AND name=?`, match[1]).Scan(&table); err != nil {
				return fmt.Errorf("verify-parity counter %s: %w", match[1], err)
			}
			if _, err := tx.ExecContext(ctx, table+`; INSERT INTO main.`+match[1]+` SELECT * FROM live.`+match[1]); err != nil {
				return fmt.Errorf("verify-parity counter %s: %w", match[1], err)
			}
			local[match[1]] = true
		}
	}
	if err := programs.install(ctx, tx); err != nil {
		return fmt.Errorf("verify-parity matcher: %w", err)
	}
	if err := rebuildPrivateAccessIdentities(ctx, tx); err != nil {
		return fmt.Errorf("verify-parity identities: %w", err)
	}
	_, err = tx.ExecContext(ctx, `UPDATE ra_private_independent SET enabled=1,matcher_fingerprint=? WHERE singleton=1;
INSERT INTO ra_private_pending_scan(singleton,phase) VALUES(1,0);`, programs.fingerprint)
	return err
}

func parityScanBatch(ctx context.Context, tx *sql.Tx, batch int) (bool, error) {
	done, err := scanPrivateAccessIndependent(ctx, tx, batch)
	if err != nil {
		return false, fmt.Errorf("verify-parity scan: %w", err)
	}
	return done, nil
}

func comparePrivateAccessParity(ctx context.Context, db *sql.Tx, result *PrivateAccessParity) error {
	const legacy = `SELECT kind,id,unconditional,CAST(owner AS TEXT) owner FROM live.resource_access_admission_owners WHERE ledger=2`
	const projected = `SELECT kind,id,unconditional,CAST(owner AS TEXT) owner FROM main.ra_private_closure`
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM (`+legacy+`)),(SELECT count(*) FROM (`+projected+`)),
(SELECT count(*) FROM (`+legacy+` EXCEPT `+projected+`)),(SELECT count(*) FROM (`+projected+` EXCEPT `+legacy+`))`).
		Scan(&result.LegacyOwners, &result.ProjectedOwners, &result.Missing, &result.Extra); err != nil {
		return err
	}
	result.Matches = result.Missing == 0 && result.Extra == 0
	if result.Matches {
		return nil
	}
	rows, err := db.QueryContext(ctx, `SELECT * FROM (SELECT 'missing',* FROM (`+legacy+` EXCEPT `+projected+`) LIMIT 10)
UNION ALL SELECT * FROM (SELECT 'extra',* FROM (`+projected+` EXCEPT `+legacy+`) LIMIT 10)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var side, kind, id, owner string
		var unconditional int
		if err := rows.Scan(&side, &kind, &id, &unconditional, &owner); err != nil {
			return err
		}
		result.Examples = append(result.Examples, fmt.Sprintf("%s %s:%s owner=%s unconditional=%d", side, kind, id, owner, unconditional))
	}
	return rows.Err()
}

func quoteSQLiteString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
