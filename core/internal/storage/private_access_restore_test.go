package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/primitives"
)

func TestPrivateAccessRestoreAfterFixtureDropAndReplay(t *testing.T) {
	ctx := context.Background()
	ws := scopeFixture(t)
	root := ws.Layout().RootDir
	_, err := ws.DB().Exec(`INSERT INTO threads(id,handle,updated_at,updated_by,body_json)
VALUES('protected','protected','now','owner','{"pm_actor_id":"owner"}')`)
	scopeMust(t, err)
	store := primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	write := func(store *primitives.Store, key string) (primitives.IdempotencyReplay, bool) {
		t.Helper()
		event := map[string]any{"id": key, "type": "custom", "thread_id": "protected", "refs": []string{"thread:protected"}, "payload": map[string]any{"message": key}}
		writeCtx := primitives.WithAccessScope(ctx, primitives.AccessScope{ActorID: "owner"})
		receipt, replayed, err := store.AppendEventWithReplay(writeCtx, "owner", key, key+"-hash", event, nil)
		scopeMust(t, err)
		return receipt, replayed
	}
	original, replayed := write(store, "before-backup")
	if replayed {
		t.Fatal("first write reused an existing receipt")
	}
	receiptJSON := func(receipt primitives.IdempotencyReplay) []byte {
		t.Helper()
		data, err := json.Marshal(receipt)
		scopeMust(t, err)
		return data
	}
	matrix := func(store *primitives.Store) map[string]bool {
		t.Helper()
		decisions := make(map[string]bool)
		for _, actor := range []string{"", "owner", "stranger"} {
			read := primitives.WithRequestAccessScope(primitives.WithPrivateAccessIndex(ctx), primitives.AccessScope{ActorID: actor})
			_, err := store.GetEvent(read, "before-backup")
			if err != nil && !errors.Is(err, primitives.ErrNotFound) {
				t.Fatal(err)
			}
			decisions[actor] = err == nil
		}
		return decisions
	}
	scopeMust(t, ws.InitializePrivateAccessIndex(ctx))
	drainPrivateAccessMatcher(t, ws, true)
	scopeMust(t, ws.preparePrivateAccessScratch(ctx))
	drainPrivateAccessMatcher(t, ws, false)
	_, err = ws.DB().Exec(`UPDATE ra_private_control SET mode='compare'`)
	scopeMust(t, err)
	scopeMust(t, ws.VerifyPrivateAccessLegacyParity(ctx))
	want := matrix(store)
	if !want["owner"] || want["stranger"] || want[""] {
		t.Fatalf("invalid fixture decisions: %v", want)
	}
	_, err = ws.DB().ExecContext(ctx, `UPDATE ra_private_control SET mode='on'`)
	scopeMust(t, err)
	bundle := filepath.Join(t.TempDir(), "pre-drop")
	testPrivateAccessWorkspaceBackup(t, root, bundle, false)
	payload, err := os.ReadFile(filepath.Join(bundle, "workspace", "state.sqlite"))
	scopeMust(t, err)
	// Keep the accepted pre-drop copy stopped. A second branch stands for
	// writes committed after the recovery point and before an incident.
	lateRoot := t.TempDir()
	scopeMust(t, os.WriteFile(NewLayout(lateRoot).DatabasePath, payload, 0600))
	lateWorkspace, err := InitializeWorkspace(ctx, lateRoot)
	scopeMust(t, err)
	lateStore := primitives.NewTestStore(lateWorkspace.DB(), lateWorkspace.Layout().ArtifactContentDir)
	_, replayed = write(lateStore, "after-backup")
	if replayed {
		t.Fatal("fixture late write already existed")
	}
	scopeMust(t, lateWorkspace.Close())
	tx, err := ws.DB().BeginTx(ctx, nil)
	scopeMust(t, err)
	defer tx.Rollback()
	backup, err := verifyPrivateAccessBackupAgainst(ctx, root, bundle, time.Now(), DefaultPrivateAccessBackupMaxAge, tx)
	scopeMust(t, err)
	var plan PrivateAccessDropPlan
	scopeMust(t, plan.collectBytes(ctx, tx))
	scopeMust(t, startPrivateAccessDropTx(ctx, tx, backup, 0, plan))
	scopeMust(t, tx.Commit())
	done, err := continuePrivateAccessDrop(ctx, ws.DB())
	scopeMust(t, err)
	if !done.Complete {
		t.Fatal("fixture retirement did not complete")
	}
	postDropBundle := filepath.Join(t.TempDir(), "post-drop")
	testPrivateAccessWorkspaceBackup(t, root, postDropBundle, false)
	postDropBefore := privateAccessBackupTree(t, postDropBundle)
	postDropProof, err := verifyPrivateAccessBackup(ctx, root, postDropBundle, time.Now(), DefaultPrivateAccessBackupMaxAge)
	scopeMust(t, err)
	postDropBytes, err := os.ReadFile(filepath.Join(postDropBundle, "workspace", "state.sqlite"))
	scopeMust(t, err)
	postDropRoot := t.TempDir()
	postDropPath := NewLayout(postDropRoot).DatabasePath
	scopeMust(t, os.WriteFile(postDropPath, postDropBytes, 0600))
	hash, err := privateAccessFileDigest(ctx, postDropPath)
	scopeMust(t, err)
	if hash != postDropProof.SHA256 {
		t.Fatal("restored post-drop bytes do not match the verified bundle")
	}
	retired, err := InitializeWorkspace(ctx, postDropRoot)
	if err == nil {
		retired.Close()
		t.Fatal("retired backup served before the consumer smoke passed")
	}
	if !strings.Contains(err.Error(), "this build cannot serve a workspace with the legacy index retired") {
		t.Fatalf("post-drop restore failed for an unexpected reason: %v", err)
	}
	if !reflect.DeepEqual(postDropBefore, privateAccessBackupTree(t, postDropBundle)) {
		t.Fatal("restore changed the verified post-drop bundle")
	}
	restoreRoot := t.TempDir()
	restoredLayout := NewLayout(restoreRoot)
	scopeMust(t, os.WriteFile(restoredLayout.DatabasePath, payload, 0600))
	restored, err := InitializeWorkspace(ctx, restoreRoot)
	scopeMust(t, err)
	defer restored.Close()
	scopeMust(t, restored.InitializePrivateAccessIndex(ctx))
	scopeMust(t, verifySQLiteCheck(ctx, restored.DB(), "PRAGMA integrity_check"))
	scopeMust(t, restored.VerifyPrivateAccessLegacyParity(ctx))
	restoredStore := primitives.NewTestStore(restored.DB(), restoredLayout.ArtifactContentDir)
	if got := matrix(restoredStore); !reflect.DeepEqual(got, want) {
		t.Fatalf("restored decisions=%v, pre-drop decisions=%v", got, want)
	}
	got, replayed := write(restoredStore, "before-backup")
	if !replayed || !bytes.Equal(receiptJSON(got), receiptJSON(original)) {
		t.Fatalf("pre-backup write did not return its original receipt: replayed=%t", replayed)
	}
	var count int
	scopeMust(t, restored.DB().QueryRow(`SELECT count(*) FROM events WHERE id='after-backup'`).Scan(&count))
	if count != 0 {
		t.Fatal("post-backup write leaked into the restored snapshot")
	}
	first, replayed := write(restoredStore, "after-backup")
	if replayed {
		t.Fatal("restored snapshot unexpectedly retained a post-backup receipt")
	}
	again, replayed := write(restoredStore, "after-backup")
	if !replayed || !bytes.Equal(receiptJSON(first), receiptJSON(again)) {
		t.Fatal("resubmitted write did not become replayable")
	}
	scopeMust(t, restored.DB().QueryRow(`SELECT count(*) FROM events WHERE id='after-backup'`).Scan(&count))
	if count != 1 {
		t.Fatalf("resubmitted write created %d events", count)
	}
}
