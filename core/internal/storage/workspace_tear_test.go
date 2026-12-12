package storage_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"

	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/storage"
)

func TestTearWorkspaceWrite(t *testing.T) {
	if testing.Short() {
		t.Skip("opens the full workspace and interrupts a SQLite writer subprocess")
	}
	ctx := context.Background()
	open := func(root string) (*storage.Workspace, *primitives.Store) {
		t.Helper()
		ws, err := storage.InitializeWorkspace(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		return ws, primitives.NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
	}
	const crash = 73
	if id := os.Getenv("ANX_TEST_TEAR_THREAD"); id != "" {
		ws, store := open(".")
		if _, err := store.PatchThread(ctx, "owner", id, map[string]any{"title": "committed"}, nil); err != nil {
			t.Fatal(err)
		}
		tx, err := ws.DB().BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		var changed string
		if err := tx.QueryRowContext(ctx, `UPDATE threads SET body_json='{"title":"torn"}' WHERE id=? RETURNING id`, id).Scan(&changed); err != nil {
			t.Fatal(err)
		}
		// Lose the writer with a real pending change, before commit or Close.
		os.Exit(crash)
	}

	root := t.TempDir()
	ws, store := open(root)
	created, err := store.CreateThread(ctx, "owner", map[string]any{"title": "initial"})
	if err != nil {
		t.Fatal(err)
	}
	id := created.Thread["id"].(string)
	if err := ws.Close(); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestTearWorkspaceWrite$")
	cmd.Dir = root
	cmd.Env = []string{"HOME=" + root, "TMPDIR=" + root, "ANX_TEST_TEAR_THREAD=" + id}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != crash {
		t.Fatalf("writer did not reach crash point: %v %s", err, out)
	}

	for _, want := range []string{"committed", "recovered"} {
		ws, store := open(root)
		got, err := store.GetThread(ctx, id)
		if err != nil || got["title"] != want {
			t.Fatalf("want %q after reopen, got %v: %v", want, got, err)
		}
		if want == "committed" {
			if _, err := store.PatchThread(ctx, "owner", id, map[string]any{"title": "recovered"}, nil); err != nil {
				t.Fatal(err)
			}
		}
		if err := ws.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
