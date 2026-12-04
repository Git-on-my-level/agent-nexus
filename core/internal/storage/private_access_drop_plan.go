package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

type PrivateAccessDropStatus struct {
	Mode         string   `json:"mode"`
	Independent  bool     `json:"independent_writer"`
	RootsReady   bool     `json:"roots_ready"`
	ClosureReady bool     `json:"closure_ready"`
	ScanReady    bool     `json:"scan_ready"`
	Provenance   bool     `json:"provenance_ready"`
	LegacyParity bool     `json:"legacy_parity"`
	Preflight    bool     `json:"preparation_parity"`
	SmokeVersion string   `json:"consumer_smoke_version"`
	SmokeSHA256  string   `json:"consumer_smoke_binary_sha256"`
	BlockedBy    []string `json:"blocked_by"`
}

type PrivateAccessDropPlan struct {
	PrivateAccessDropStatus
	Backup         *PrivateAccessBackup  `json:"verified_backup,omitempty"`
	RecoveryPoint  *PrivateAccessBackup  `json:"verified_pre_168_recovery_point,omitempty"`
	LegacyObjects  []PrivateAccessObject `json:"legacy_objects"`
	DatabaseBytes  int64                 `json:"database_bytes"`
	FreelistBytes  int64                 `json:"freelist_bytes"`
	UserDataBytes  int64                 `json:"user_data_bytes"`
	UserDataShare  float64               `json:"user_data_share"`
	AutoVacuumMode int                   `json:"auto_vacuum_mode"`
	VacuumPages    int                   `json:"vacuum_pages_per_step"`
	consumerSmoke  *privateAccessConsumerSmoke
}

type PrivateAccessObject struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Bytes int64  `json:"bytes"`
}

func ReadPrivateAccessDropStatus(ctx context.Context, root string) (PrivateAccessDropStatus, error) {
	db, err := openPrivateAccessDropPlanDB(root)
	if err != nil {
		return PrivateAccessDropStatus{}, err
	}
	defer db.Close()
	status, err := readPrivateAccessDropStatus(ctx, db)
	status.addConsumerSmokeBlockers()
	if err != nil {
		return status, err
	}
	status.SmokeSHA256, err = privateAccessSmokeBinarySHA256(ctx)
	return status, err
}

func PlanPrivateAccessDrop(ctx context.Context, root, backup string, maxAge time.Duration) (PrivateAccessDropPlan, error) {
	var plan PrivateAccessDropPlan
	db, err := openPrivateAccessDropPlanDB(root)
	if err != nil {
		return plan, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return plan, err
	}
	defer tx.Rollback()
	plan.PrivateAccessDropStatus, err = readPrivateAccessDropStatus(ctx, tx)
	if err != nil {
		return plan, err
	}
	plan.addConsumerSmokeBlockers()
	plan.SmokeSHA256, err = privateAccessSmokeBinarySHA256(ctx)
	if err != nil {
		return plan, err
	}
	if err := plan.collectBytes(ctx, tx); err != nil {
		return plan, err
	}
	recovery, err := verifyPrivateAccessRecoveryPoint(ctx, root, tx)
	if err != nil {
		plan.BlockedBy = append(plan.BlockedBy, err.Error())
	} else {
		plan.RecoveryPoint = &recovery
	}
	proof, err := verifyPrivateAccessBackupAgainst(ctx, root, backup, time.Now(), maxAge, tx)
	if err != nil {
		plan.BlockedBy = append(plan.BlockedBy, "verified backup: "+err.Error())
	} else {
		plan.Backup = &proof
	}
	return plan, tx.Commit()
}

func openPrivateAccessDropPlanDB(root string) (*sql.DB, error) {
	path, err := filepath.Abs(NewLayout(root).DatabasePath)
	if err != nil {
		return nil, err
	}
	return sql.Open("sqlite", sqliteReadOnlyDSN(path))
}

func readPrivateAccessDropStatus(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (PrivateAccessDropStatus, error) {
	var status PrivateAccessDropStatus
	err := q.QueryRowContext(ctx, `
SELECT c.mode,i.enabled,
CASE WHEN i.enabled THEN i.stage>=2 ELSE COALESCE(p.phase>=1,1) END,
CASE WHEN i.enabled THEN p.singleton IS NULL ELSE COALESCE(p.phase>=2,1) END,
p.singleton IS NULL AND NOT (i.enabled AND (`+missingPrivateAccessPMMatcher+`)),m.phase=?1,
COALESCE(i.legacy_parity_epoch=e.version AND i.enabled=1 AND p.singleton IS NULL,0),
EXISTS(SELECT 1 FROM ra_private_preflight WHERE authorization_epoch=e.version)
FROM ra_private_control c
CROSS JOIN ra_private_independent i
CROSS JOIN ra_private_migration m
CROSS JOIN resource_access_epoch e
LEFT JOIN ra_private_pending_scan p ON p.singleton=c.singleton
WHERE c.singleton=1 AND i.singleton=1 AND e.singleton=1`, len(privateAccessProvenancePages)).
		Scan(&status.Mode, &status.Independent, &status.RootsReady, &status.ClosureReady,
			&status.ScanReady, &status.Provenance, &status.LegacyParity, &status.Preflight)
	if err != nil {
		return status, fmt.Errorf("read private access retirement readiness: %w", err)
	}
	if status.Mode != "on" {
		status.BlockedBy = append(status.BlockedBy, "private access mode must be on")
	}
	if !status.Independent || !status.RootsReady || !status.ClosureReady || !status.ScanReady || !status.Provenance {
		status.BlockedBy = append(status.BlockedBy, "independent roots, closure, scan and provenance must be ready")
	}
	if !status.LegacyParity {
		status.BlockedBy = append(status.BlockedBy, "legacy parity has not been certified for the current authorization epoch")
	}
	status.SmokeVersion = privateAccessConsumerSmokeVersion
	return status, nil
}

func (status *PrivateAccessDropStatus) addConsumerSmokeBlockers() {
	for _, name := range privateAccessConsumerSmokeCoverage() {
		status.BlockedBy = append(status.BlockedBy, "missing post-drop consumer smoke case: "+name)
	}
}

// RunPrivateAccessPreDrop opens an initialized workspace under the serving
// lease. It never runs startup migrations as a side effect of local operations.
func RunPrivateAccessPreDrop(ctx context.Context, root, action, backup string, maxAge time.Duration) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	layout := NewLayout(root)
	lease, err := acquireScopeProcessLock(filepath.Join(root, ".scope-serving.lock"))
	if err != nil {
		return fmt.Errorf("stop core before private access maintenance: %w", err)
	}
	defer lease.Close()
	dsn := sqliteDSN(layout.DatabasePath)
	dsn += "&mode=rw"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	ws := &Workspace{db: db}
	switch action {
	case "pin-recovery":
		if backup != "" {
			return errors.New("pin-recovery uses the fixed recovery/pre-168 bundle path")
		}
		return pinPrivateAccessRecoveryPoint(ctx, db, root)
	case "prepare":
		return ws.preparePrivateAccessWithBackup(ctx, root, backup, maxAge)
	case "verify-parity":
		var enabled bool
		if err := db.QueryRowContext(ctx, `SELECT enabled FROM ra_private_independent WHERE singleton=1`).Scan(&enabled); err != nil {
			return err
		}
		if !enabled {
			return ws.verifyPrivateAccessPreflight(ctx)
		}
		return ws.VerifyPrivateAccessLegacyParity(ctx)
	default:
		return errors.New("unsupported private access preparation action")
	}
}

func (plan *PrivateAccessDropPlan) collectBytes(ctx context.Context, tx *sql.Tx) error {
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT page_count FROM pragma_page_count)*(SELECT page_size FROM pragma_page_size),
(SELECT freelist_count FROM pragma_freelist_count)*(SELECT page_size FROM pragma_page_size),
(SELECT auto_vacuum FROM pragma_auto_vacuum),
(SELECT COALESCE(sum(pgsize),0) FROM dbstat WHERE name IN ('events','artifacts','cards','documents',
'card_revisions','document_revisions','work_evidence_records','work_observations','work_metadata'))`).
		Scan(&plan.DatabaseBytes, &plan.FreelistBytes, &plan.AutoVacuumMode, &plan.UserDataBytes); err != nil {
		return err
	}
	plan.VacuumPages = defaultIncrementalVacuumPages
	if plan.DatabaseBytes != 0 {
		plan.UserDataShare = float64(plan.UserDataBytes) / float64(plan.DatabaseBytes)
	}
	rows, err := tx.QueryContext(ctx, `
WITH legacy AS (`+privateAccessLegacyObjectsSQL+`), bytes AS (
 SELECT name,sum(pgsize) bytes FROM dbstat WHERE name IN (SELECT name FROM legacy WHERE type IN ('table','index')) GROUP BY name
 UNION ALL SELECT s.tbl_name,sum(d.pgsize) FROM dbstat d JOIN sqlite_schema s ON s.name=d.name
 WHERE s.type='index' AND s.sql IS NULL AND s.tbl_name IN (SELECT name FROM legacy WHERE type='table') GROUP BY s.tbl_name
)
SELECT l.name,l.type,COALESCE(sum(b.bytes),0) FROM legacy l LEFT JOIN bytes b ON b.name=l.name
GROUP BY l.name,l.type ORDER BY l.type,l.name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var object PrivateAccessObject
		if err := rows.Scan(&object.Name, &object.Type, &object.Bytes); err != nil {
			return err
		}
		plan.LegacyObjects = append(plan.LegacyObjects, object)
	}
	return rows.Err()
}
