package hostidentity

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func generateTestKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return priv
}

func TestWorkspaceKey(t *testing.T) {
	t.Parallel()

	if got := WorkspaceKey("ws_alpha-1", "https://example.test"); got != "ws_alpha-1" {
		t.Fatalf("valid workspace id altered: %q", got)
	}
	a := WorkspaceKey("../bad", "https://example.test/ws/")
	b := WorkspaceKey("", "https://example.test/ws")
	if a != b || len(a) != 24 {
		t.Fatalf("fallback key mismatch: a=%q b=%q", a, b)
	}
}

func TestSaveLoadListAndKeyRoundTrip(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	priv := generateTestKey(t)
	h := Host{
		ID:            "host-1",
		KeyID:         "key-1",
		Slug:          "devbox",
		WorkspaceID:   "ws_prod",
		WorkspaceSlug: "prod",
		BaseURL:       "https://ws.example.test/",
	}

	if err := SaveAt(configDir, h, priv); err != nil {
		t.Fatalf("SaveAt: %v", err)
	}

	// Trailing slash normalization in LoadAt.
	loaded, ok, err := LoadAt(configDir, "https://ws.example.test")
	if err != nil || !ok {
		t.Fatalf("LoadAt: ok=%v err=%v", ok, err)
	}
	if loaded.ID != h.ID || loaded.KeyID != h.KeyID || loaded.WorkspaceID != h.WorkspaceID {
		t.Fatalf("unexpected loaded host: %+v", loaded)
	}

	// Non-matching base URL returns !ok without error.
	if _, found, err := LoadAt(configDir, "https://other.example.test"); err != nil || found {
		t.Fatalf("unexpected match for other base URL: found=%v err=%v", found, err)
	}

	gotKey, err := Key(loaded)
	if err != nil {
		t.Fatalf("Key: %v", err)
	}
	if !gotKey.Equal(priv) {
		t.Fatal("loaded key did not match saved key")
	}

	// Strict owner-only mode check on key file and host directory.
	if err := os.Chmod(loaded.PrivateKeyPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Key(loaded); err == nil {
		t.Fatal("expected Key to reject group/world readable key file")
	}
	if err := os.Chmod(loaded.PrivateKeyPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(loaded.PrivateKeyPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Key(loaded); err == nil {
		t.Fatal("expected Key to reject group/world readable host directory")
	}
}

func TestSaveAtValidationAndPartialFailureCleanup(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	priv := generateTestKey(t)

	// Invalid key length must fail before creating files.
	if err := SaveAt(configDir, Host{ID: "h1", BaseURL: "https://a.example.test", WorkspaceID: "ws_badkey"}, ed25519.PrivateKey("short")); err == nil {
		t.Fatal("expected error for invalid key length")
	}
	if _, err := os.Stat(DirAt(configDir, "ws_badkey", "https://a.example.test")); !os.IsNotExist(err) {
		t.Fatalf("directory should not be created on invalid key: err=%v", err)
	}

	// Empty ID/BaseURL must fail before creating files.
	if err := SaveAt(configDir, Host{ID: "", BaseURL: "https://a.example.test", WorkspaceID: "ws_noid"}, priv); err == nil {
		t.Fatal("expected error for missing host id")
	}
	if err := SaveAt(configDir, Host{ID: "h1", BaseURL: "  ", WorkspaceID: "ws_nourl"}, priv); err == nil {
		t.Fatal("expected error for missing base_url")
	}

	// If host.json already exists (forcing O_EXCL failure), SaveAt must clean up
	// the newly created host.ed25519 so retries are not wedged.
	dir := DirAt(configDir, "ws_partial", "https://partial.example.test")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "host.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := SaveAt(configDir, Host{ID: "h2", BaseURL: "https://partial.example.test", WorkspaceID: "ws_partial"}, priv)
	if err == nil {
		t.Fatal("expected O_EXCL failure when host.json exists")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "host.ed25519")); !os.IsNotExist(statErr) {
		t.Fatalf("partial host.ed25519 leaked after host.json failure: statErr=%v", statErr)
	}
}

func TestLoadAtRejectsMultipleHostsForSameURL(t *testing.T) {
	t.Parallel()

	configDir := t.TempDir()
	priv := generateTestKey(t)
	for _, ws := range []string{"ws_one", "ws_two"} {
		if err := SaveAt(configDir, Host{ID: "host-" + ws, WorkspaceID: ws, BaseURL: "https://dup.example.test"}, priv); err != nil {
			t.Fatalf("SaveAt %s: %v", ws, err)
		}
	}
	_, _, err := LoadAt(configDir, "https://dup.example.test")
	if err == nil || !strings.Contains(err.Error(), "multiple enrolled hosts") {
		t.Fatalf("expected multiple hosts error, got %v", err)
	}
}
