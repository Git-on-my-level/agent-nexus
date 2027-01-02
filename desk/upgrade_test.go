package desk

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestV20Upgrade(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "v20.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(schema)
	const original = `{"idempotency_key":"old","title":"Ship?","body":"","subject_ref":"","situation":"","impact":"","approval":false,"recommendation":"","why":"","options":[{"label":"Yes","value":"yes"}],"review_links":null}`
	hash := sha256.Sum256([]byte("[" + original + ",false]"))
	exec("INSERT INTO desk_agents VALUES('w','a',?)", []byte("hash"))
	exec("INSERT INTO desk_asks VALUES('w','t','a','old',?,?,0)", hash[:], []byte(original))
	const created = `{"kind":"create","actor":{"kind":"agent","id":"a"},"created_at":"2026-12-26T00:00:00Z"}`
	const decided = `{"kind":"decide","body":"yes","actor":{"kind":"human","id":"h"},"created_at":"2026-12-27T00:00:00Z"}`
	const answer = `{"response_text":"yes","assurance":3,"human":"h","created_at":"2026-12-27T00:00:00Z"}`
	exec("INSERT INTO desk_threads VALUES('w','t','a',2,'needs_agent',NULL,NULL,?,?)", time.Now().UnixNano(), []byte(decided))
	exec("INSERT INTO desk_entries VALUES('w','t',1,?),('w','t',2,?)", []byte(created), []byte(decided))
	exec("INSERT INTO desk_answers VALUES('w','t',2,?)", []byte(answer))
	exec("INSERT INTO desk_outbox VALUES('w','first','t',?),('w','second','t',?)",
		[]byte(`{"workspace_id":"w","thread_id":"t","ask_id":"t","delivery_id":"first","kind":"create","entry":`+created+`}`),
		[]byte(`{"workspace_id":"w","thread_id":"t","ask_id":"t","delivery_id":"second","kind":"decide","entry":`+decided+`,"answer":`+answer+`}`))
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		a := s.In("w")
		r, err := a.Create(ctx, "a", Ask{Title: "Ship?", Key: "old", Options: []Option{{Label: "Yes", Value: "yes"}}}, false)
		if err != nil || r.ID != "t" {
			t.Fatal(r, err)
		}
		th, err := a.Get(ctx, "w", "t")
		if err != nil || th.Mailbox(time.Now()) != "done" || th.CloseReason != "answered" || th.Ask.Options[0].ID != "yes" || th.ProposalRevision != 1 || len(th.Entries) != 2 || len(th.Answers) != 1 || th.Answers[0].ProposalRevision != 1 {
			t.Fatal(th, err)
		}
		zero := int64(0)
		page, err := a.Events(ctx, "a", &zero, 0, 10, nil)
		if err != nil || len(page.Events) != 1 || page.Events[0].Seq != 2 || page.Events[0].Version != 2 || page.Events[0].Answer.Text != "yes" || page.Events[0].ProposalRevision != 1 {
			t.Fatal(page, err)
		}
		var secret []byte
		if err := s.db.QueryRowContext(ctx, "SELECT webhook_secret FROM desk_agents WHERE workspace_id='w' AND agent_id='a'").Scan(&secret); err != nil || len(secret) != 0 {
			t.Fatalf("expected empty webhook_secret after upgrade, got %x err=%v", secret, err)
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRegisterResetsWebhookSecretOnRotation(t *testing.T) {
	ctx := context.Background()
	s := setup(t)
	a := Agent{Workspace: "w", ID: "rot"}
	if err := s.Register(ctx, a, "tok-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE desk_agents SET webhook_secret=? WHERE workspace_id=? AND agent_id=?", []byte("sealed"), a.Workspace, a.ID); err != nil {
		t.Fatal(err)
	}
	// Same token preserves the sealed secret; a new token clears it.
	if err := s.Register(ctx, a, "tok-1"); err != nil {
		t.Fatal(err)
	}
	var got []byte
	if err := s.db.QueryRowContext(ctx, "SELECT webhook_secret FROM desk_agents WHERE workspace_id=? AND agent_id=?", a.Workspace, a.ID).Scan(&got); err != nil || string(got) != "sealed" {
		t.Fatalf("same-token Register clobbered webhook_secret: %q err=%v", got, err)
	}
	if err := s.Register(ctx, a, "tok-2"); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT webhook_secret FROM desk_agents WHERE workspace_id=? AND agent_id=?", a.Workspace, a.ID).Scan(&got); err != nil || len(got) != 0 {
		t.Fatalf("rotated Register did not clear webhook_secret: %x err=%v", got, err)
	}
}
