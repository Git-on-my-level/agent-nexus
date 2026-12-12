package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func pinEvidenceLedgerMax(t *testing.T, root, step string) (int64, bool) {
	t.Helper()
	db, err := OpenMaintenanceDatabase(root, false)
	scopeMust(t, err)
	defer db.Close()
	var ledgerMax int64
	err = db.QueryRow(`SELECT ledger_max FROM `+recoveryEvidenceTable+` WHERE step=?`, step).Scan(&ledgerMax)
	if err != nil {
		return 0, false
	}
	return ledgerMax, true
}

func ledgerHas(t *testing.T, root string, version int) bool {
	t.Helper()
	db, err := OpenMaintenanceDatabase(root, false)
	scopeMust(t, err)
	defer db.Close()
	var recorded bool
	scopeMust(t, db.QueryRow(`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=?)`, version).Scan(&recorded))
	return recorded
}

// A workspace at 173 with a pre-phase2 pin upgrades to 174 on its first gated
// start, and the claim is recorded against the pinned 173 ledger.
func TestServingUpgradeFrom173AppliesPhase2AndClaimsPin(t *testing.T) {
	ctx := context.Background()
	setPhase2Gate(t, true)
	root := establishedPinWorkspace(t)
	writePinBundle(t, root, root, PrePhase2RecoveryPath(root))
	pin, err := pinRecovery(t, root, false)
	scopeMust(t, err)
	if pin.LedgerMax != compressionVersion-1 {
		t.Fatalf("pinned ledger_max = %d, want %d", pin.LedgerMax, compressionVersion-1)
	}
	ws, err := InitializeServingWorkspace(ctx, root)
	scopeMust(t, err)
	scopeMust(t, ws.Close())
	if !ledgerHas(t, root, compressionVersion) {
		t.Fatalf("gated start did not apply migration %d", compressionVersion)
	}
	for _, step := range []string{prePhase2RecoveryStep, prePhase2ClaimedStep} {
		if got, ok := pinEvidenceLedgerMax(t, root, step); !ok || got != compressionVersion-1 {
			t.Fatalf("%s evidence ledger_max = %d, %v", step, got, ok)
		}
	}
	status, err := ReadRecoveryPinStatus(ctx, root)
	scopeMust(t, err)
	if !status.Claimed || status.Required || status.Reason != "phase2-applied" || status.LedgerMax < compressionVersion {
		t.Fatalf("status after upgrade = %+v", status)
	}
	// Later starts accept the claimed workspace.
	ws, err = InitializeServingWorkspace(ctx, root)
	scopeMust(t, err)
	scopeMust(t, ws.Close())
}

// Reproduces upgrading a pre-Phase-2 Release A workspace whose installed
// ra_private_history_revision_delete and ra_private_history_card_prune triggers
// still read raw content_refs_json (the exact schema created by v0.13.103
// anx-core binaries with EnablePrivateAccessReleaseA enabled).
func TestServingUpgradeFrom173RewritesReleaseAHistoryTriggers(t *testing.T) {
	ctx := context.Background()
	setPhase2Gate(t, true)
	root := establishedPinWorkspace(t)
	execPinDB(t, root,
		`DROP TRIGGER IF EXISTS ra_private_history_revision_delete`,
		`DROP TRIGGER IF EXISTS ra_private_history_card_prune`,
		`CREATE TRIGGER ra_private_history_revision_delete BEFORE DELETE ON document_revisions WHEN 1 BEGIN
			INSERT INTO ra_private_provenance_atoms
			SELECT e.source_kind,e.source_id,e.target_ref,CAST(e.target_ref AS BLOB)
			FROM json_each(anx_resource_json_refs(CAST((SELECT a.content_refs_json FROM artifacts a WHERE a.id=OLD.artifact_id) AS BLOB))) j
			CROSS JOIN resource_access_edges e WHERE e.source_kind='document_history' AND e.source_id=OLD.document_id ON CONFLICT DO NOTHING;
		END`,
		`CREATE TRIGGER ra_private_history_card_prune BEFORE UPDATE OF content_refs_json ON artifacts
			WHEN OLD.content_refs_json IS NOT NULL AND NEW.content_refs_json IS NOT NULL
			AND instr(OLD.content_refs_json,'$anx-ref-text$')>0 AND instr(NEW.content_refs_json,'$anx-ref-text$')=0
		BEGIN
			INSERT INTO ra_private_provenance_atoms
			SELECT e.source_kind,e.source_id,e.target_ref,CAST(e.target_ref AS BLOB)
			FROM json_each(anx_resource_json_refs(CAST(OLD.content_refs_json AS BLOB))) j
			CROSS JOIN resource_access_edges e WHERE e.source_kind='artifact' AND e.source_id=OLD.id ON CONFLICT DO NOTHING;
		END`,
	)
	writePinBundle(t, root, root, PrePhase2RecoveryPath(root))
	if _, err := pinRecovery(t, root, false); err != nil {
		t.Fatalf("pin pre-phase2 Release A workspace: %v", err)
	}
	ws, err := InitializeServingWorkspace(ctx, root)
	if err != nil {
		t.Fatalf("upgrade Release A workspace to Phase 2: %v", err)
	}
	scopeMust(t, ws.Close())
	if !ledgerHas(t, root, compressionVersion) {
		t.Fatalf("migration %d not recorded", compressionVersion)
	}
}

// A failed 174 leaves the claim committed, so the next start after a repair
// is not refused as stale or unpinned.
func TestServingUpgradeClaimSurvivesFailedPhase2Migration(t *testing.T) {
	ctx := context.Background()
	setPhase2Gate(t, true)
	root := establishedPinWorkspace(t)
	writePinBundle(t, root, root, PrePhase2RecoveryPath(root))
	_, err := pinRecovery(t, root, false)
	scopeMust(t, err)
	// A raw reader of the manifest column makes 174 refuse to install.
	execPinDB(t, root, `CREATE VIEW raw_manifest AS SELECT json_valid(a.content_refs_json) FROM artifacts a`)
	if ws, err := InitializeServingWorkspace(ctx, root); err == nil || !strings.Contains(err.Error(), "raw_manifest") {
		if ws != nil {
			ws.Close()
		}
		t.Fatalf("serving start with a raw reader: %v", err)
	}
	if ledgerHas(t, root, compressionVersion) {
		t.Fatal("a refused migration was recorded")
	}
	if _, ok := pinEvidenceLedgerMax(t, root, prePhase2ClaimedStep); !ok {
		t.Fatal("the claim did not commit before migrations")
	}
	execPinDB(t, root, `DROP VIEW raw_manifest`)
	ws, err := InitializeServingWorkspace(ctx, root)
	scopeMust(t, err)
	scopeMust(t, ws.Close())
	if !ledgerHas(t, root, compressionVersion) {
		t.Fatal("repaired start did not apply Phase 2")
	}
}

func TestStorageCompressionRefusesDraftCopy(t *testing.T) {
	ctx := context.Background()
	root := establishedPinWorkspace(t)
	execPinDB(t, root, compressionStateDDL,
		`INSERT INTO schema_migrations(version,applied_at) VALUES(164,'draft')`)
	db, err := OpenMaintenanceDatabase(root, true)
	scopeMust(t, err)
	defer db.Close()
	err = applyMigration(ctx, db, storageCompressionMigration)
	if err == nil || !strings.Contains(err.Error(), "draft build") {
		t.Fatalf("draft copy migration: %v", err)
	}
	if ledgerHas(t, root, compressionVersion) {
		t.Fatal("draft copy recorded migration 174")
	}
	// The gate does not mistake a draft copy for an unpinned workspace: the
	// migration itself refuses it, with a recovery instruction.
	if ws, err := InitializeServingWorkspace(ctx, root); err == nil || !strings.Contains(err.Error(), "draft build") {
		if ws != nil {
			ws.Close()
		}
		t.Fatalf("serving start of a draft copy: %v", errors.Unwrap(err))
	}
}
