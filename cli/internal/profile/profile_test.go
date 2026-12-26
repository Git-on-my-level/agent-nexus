package profile

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSaveLoadAndListProfiles(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	if err := EnsureDirs(home); err != nil {
		t.Fatalf("ensure dirs: %v", err)
	}
	path := ProfilePath(home, "agent-one")
	jsonMode := true
	if err := Save(path, Profile{Agent: "agent-one", BaseURL: "http://127.0.0.1:8000", JSON: &jsonMode}); err != nil {
		t.Fatalf("save profile: %v", err)
	}

	loaded, ok, err := Load(path)
	if err != nil {
		t.Fatalf("load profile: %v", err)
	}
	if !ok {
		t.Fatal("expected profile to exist")
	}
	if loaded.Agent != "agent-one" || loaded.BaseURL != "http://127.0.0.1:8000" {
		t.Fatalf("unexpected profile payload: %#v", loaded)
	}
	if loaded.JSON == nil || !*loaded.JSON {
		t.Fatalf("expected persisted json mode in profile, got %#v", loaded.JSON)
	}
	if loaded.Version != ProfileVersion {
		t.Fatalf("unexpected profile version: %d", loaded.Version)
	}

	agents, err := ListAgents(home)
	if err != nil {
		t.Fatalf("list agents: %v", err)
	}
	if len(agents) != 1 || agents[0] != "agent-one" {
		t.Fatalf("unexpected agent list: %#v", agents)
	}
}

func TestGenerateSaveLoadPrivateKey(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	if err := EnsureDirs(home); err != nil {
		t.Fatalf("ensure dirs: %v", err)
	}
	publicKey, privateKey, err := GenerateEd25519KeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}
	if publicKey == "" {
		t.Fatal("expected public key")
	}
	if len(privateKey) != ed25519.PrivateKeySize {
		t.Fatalf("unexpected private key length: %d", len(privateKey))
	}

	keyPath := KeyPath(home, "agent-one")
	if err := SavePrivateKey(keyPath, privateKey); err != nil {
		t.Fatalf("save private key: %v", err)
	}
	loaded, err := LoadPrivateKey(keyPath)
	if err != nil {
		t.Fatalf("load private key: %v", err)
	}
	if string(loaded) != string(privateKey) {
		t.Fatal("loaded private key does not match saved key")
	}
	if filepath.Ext(keyPath) != ".ed25519" {
		t.Fatalf("unexpected key path extension: %s", keyPath)
	}
}

func TestConcurrentAtomicSaveAndKeyWrite(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	profPath := ProfilePath(home, "race-agent")
	keyPath := KeyPath(home, "race-agent")
	_, priv, err := GenerateEd25519KeyPair()
	if err != nil {
		t.Fatalf("generate key pair: %v", err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := Save(profPath, Profile{Agent: "race-agent", BaseURL: "http://127.0.0.1:8000"}); err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			if err := SavePrivateKey(keyPath, priv); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent write failed: %v", err)
	}

	if st, err := os.Stat(profPath); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected profile stat: st=%v err=%v", st, err)
	}
	if st, err := os.Stat(keyPath); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected key stat: st=%v err=%v", st, err)
	}
	if _, ok, err := Load(profPath); err != nil || !ok {
		t.Fatalf("Load after concurrent Save: ok=%v err=%v", ok, err)
	}
	if loadedKey, err := LoadPrivateKey(keyPath); err != nil || !loadedKey.Equal(priv) {
		t.Fatalf("LoadPrivateKey after concurrent SavePrivateKey: err=%v", err)
	}
}
