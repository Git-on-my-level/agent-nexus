package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Golden values from core's OperatingRuling.ContentDigest for the same
// content. The confirmation ask lists these before any proposal exists, and
// core refuses a confirmation whose ask does not carry the exact digest.
func TestRulingContentDigestMatchesCore(t *testing.T) {
	full := rulingProposal{
		ID: "R-20261102-01", Scope: "workspace", Topic: "merge-policy", Title: "Merge <only> & green",
		Body: "  # Body\n\nline 🧭\n", Quote: "Exact words.", Source: "record.md#a", Aliases: []string{"Legacy 1"},
		Relations: []rulingRelation{{Kind: "supersedes", ID: "R-20261101-01"}}, StatusHint: "active",
	}
	bare := rulingProposal{ID: "R-20261103-01", Scope: "account", Topic: "t", Title: "T", Body: "B", Quote: "Q", Source: "s", StatusHint: "active"}
	for p, want := range map[*rulingProposal]string{&full: "R-20261102-01@794642e47018c32b", &bare: "R-20261103-01@69531e06f5a9cfc6"} {
		if got := rulingContentDigest(*p); got != want {
			t.Errorf("digest(%s) = %s, want %s", p.ID, got, want)
		}
	}
}

func TestRulingsImportDryRunWritesOneConfirmAsk(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	server, writes := rulingImportServer(t, "fixture-bearer")
	entries := reviewImportEntries(3)
	entries[0].Status = "spent"
	file := writeRulingImportIndex(t, root, 1, entries)
	code, stdout, stderr := runRulingCLI(t, home, root, server.URL, nil, "--json", "rulings", "import", "--dry-run", "--file", file)
	if code != 0 || len(writes) != 0 {
		t.Fatalf("exit=%d writes=%d stderr=%s", code, len(writes), stderr)
	}
	var out struct {
		Result struct {
			Skipped []string `json:"skipped"`
			Targets []struct {
				Digests    []string `json:"content_digests"`
				ConfirmAsk string   `json:"confirm_ask"`
			} `json:"targets"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("%v: %s", err, stdout)
	}
	if !slices.Equal(out.Result.Skipped, []string{entries[0].ID}) || len(out.Result.Targets) != 1 {
		t.Fatalf("unexpected preview: %s", stdout)
	}
	target := out.Result.Targets[0]
	if len(target.Digests) != 2 || !strings.HasPrefix(target.ConfirmAsk, "Confirm 2 imported") || strings.Contains(target.ConfirmAsk, entries[0].ID) {
		t.Fatalf("ask must list exactly the active rows: %+v", target)
	}
	for _, digest := range target.Digests {
		if !strings.Contains(target.ConfirmAsk, digest) {
			t.Fatalf("ask is missing %s: %s", digest, target.ConfirmAsk)
		}
	}
}

// A refused confirmation leaves no proposal behind as its own Decide card:
// the rulings confirmed before it stay, the rest of this run is withdrawn
// (together, then one at a time if refused), and one that cannot be withdrawn
// is named in the error.
func TestRulingsImportWithdrawsUnconfirmedProposalsOnRefusal(t *testing.T) {
	entries := reviewImportEntries(3)
	var mu sync.Mutex
	var withdrawn []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case path == "/rulings":
			_, _ = fmt.Fprint(w, `{"rulings":[],"source_revision":"fixture"}`)
		case path == "/rulings/propose":
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprint(w, `{"ruling":{"status":"proposed"}}`)
		case path == "/rulings/withdraw":
			var body struct {
				IDs []string `json:"ruling_ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if slices.Contains(body.IDs, entries[2].ID) {
				w.WriteHeader(http.StatusConflict)
				_, _ = fmt.Fprint(w, `{"error":{"code":"conflict","message":"an active ruling refers to it"}}`)
				return
			}
			mu.Lock()
			withdrawn = append(withdrawn, body.IDs...)
			mu.Unlock()
			_, _ = fmt.Fprint(w, `{"withdrawn":[]}`)
		case path == "/rulings/"+entries[1].ID+"/confirm":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = fmt.Fprint(w, `{"error":{"code":"invalid","message":"the answered ask does not list this digest"}}`)
		default:
			id, _ := strings.CutSuffix(strings.TrimPrefix(path, "/rulings/"), "/confirm")
			_, _ = fmt.Fprintf(w, `{"ruling":{"ruling_id":%q,"status":"active"}}`, id)
		}
	}))
	defer server.Close()
	home, root := t.TempDir(), t.TempDir()
	file := writeRulingImportIndex(t, root, 1, entries)
	code, _, stderr := runRulingCLI(t, home, root, server.URL, nil, "rulings", "import", "--file", file, "--decision", "event:ask-1")
	if code == 0 || !strings.Contains(stderr, "after 1 confirmation") || !strings.Contains(stderr, "could not withdraw "+entries[2].ID) {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if want := []string{entries[1].ID}; !slices.Equal(withdrawn, want) {
		t.Fatalf("withdrawn = %v, want %v", withdrawn, want)
	}
}

// A rerun confirms rows an earlier run already proposed instead of proposing
// them again; proposal keys are scoped to the projection revision, so a row a
// failed run withdrew is proposed anew rather than replaying its old receipt.
func TestRulingsImportRerunConfirmsExistingRows(t *testing.T) {
	entries := reviewImportEntries(2)
	var mu sync.Mutex
	var proposed, confirmed []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch path := r.URL.Path; {
		case path == "/rulings":
			_, _ = fmt.Fprintf(w, `{"rulings":[{"ruling_id":%q,"kind":"operating","status":"proposed","scope":"account"}],"source_revision":"rev-2"}`, entries[0].ID)
		case path == "/rulings/propose":
			var body rulingWrite
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			proposed = append(proposed, body.ID)
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprint(w, `{"ruling":{"status":"proposed"}}`)
		default:
			id, _ := strings.CutSuffix(strings.TrimPrefix(path, "/rulings/"), "/confirm")
			mu.Lock()
			confirmed = append(confirmed, id)
			mu.Unlock()
			_, _ = fmt.Fprintf(w, `{"ruling":{"ruling_id":%q,"status":"active"}}`, id)
		}
	}))
	defer server.Close()
	home, root := t.TempDir(), t.TempDir()
	file := writeRulingImportIndex(t, root, 1, entries)
	if code, _, stderr := runRulingCLI(t, home, root, server.URL, nil, "rulings", "import", "--file", file, "--decision", "event:ask-1"); code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if !slices.Equal(proposed, []string{entries[1].ID}) || !slices.Equal(confirmed, []string{entries[0].ID, entries[1].ID}) {
		t.Fatalf("proposed=%v confirmed=%v", proposed, confirmed)
	}
}

// Related proposals are withdrawn together, as core requires.
func TestRulingsImportWithdrawsRelatedProposalsTogether(t *testing.T) {
	entries := reviewImportEntries(3)
	var calls [][]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch path := r.URL.Path; {
		case path == "/rulings":
			_, _ = fmt.Fprint(w, `{"rulings":[],"source_revision":"fixture"}`)
		case path == "/rulings/propose":
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprint(w, `{"ruling":{"status":"proposed"}}`)
		case path == "/rulings/withdraw":
			var body struct {
				IDs []string `json:"ruling_ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			calls = append(calls, body.IDs)
			_, _ = fmt.Fprint(w, `{"withdrawn":[]}`)
		default:
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = fmt.Fprint(w, `{"error":{"code":"invalid","message":"not answered Confirm all"}}`)
		}
	}))
	defer server.Close()
	home, root := t.TempDir(), t.TempDir()
	file := writeRulingImportIndex(t, root, 1, entries)
	if code, _, stderr := runRulingCLI(t, home, root, server.URL, nil, "rulings", "import", "--file", file, "--decision", "event:ask-1"); code == 0 || !strings.Contains(stderr, "withdrew 3") {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if len(calls) != 1 || len(calls[0]) != 3 {
		t.Fatalf("withdraw calls = %v, want one call with all three", calls)
	}
}

// When the batch is refused, related proposals still go together, so one
// blocked from outside does not strand the others.
func TestRelatedRulingGroups(t *testing.T) {
	rows := []rulingImportRow{
		{proposal: rulingProposal{ID: "R-20260101-01"}},
		{proposal: rulingProposal{ID: "R-20260102-01", Relations: []rulingRelation{{Kind: "amends", ID: "R-20260101-01"}}}},
		{proposal: rulingProposal{ID: "R-20260103-01", Relations: []rulingRelation{{Kind: "amends", ID: "R-20251231-01"}}}},
	}
	got := relatedRulingGroups(rows, []string{"R-20260101-01", "R-20260102-01", "R-20260103-01"})
	want := [][]string{{"R-20260101-01", "R-20260102-01"}, {"R-20260103-01"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
}
