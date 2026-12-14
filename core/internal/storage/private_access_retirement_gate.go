package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

// PrivateAccessDropBundlePath is the default pre-drop backup bundle: a backup
// of the stopped workspace taken immediately before drop, with the same
// manifest and SHA256SUMS contract as the pre-phase2 recovery bundle.
func PrivateAccessDropBundlePath(root string) string {
	return filepath.Join(root, "recovery", "pre-drop")
}

// PrivateAccessRetirementStatus is the stable access-index plan/status
// document for the legacy ledger retirement.
type PrivateAccessRetirementStatus struct {
	JournalVersion     int    `json:"journal_version"`
	Mode               string `json:"mode"`
	IndependentEnabled bool   `json:"independent_enabled"`
	ScanPending        bool   `json:"scan_pending"`
	Settled            bool   `json:"settled"`
	ProvenanceComplete bool   `json:"provenance_complete"`
	// ParityChecked reports whether the full owner-vs-closure diff ran
	// (plan and drop). status skips it: it scans the whole legacy ledger.
	ParityChecked  bool   `json:"parity_checked"`
	ParityMissing  int64  `json:"parity_missing"`
	ParityExtra    int64  `json:"parity_extra"`
	RecoveryPinned bool   `json:"recovery_pinned"`
	RecoveryPath   string `json:"recovery_path"`
	BundlePath     string `json:"bundle_path"`
	BundleVerified bool   `json:"bundle_verified"`
	Phase          string `json:"retirement_phase"`
	Retired        bool   `json:"retired"`
	// LegacyRetired reports that the legacy edge ledger is physically gone
	// (also true while a resumable drop is still draining other tables).
	LegacyRetired bool     `json:"legacy_retired"`
	BlockedBy     []string `json:"blocked_by,omitempty"`
	// Plan lists every matched object with its classification.
	Plan []PrivateAccessDropPlanEntry `json:"plan,omitempty"`
}

// PrivateAccessDropPlanEntry is one classified sqlite_schema object.
type PrivateAccessDropPlanEntry struct {
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	Disposition string   `json:"disposition"` // retire or replace
	Reason      string   `json:"reason"`
	Installs    []string `json:"installs,omitempty"`
}

// readPrivateAccessRetirementPrerequisites checks everything drop needs
// except the bundle, inside the caller's transaction. A complete or partly
// run retirement reports its phase and no blockers. Only parity scans the
// legacy ledger (O(ledger)); without it every probe is a singleton read or
// a sqlite_schema lookup.
func readPrivateAccessRetirementPrerequisites(ctx context.Context, tx *sql.Tx, root string, parity bool) (PrivateAccessRetirementStatus, error) {
	status := PrivateAccessRetirementStatus{RecoveryPath: PrePhase2RecoveryPath(root)}
	present, err := sqliteTableExists(ctx, tx, "ra_private_migration")
	if err != nil {
		return status, err
	}
	if !present {
		status.BlockedBy = append(status.BlockedBy, "the private access index is not installed")
		return status, nil
	}
	var provenancePhase int
	if err := tx.QueryRowContext(ctx, `SELECT version,phase FROM ra_private_migration`).Scan(&status.JournalVersion, &provenancePhase); err != nil {
		return status, err
	}
	status.ProvenanceComplete = provenancePhase == len(privateAccessProvenancePages)
	if status.Phase, err = readPrivateAccessRetirementPhase(ctx, tx); err != nil {
		return status, err
	}
	status.Retired = status.Phase == "complete"
	if err := tx.QueryRowContext(ctx, "SELECT "+resourceaccess.PrivateLegacyRetiredSQL).Scan(&status.LegacyRetired); err != nil {
		return status, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT c.mode,COALESCE(i.enabled,0),EXISTS(SELECT 1 FROM ra_private_pending_scan)
FROM ra_private_control c LEFT JOIN ra_private_independent i ON i.singleton=1 WHERE c.singleton=1`).
		Scan(&status.Mode, &status.IndependentEnabled, &status.ScanPending); err != nil {
		return status, err
	}
	var mode string
	if err := tx.QueryRowContext(ctx, resourceaccess.PrivateReadProofSQL).Scan(&mode, &status.Settled); err != nil {
		return status, err
	}
	pin, claim, err := readRecoveryPinRows(ctx, tx)
	if err != nil {
		return status, err
	}
	_, dirErr := os.Stat(status.RecoveryPath)
	status.RecoveryPinned = (pin != nil || claim != nil) && dirErr == nil
	if status.Phase != "" {
		return status, nil
	}
	block := func(format string, args ...any) {
		status.BlockedBy = append(status.BlockedBy, fmt.Sprintf(format, args...))
	}
	switch {
	case status.JournalVersion != privateAccessIndependentVersion:
		block("journal version is %d; run access-index prepare to move to the independent writer (%d)", status.JournalVersion, privateAccessIndependentVersion)
	case !status.IndependentEnabled:
		block("the independent writer is not enabled; run access-index prepare")
	}
	if !status.ProvenanceComplete {
		block("the Release A provenance copy has not finished")
	}
	if status.ScanPending {
		block("an independent scan is pending; let core drain it before dropping")
	}
	if status.Mode != "on" {
		block("the reader mode is %q; switch to on (set-mode on) and serve settled reads before dropping", status.Mode)
	} else if !status.Settled {
		block("the independent reader is not settled")
	}
	if !status.RecoveryPinned {
		block("no pre-phase2 recovery pin evidence at %s (run pin-recovery first)", status.RecoveryPath)
	}
	if !parity {
		return status, nil
	}
	legacy, err := sqliteTableExists(ctx, tx, "resource_access_admission_owners")
	if err != nil {
		return status, err
	}
	if legacy && status.IndependentEnabled {
		status.ParityChecked = true
		const live = `SELECT kind,id,unconditional,CAST(owner AS TEXT) FROM resource_access_admission_owners WHERE ledger=2`
		const projected = `SELECT kind,id,unconditional,CAST(owner AS TEXT) FROM ra_private_closure`
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM (`+live+` EXCEPT `+projected+`)),(SELECT count(*) FROM (`+projected+` EXCEPT `+live+`))`).
			Scan(&status.ParityMissing, &status.ParityExtra); err != nil {
			return status, err
		}
		if status.ParityMissing != 0 || status.ParityExtra != 0 {
			block("the independent closure differs from the legacy owners (%d missing, %d extra); run verify-parity and investigate", status.ParityMissing, status.ParityExtra)
		}
	}
	return status, nil
}

// PlanPrivateAccessDrop reports prerequisites and the classified plan without
// writing. With verifyBundle it also verifies the pre-drop bundle; that needs
// core stopped for the zero-scratch fast path (see VerifyBundle notes).
func PlanPrivateAccessDrop(ctx context.Context, root, bundle string, verifyBundle bool) (PrivateAccessRetirementStatus, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return PrivateAccessRetirementStatus{}, err
	}
	db, err := OpenMaintenanceDatabase(root, verifyBundle)
	if err != nil {
		return PrivateAccessRetirementStatus{}, err
	}
	defer db.Close()
	// The bundle check holds the writer so its snapshot digest is the live
	// state; it never writes and rolls back.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: !verifyBundle})
	if err != nil {
		return PrivateAccessRetirementStatus{}, err
	}
	defer tx.Rollback()
	status, err := readPrivateAccessRetirementPrerequisites(ctx, tx, root, true)
	if err != nil {
		return status, err
	}
	status.BundlePath = bundle
	if status.Phase == "" {
		if err := planPrivateAccessDropObjects(ctx, tx, &status); err != nil {
			status.BlockedBy = append(status.BlockedBy, err.Error())
		}
		if verifyBundle {
			if _, err := verifyPrivateAccessDropBundle(ctx, tx, root, bundle, false); err != nil {
				status.BlockedBy = append(status.BlockedBy, err.Error())
			} else {
				status.BundleVerified = true
			}
		}
	}
	return status, nil
}

// ReadPrivateAccessRetirementStatus is the fast status document for
// access-index status and set-mode: singleton rows, sqlite_schema and the
// recovery pin only. It never runs the full-ledger parity diff or the
// classified plan; those belong to plan and drop.
func ReadPrivateAccessRetirementStatus(ctx context.Context, db *sql.DB, root string) (PrivateAccessRetirementStatus, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return PrivateAccessRetirementStatus{}, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return PrivateAccessRetirementStatus{}, err
	}
	defer tx.Rollback()
	status, err := readPrivateAccessRetirementPrerequisites(ctx, tx, root, false)
	status.BundlePath = PrivateAccessDropBundlePath(root)
	return status, err
}

func planPrivateAccessDropObjects(ctx context.Context, tx *sql.Tx, status *PrivateAccessRetirementStatus) error {
	objects, err := selectPrivateAccessLegacyObjects(ctx, tx)
	if err != nil {
		return err
	}
	replacements, err := privateAccessRetirementReplacements(ctx, tx)
	if err != nil {
		return err
	}
	plan, err := classifyPrivateAccessLegacyObjects(objects, replacements)
	if err != nil {
		return err
	}
	for _, d := range plan {
		entry := PrivateAccessDropPlanEntry{Type: d.Object.Type, Name: d.Object.Name, Disposition: "retire", Reason: d.Reason}
		if len(d.Replace) != 0 {
			entry.Disposition = "replace"
			for _, ddl := range d.Replace {
				entry.Installs = append(entry.Installs, privateAccessDDLName(ddl))
			}
		}
		status.Plan = append(status.Plan, entry)
	}
	return nil
}

func verifyPrivateAccessDropBundle(ctx context.Context, tx *sql.Tx, root, bundle string, fast bool) (PrivateAccessBackup, error) {
	if strings.TrimSpace(bundle) == "" {
		return PrivateAccessBackup{}, errors.New("no pre-drop bundle given")
	}
	if _, err := os.Stat(bundle); err != nil {
		return PrivateAccessBackup{}, fmt.Errorf("pre-drop bundle: %w", err)
	}
	proof, err := verifyPrivateAccessBundle(ctx, privateAccessBundleCheck{root: root, bundle: bundle, now: time.Now(), live: tx, fastColdBundle: fast})
	if err != nil {
		return proof, fmt.Errorf("verify pre-drop bundle: %w", err)
	}
	return proof, nil
}

// RunPrivateAccessDrop retires the legacy ledger of a stopped workspace. The
// first run checks every prerequisite, verifies the pre-drop bundle against
// the live database and commits the fence transaction. Every run then
// resumes the drain, atom-body GC and reclaim from the journal, so an
// interrupted drop is finished by running it again.
func RunPrivateAccessDrop(ctx context.Context, root, bundle string) (PrivateAccessDropResult, error) {
	return runPrivateAccessDrop(ctx, root, bundle, defaultPrivateAccessDrain)
}

// PrivateAccessDropOptions selects offline optimizations independently.
type PrivateAccessDropOptions struct {
	DeferReclaim, DirectDrop, FastColdBundle bool
}

// RunPrivateAccessDropWithOptions applies options to this run, including resumes.
func RunPrivateAccessDropWithOptions(ctx context.Context, root, bundle string, options PrivateAccessDropOptions) (PrivateAccessDropResult, error) {
	config := defaultPrivateAccessDrain
	config.PrivateAccessDropOptions = options
	return runPrivateAccessDrop(ctx, root, bundle, config)
}

func runPrivateAccessDrop(ctx context.Context, root, bundle string, config privateAccessDrainConfig) (PrivateAccessDropResult, error) {
	var result PrivateAccessDropResult
	root, err := filepath.Abs(root)
	if err != nil {
		return result, err
	}
	lease, err := acquireScopeProcessLock(filepath.Join(root, ".scope-serving.lock"))
	if err != nil {
		return result, fmt.Errorf("stop core before access-index drop: %w", err)
	}
	defer lease.Close()
	db, err := OpenMaintenanceDatabase(root, true)
	if err != nil {
		return result, err
	}
	defer db.Close()
	path, err := filepath.Abs(NewLayout(root).DatabasePath)
	if err != nil {
		return result, err
	}
	if err := beginPrivateAccessDrop(ctx, db, root, bundle, path, config.FastColdBundle); err != nil {
		return result, err
	}
	return continuePrivateAccessRetirement(ctx, db, path, config)
}

func beginPrivateAccessDrop(ctx context.Context, db *sql.DB, root, bundle, path string, fast bool) error {
	// BEGIN IMMEDIATE itself creates WAL/SHM. Capture pre-existing sidecars
	// before the first connection opens, but allow journaled crash recovery.
	var coldErr error
	if fast {
		coldErr = requireNoColdSidecars(path)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	status, err := readPrivateAccessRetirementPrerequisites(ctx, tx, root, true)
	if err != nil {
		return err
	}
	if status.Phase != "" {
		if status.JournalVersion != privateAccessRetirementVersion {
			return fmt.Errorf("retirement journal phase %q with private access journal %d; restore the pre-drop bundle", status.Phase, status.JournalVersion)
		}
		return nil // resume
	}
	if len(status.BlockedBy) != 0 {
		return fmt.Errorf("legacy access retirement is blocked: %s", strings.Join(status.BlockedBy, "; "))
	}
	if coldErr != nil {
		return coldErr
	}
	proof, err := verifyPrivateAccessDropBundle(ctx, tx, root, bundle, fast)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if _, err := startPrivateAccessDropTx(ctx, tx, proof, info.Size()); err != nil {
		return err
	}
	return tx.Commit()
}

// requireServablePrivateAccessRetirement refuses to serve a workspace whose
// retirement started but has not completed: its legacy triggers are gone
// while some legacy tables remain, so neither reader is whole.
func requireServablePrivateAccessRetirement(ctx context.Context, q queryRower) error {
	phase, err := readPrivateAccessRetirementPhase(ctx, q)
	if err != nil || phase == "" || phase == "complete" {
		return err
	}
	return fmt.Errorf("legacy access retirement stopped in phase %q; rerun anx-core storage-maintenance access-index drop to finish it before serving", phase)
}

// requireRetiredPrivateAccess is the startup check of a journal-177 workspace:
// retirement completed, the independent writer owns the projection in on
// mode, and no legacy table or reference has reappeared.
func requireRetiredPrivateAccess(ctx context.Context, tx *sql.Tx) error {
	phase, err := readPrivateAccessRetirementPhase(ctx, tx)
	if err != nil {
		return err
	}
	if phase != "complete" {
		return fmt.Errorf("private access journal %d without a completed retirement (phase %q); rerun access-index drop", privateAccessRetirementVersion, phase)
	}
	var mode string
	var enabled bool
	if err := tx.QueryRowContext(ctx, `SELECT c.mode,COALESCE(i.enabled,0) FROM ra_private_control c
LEFT JOIN ra_private_independent i ON i.singleton=1 WHERE c.singleton=1`).Scan(&mode, &enabled); err != nil {
		return err
	}
	if mode != "on" || !enabled {
		return fmt.Errorf("retired workspace has reader mode %q and independent writer enabled=%t; only the settled independent reader can serve it", mode, enabled)
	}
	return requireNoPrivateAccessLegacyReferences(ctx, tx, true)
}

// privateAccessLegacyRetired reports whether retirement has started. Jobs
// that maintain the legacy ledger stop for good from that point: their
// triggers are gone and their tables are being drained.
func (w *Workspace) privateAccessLegacyRetired(ctx context.Context) (bool, error) {
	phase, err := readPrivateAccessRetirementPhase(ctx, w.db)
	return phase != "", err
}

// PrivateAccessBackupVerifyTmpEnv names the scratch volume for decoding a
// bundle when the zero-scratch streaming check cannot run (a live WAL, or an
// uncompressed bundle). It needs the decoded size plus an 8 GiB floor.
const PrivateAccessBackupVerifyTmpEnv = privateAccessBackupTempEnv

// PreparePrivateAccessIndependentAt runs access-index prepare against a
// workspace root from host maintenance. It is one write transaction and is
// safe while core serves.
func PreparePrivateAccessIndependentAt(ctx context.Context, root string) error {
	db, err := OpenMaintenanceDatabase(root, true)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := preparePrivateAccessIndependentTx(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}
