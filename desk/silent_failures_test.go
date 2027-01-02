package desk

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestAwaitReportsAsksItCannotWaitFor(t *testing.T) {
	call := httpClient(t, setup(t))
	create := func(agent, kind, key string) string {
		var r Receipt
		if err := json.Unmarshal([]byte(call(agent, "POST", "/v2/w/"+kind, `{"title":"Release","idempotency_key":"`+key+`"}`, 200)), &r); err != nil {
			t.Fatal(err)
		}
		return string(r.ID)
	}
	mine, theirs, tell := create("a", "asks", "k"), create("b", "asks", "k"), create("a", "tells", "f")
	const await = "/v2/w/asks?ids="
	start := time.Now()
	call("a", "GET", await+"nope&wait=30s", "", 404)
	call("a", "GET", await+tell+"&wait=30s", "", 404)
	call("a", "GET", await+theirs+"&wait=30s", "", 403)
	if time.Since(start) > 10*time.Second {
		t.Fatal("waited for an ask that can never answer")
	}

	if got := call("a", "GET", await+mine+","+mine, "", 200); !strings.Contains(got, mine) || strings.Contains(got, "missing_ids") {
		t.Fatal(got)
	}
	// One bad ID must not hide the caller's other asks.
	var mixed struct {
		Asks []struct {
			AskID string `json:"ask_id"`
		} `json:"asks"`
		Missing []string `json:"missing_ids"`
	}
	if err := json.Unmarshal([]byte(call("a", "GET", await+"nope,"+mine+","+theirs, "", 200)), &mixed); err != nil {
		t.Fatal(err)
	}
	if len(mixed.Asks) != 1 || mixed.Asks[0].AskID != mine || strings.Join(mixed.Missing, ",") != "nope,"+theirs {
		t.Fatalf("%+v", mixed)
	}
}

func TestExhaustedDeliveryIsLoggedAndCounted(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s := setup(t)
	call := httpClient(t, s)
	ctx := context.Background()
	a := s.In("w")
	if _, err := a.Create(ctx, "a", Ask{Key: "k", Title: "Release"}, false); err != nil {
		t.Fatal(err)
	}
	// Attempts in the past, so the HTTP calls below see the last lease lapsed.
	now := time.Now().Add(-time.Hour)
	if _, err := s.db.Exec("UPDATE desk_deliveries SET next_attempt_at=?", now.UnixNano()); err != nil {
		t.Fatal(err)
	}
	var delivery string
	for i := range MaxAttempts {
		o, err := a.Claim(ctx, "a", now.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		delivery = o.DeliveryID
	}
	failed := func(agent AgentID, at time.Time, want int) {
		t.Helper()
		if n, err := a.FailedDeliveries(ctx, agent, at); err != nil || n != want {
			t.Fatalf("failed deliveries = %d (%v), want %d", n, err, want)
		}
	}
	last := now.Add((MaxAttempts - 1) * time.Minute)
	failed("a", last, 0) // the last attempt can still be acknowledged
	failed("a", last.Add(time.Minute), 1)
	failed("b", last.Add(time.Minute), 0)
	if logs.Len() != 0 {
		t.Fatalf("logged before giving up: %s", logs.String())
	}

	for range 2 {
		if got := call("a", "POST", "/v2/w/deliveries/claim", "", 200); !strings.Contains(got, `"delivery":null`) || !strings.Contains(got, `"failed_deliveries":1`) {
			t.Fatal(got)
		}
	}
	if got := call("a", "GET", "/v2/w/asks/open-count", "", 200); !strings.Contains(got, `"failed_deliveries":1`) {
		t.Fatal(got)
	}
	if got := logs.String(); strings.Count(got, delivery) != 1 || !strings.Contains(got, `"level":"ERROR"`) || !strings.Contains(got, `"agent_id":"a"`) {
		t.Fatalf("want one error naming the delivery, got %s", got)
	}
	if _, err := s.ForHuman("h", []WorkspaceID{"w"}).FailedDeliveries(ctx, "a", now); err != Forbidden {
		t.Fatal(err)
	}
	if _, err := a.Claim(ctx, "a", time.Now()); err != sql.ErrNoRows {
		t.Fatal(err)
	}
}
