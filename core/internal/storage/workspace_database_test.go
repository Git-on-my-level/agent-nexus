package storage

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceDatabaseUsesCreationUmask(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "state.sqlite")
	if _, err := initializeWorkspaceDatabase(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	reference := filepath.Join(root, "reference")
	f, err := os.OpenFile(reference, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	expected, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode().Perm() != expected.Mode().Perm() {
		t.Fatalf("database mode = %o, want %o", got.Mode().Perm(), expected.Mode().Perm())
	}
}

func TestWorkspaceDatabaseInitializesWithoutHardlinks(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.sqlite")
	attempted := false
	link := func(_, _ string) error {
		attempted = true
		return os.ErrPermission
	}
	if _, err := initializeWorkspaceDatabaseWithLink(ctx, path, link); err != nil {
		t.Fatal(err)
	}
	if !attempted {
		t.Fatal("did not exercise the hardlink fallback")
	}
	db, err := sql.Open("sqlite", sqliteDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var mode int
	if err := db.QueryRowContext(ctx, `PRAGMA auto_vacuum`).Scan(&mode); err != nil || mode != 2 {
		t.Fatalf("published auto_vacuum mode = %d, %v", mode, err)
	}
}
