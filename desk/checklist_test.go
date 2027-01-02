package desk

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

const fourItems = `[{"id":"item-a","label":"Rotate logs","detail":"Weekly","consequence":"Less disk","recommended":"approve"},{"id":"item-b","label":"Bump cache"},{"id":"item-c","label":"Drop index","recommended":"defer"},{"id":"item-d","label":"Add alert"}]`

func TestChecklistDecision(t *testing.T) {
	s := setup(t)
	call := httpClient(t, s)
	r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"k","title":"Which changes?","items":`+fourItems+`}`, 200))
	human := "/v2/w/inbox/threads/" + string(r.ID)
	contains(t, call("h", "GET", human, "", 200), `"items":[{"id":"item-a"`, `"recommended":"defer"`)

	// The composer asks for clarification. It must not answer a checklist.
	contains(t, call("h", "POST", human+"/reply", `{"body":"Why drop the index?"}`, 200), `"mailbox":"inbox"`, `"closed_at":null`)

	for verdicts, want := range map[string]string{
		`{}`: "no verdict",
		`{"item-a":"approve","item-b":"approve","item-c":"defer"}`:                                      `item-d`,
		`{"item-a":"approve","item-b":"approve","item-c":"defer","item-d":"maybe"}`:                     "must be one of",
		`{"item-a":"approve","item-b":"approve","item-c":"defer","item-d":"approve","ghost":"approve"}`: "not an item",
	} {
		contains(t, call("h", "POST", human+"/decide", `{"item_verdicts":`+verdicts+`}`, 400), want)
	}
	const data = `{"request_key":"r","comment":"Nice","item_verdicts":{"item-a":"approve","item-b":"approve","item-c":"defer","item-d":"approve"}}`
	const text = "Approved 3/4: item-a, item-b, item-d; Deferred: item-c"
	const verdicts = `"item_verdicts":{"item-a":"approve","item-b":"approve","item-c":"defer","item-d":"approve"}`
	for range 2 {
		contains(t, call("h", "POST", human+"/decide", data, 200), `"response_text":"`+text+`"`, verdicts, `"mailbox":"done"`, `"comment":"Nice"`)
	}
	call("h", "POST", human+"/decide", strings.Replace(data, `"item-b":"approve"`, `"item-b":"reject"`, 1), 409)
	contains(t, call("a", "GET", "/v2/w/asks?ids="+string(r.ID), "", 200), verdicts, text)
	contains(t, call("a", "GET", "/v2/w/asks/"+string(r.ID), "", 200), verdicts, `"items":[`)
	contains(t, call("a", "GET", "/v2/w/events?after=0&kinds=decide", "", 200), verdicts)
}

func TestChecklistTextAndBody(t *testing.T) {
	items := []ChecklistItem{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}, {ID: "c", Label: "C"}}
	for want, verdicts := range map[string]map[string]string{
		"Approved 3/3: a, b, c":                     {"a": "approve", "b": "approve", "c": "approve"},
		"Approved 0/3; Rejected: a, c; Deferred: b": {"a": "reject", "b": "defer", "c": "reject"},
	} {
		if got, err := checkVerdicts(items, verdicts); err != nil || got != want {
			t.Errorf("%q %v", got, err)
		}
	}
	s := setup(t)
	call := httpClient(t, s)
	ask := func(key, extra string) string {
		r := parseJSON[Receipt](t, call("a", "POST", "/v2/w/asks", `{"idempotency_key":"`+key+`","title":"Pick"`+extra+`}`, 200))
		return "/v2/w/inbox/threads/" + string(r.ID) + "/decide"
	}
	const one = `,"items":[{"id":"a","label":"A"}]`
	contains(t, call("h", "POST", ask("1", one), `{"response_text":"Fine","item_verdicts":{"a":"reject"}}`, 200), `"response_text":"Fine"`, `"item_verdicts":{"a":"reject"}`)
	// Verdicts stay optional, and mean nothing without a checklist.
	contains(t, call("h", "POST", ask("2", one), `{"response_text":"Later"}`, 200), `"response_text":"Later"`)
	contains(t, call("h", "POST", ask("3", ""), `{"response_text":"x","item_verdicts":{"a":"approve"}}`, 400), "no checklist")
}

func TestChecklistValidation(t *testing.T) {
	call := httpClient(t, setup(t))
	item := func(id, extra string) string { return `{"id":"` + id + `","label":"L"` + extra + `}` }
	many := func(n int) string {
		var all []string
		for i := range n {
			all = append(all, item(fmt.Sprint(i), ""))
		}
		return strings.Join(all, ",")
	}
	text := func(field string, n int) string {
		return item("a", `,"`+field+`":"`+strings.Repeat("é", n)+`"`)
	}
	post := func(route, items string, status int) string {
		t.Helper()
		sum := sha256.Sum256([]byte(route + items))
		return call("a", "POST", "/v2/w/"+route, fmt.Sprintf(`{"idempotency_key":"%x","title":"T","items":[%s]}`, sum[:4], items), status)
	}
	for _, good := range []string{many(20), text("label", 140), text("detail", 400), text("consequence", 200), item("a", `,"recommended":"reject"`)} {
		post("asks", good, 200)
	}
	for _, bad := range []string{many(21), item("a", "") + "," + item("a", ""), item(" ", ""), `{"id":"a","label":""}`,
		text("label", 141), text("detail", 401), text("consequence", 201), item("a", `,"recommended":"yes"`)} {
		contains(t, post("asks", bad, 400), `"details":["items`)
	}
	post("tells", item("a", ""), 400)
}

func TestChecklistReviseAndDirectApply(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	a, h := s.In("w"), s.ForHuman("h", []WorkspaceID{"w"})
	r, err := a.Create(ctx, "a", Ask{Title: "Pick", Key: "k", Items: []ChecklistItem{{ID: "a", Label: "A"}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	items := []ChecklistItem{{ID: "b", Label: "B"}}
	title := "Pick again"
	for _, rev := range []revision{{Items: &items}, {Title: &title}} {
		th, err := a.Apply(ctx, r.ID, Event{Kind: "revise", Actor: Agent{"a", "w"}, revision: &rev})
		if err != nil || len(th.Ask.Items) != 1 || th.Ask.Items[0].ID != "b" {
			t.Fatal(th.Ask.Items, err)
		}
	}
	e := Event{Kind: "decide", RequestKey: "r", ItemVerdicts: map[string]string{"b": "approve"}}
	for range 2 {
		if _, err = h.Apply(ctx, r.ID, e); err != nil {
			t.Fatal(err)
		}
	}
	e.ItemVerdicts = map[string]string{"b": "reject"}
	if _, err = h.Apply(ctx, r.ID, e); err != Conflict {
		t.Fatal(err)
	}
}
