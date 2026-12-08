package auth_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/storage"
)

func TestHostAssertionRefusesUnknownNameWhenCreateIsRefused(t *testing.T) {
	ctx := context.Background()
	ws, err := storage.InitializeWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	db := ws.DB()
	now := time.Now().UTC()
	seedPersonas(t, db, now, []personaSeed{{host: "host-a", name: "plain-one", kind: "derived", tokenAge: time.Hour}})
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO host_keys(id,host_id,public_key,created_at) VALUES('key-a','host-a',?,'2026-01-01T00:00:00Z')`, base64.StdEncoding.EncodeToString(pub)); err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore(db)
	grant := func(ctx context.Context, name string) error {
		signedAt := time.Now().UTC().Format(time.RFC3339)
		msg := "anx-host-agent-token|host-a|key-a|" + name + "|" + signedAt
		_, _, err := store.IssueHostAgentToken(ctx, "host-a", "key-a", name, signedAt, base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(msg))))
		return err
	}
	refused := auth.WithRefusePersonaCreate(ctx)
	err = grant(refused, "missing-one")
	var unknown *auth.PersonaUnknownError
	if !errors.As(err, &unknown) || unknown.Name != "missing-one" {
		t.Fatalf("missing name: %v", err)
	}
	if err := grant(refused, "plain-one"); err != nil {
		t.Fatalf("existing name: %v", err)
	}
	if err := grant(ctx, "created-one"); err != nil {
		t.Fatalf("default create: %v", err)
	}
}
