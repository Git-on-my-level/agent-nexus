package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRulingsCheckSurfacePaths(t *testing.T) {
	root := t.TempDir()
	fixtureGit(t, root, "init", "-q")
	for _, dir := range []string{"rulings", "docs"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	const surfaces = "rulings/surfaces.json"
	writeRulingReviewFile(t, root, surfaces, `{"include":["*.md"],"exclude":["docs/*"],"live_include":["docs/live.txt"]}`)
	for _, name := range []string{"guide.md", "other.txt", "docs/old.md", "docs/live.txt"} {
		writeRulingReviewFile(t, root, name, "R1")
	}
	fixtureGit(t, root, "add", ".")
	writeRulingReviewFile(t, root, "untracked.md", "R1")
	for _, tc := range []struct {
		args rulingsArgs
		want []string
	}{
		{rulingsArgs{}, []string{"docs/live.txt", "guide.md"}},
		{rulingsArgs{paths: []string{"."}, surfaces: surfaces}, []string{"docs/live.txt", "guide.md"}},
		{rulingsArgs{paths: []string{root}, surfaces: surfaces}, []string{"docs/live.txt", "guide.md"}},
		{rulingsArgs{paths: []string{"docs"}, surfaces: surfaces}, []string{"docs/live.txt"}},
		{rulingsArgs{paths: []string{"guide.md"}, surfaces: surfaces}, []string{"guide.md"}},
		{rulingsArgs{paths: []string{"untracked.md"}}, []string{"untracked.md"}},
	} {
		files, _, err := rulingCheckFiles(context.Background(), root, root, tc.args)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range files {
			got = append(got, f.name)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("paths %v got %v want %v", tc.args.paths, got, tc.want)
		}
	}
}

func TestRulingsCheckCitationCorpus(t *testing.T) {
	const dir = "citations/"
	var index struct {
		Rulings []map[string]any `json:"rulings"`
	}
	if err := json.Unmarshal(rulingFixture(t, dir+"index.json"), &index); err != nil {
		t.Fatal(err)
	}
	for _, row := range index.Rulings {
		row["ruling_id"], row["kind"], row["scope"] = row["id"], "operating", "account"
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"rulings": index.Rulings, "source_revision": "fixture"})
	}))
	defer server.Close()
	cwd, err := filepath.Abs("testdata/rulings/citations")
	if err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runRulingCLI(t, t.TempDir(), cwd, server.URL, nil, "--text", "rulings", "check", "boundaries.txt", "guide.md")
	t.Logf("exit %d\n%s", code, out)
	if code != 1 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var got strings.Builder
	for _, line := range strings.Split(out, "\n") {
		if location, _, ok := strings.Cut(line, ": "); ok && !strings.HasPrefix(line, "anx rulings check:") {
			got.WriteString(location + "\n")
		}
	}
	if want := string(rulingFixture(t, dir+"expected.txt")); got.String() != want {
		t.Errorf("locations:\n%swant:\n%s", got.String(), want)
	}
	for _, line := range []string{
		"guide.md:1: R1 -> R-20250101-01 (superseded) superseded_by R-20250103-01",
		"guide.md:6: R5 -> R-20250105-01 (superseded) superseded_by R-20250104-01 (revoked)",
		"guide.md:7: R6 -> R-20250106-01 (superseded) superseded_by none",
	} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("missing %q", line)
		}
	}
}

func TestRulingsCheckFindingJSONKeepsDirectSuperseder(t *testing.T) {
	first := map[string]any{"kind": "operating", "ruling_id": "R-20250101-01", "status": "superseded", "superseded_by": "R-20250102-01"}
	second := map[string]any{"kind": "operating", "ruling_id": "R-20250102-01", "status": "superseded", "superseded_by": "R-20250103-01"}
	third := map[string]any{"kind": "operating", "ruling_id": "R-20250103-01", "status": "active"}
	names := map[string]map[string]any{
		"R1": first, "R-20250101-01": first,
		"R-20250102-01": second,
		"R-20250103-01": third,
	}
	findings := newRulingReferenceScanner(names).scan("fixture", "R1", names, false)
	if len(findings) != 1 {
		t.Fatalf("findings = %+v", findings)
	}
	if got := findings[0].String(); got != "fixture:1: R1 -> R-20250101-01 (superseded) superseded_by R-20250103-01" {
		t.Fatalf("finding = %q", got)
	}
	raw, err := json.Marshal(findings[0])
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["superseded_by"] != "R-20250102-01" || got["terminal_superseder"] != "R-20250103-01" {
		t.Fatalf("JSON = %s", raw)
	}
}

func TestRulingsCheckBrokenChains(t *testing.T) {
	names := map[string]map[string]any{
		"a": {"status": "superseded", "superseded_by": "b"},
		"b": {"status": "superseded", "superseded_by": "a"},
	}
	if id, status := rulingDestination("a", names); id != "" || status != "cycle" {
		t.Fatalf("cycle: %q %q", id, status)
	}
	delete(names, "b")
	if id, status := rulingDestination("a", names); id != "b" || status != "missing" {
		t.Fatalf("missing: %q %q", id, status)
	}
}
