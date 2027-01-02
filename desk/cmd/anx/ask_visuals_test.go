package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAskAttachments(t *testing.T) {
	dir := t.TempDir()
	panels, object := filepath.Join(dir, "panels.json"), filepath.Join(dir, "object.json")
	if os.WriteFile(panels, []byte(`[{"type":"metric","data":{"value":12345678901234567}}]`), 0o600) != nil || os.WriteFile(object, []byte(`{}`), 0o600) != nil {
		t.Fatal("write")
	}
	const visual = `"visuals":[{"type":"metric","data":{"value":12345678901234567}}]`
	for _, tc := range []struct {
		args  []string
		stdin string
		want  []string
		err   string
	}{
		{args: []string{"ask", "Ship?", "- body", "--dashboard", "ops", "--dashboard=company:Q1: plan", "--visuals", panels},
			want: []string{`"body":"- body"`, `"dashboard_links":[{"slug":"ops"},{"label":"Q1: plan","slug":"company"}]`, visual}},
		{args: []string{"ask", "--dashboard", "ops", "Ship?"}, want: []string{`"title":"Ship?"`, `"slug":"ops"`}},
		{args: []string{"ask", "-", "--dashboard", "b"}, stdin: `{"title":"T","dashboard_links":[{"slug":"a"}]}`, want: []string{`[{"slug":"a"},{"slug":"b"}]`}},
		{args: []string{"ask", "--", "--dashboard"}, want: []string{`"title":"--dashboard"`}},
		{args: []string{"tell", "T", "--dashboard"}, want: []string{`"body":"--dashboard"`}},
		{args: []string{"ask", "T", "--dashboard"}, err: "needs a value"},
		{args: []string{"ask", "T", "--dashboard", ":x"}, err: "SLUG"},
		{args: []string{"ask", "T", "--visuals", object}, err: "JSON array"},
		{args: []string{"ask", "T", "--visuals", filepath.Join(dir, "missing")}, err: "missing"},
		{args: []string{"ask", "-", "--dashboard", "b"}, stdin: `{"title":"T","dashboard_links":"a"}`, err: "must be an array"},
	} {
		t.Run(strings.Join(tc.args[:2], " "), func(t *testing.T) {
			sent := ""
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				sent = string(body)
				fmt.Fprint(w, `{}`)
			}))
			defer srv.Close()
			err := run(append([]string{"--url", srv.URL, "--token", "local-test"}, tc.args...), func(string) string { return "" }, strings.NewReader(tc.stdin), &bytes.Buffer{}, io.Discard)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) || sent != "" {
					t.Fatal(err, sent)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(sent, want) {
					t.Errorf("%s does not contain %s", sent, want)
				}
			}
		})
	}
}

func TestMCPAskSchemaIncludesVisuals(t *testing.T) {
	for _, tool := range toolList() {
		if name := tool["name"]; name != "desk_ask" && name != "desk_revise" {
			continue
		}
		raw, _ := json.Marshal(tool["inputSchema"])
		for _, want := range []string{`"dashboard_links"`, `"panel_id"`, `"visuals"`} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s is missing %s", tool["name"], want)
			}
		}
	}
}
