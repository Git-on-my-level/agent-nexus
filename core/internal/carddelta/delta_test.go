package carddelta

import (
	"encoding/json"
	"testing"
)

func TestListReplay(t *testing.T) {
	for _, fixture := range []struct{ before, after string }{
		{`["a","b","a","c"]`, `["c","new","a","a"]`},
		{`["a"]`, `[]`},
		{`[]`, `null`},
		{`null`, `[]`},
		{`[{"ref":"event:old","other":true}]`, `[{"other":false,"ref":"event:old"}]`},
	} {
		before, after := json.RawMessage(fixture.before), json.RawMessage(fixture.after)
		delta, err := Between(before, after)
		if err != nil {
			t.Fatal(err)
		}
		replayed, err := delta.Apply(before)
		result, _ := json.Marshal(replayed)
		if err != nil || string(result) != fixture.after {
			t.Fatalf("replayed %s, want %s (%v)", result, after, err)
		}
		delta.SHA256 = "invalid"
		if _, err := delta.Apply(before); err == nil {
			t.Fatal("replay accepted an invalid checksum")
		}
	}
}

func TestPatchReplayLegacyAndDelta(t *testing.T) {
	base := map[string]any{"source_refs": []string{"initial"}, "untouched": true}
	legacy, err := ApplyPatch(base, map[string]any{"source_refs": []string{"a"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	delta, err := Between([]string{"a"}, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := ApplyPatch(legacy, map[string]any{"priority": "p1"}, map[string]List{"source_refs": delta})
	raw, _ := json.Marshal(replayed)
	if err != nil || string(raw) != `{"priority":"p1","source_refs":["a","b"],"untouched":true}` {
		t.Fatalf("patch replay: %s (%v)", raw, err)
	}
}
