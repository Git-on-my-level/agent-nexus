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

const pngBytes = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"

// attachDesk records uploads and the last JSON payload.
func attachDesk(t *testing.T) (exec func(stdin string, args ...string) error, uploads *int, payload *map[string]any) {
	t.Helper()
	uploads, payload = new(int), new(map[string]any)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/local/attachments" {
			data, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || r.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(string(data), pngBytes) || r.Header.Get("Authorization") != "Bearer local-test" {
				t.Errorf("%s %q", r.Method, r.Header)
			}
			*uploads++
			w.WriteHeader(201)
			fmt.Fprintf(w, `{"id":"att_%d"}`, *uploads)
			return
		}
		*payload = nil
		if err := json.NewDecoder(r.Body).Decode(payload); err != nil {
			t.Error(err)
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	t.Cleanup(srv.Close)
	return func(stdin string, args ...string) error {
		*uploads = 0
		return run(append([]string{"--url", srv.URL, "--token", "local-test"}, args...), func(string) string { return "" }, strings.NewReader(stdin), io.Discard, io.Discard)
	}, uploads, payload
}

func imageFile(t *testing.T, name, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAskImages(t *testing.T) {
	exec, uploads, payload := attachDesk(t)
	plain, colon := imageFile(t, "a.png", pngBytes), imageFile(t, "b:1.png", pngBytes)
	check := func(want string) {
		t.Helper()
		got, _ := json.Marshal((*payload)["attachments"])
		if string(got) != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
	if err := exec("", "ask", "Ship?", "--image", plain+":Old: v1", "--image-role", "before", "- a body", "--image="+colon, "--image-role=after"); err != nil {
		t.Fatal(err)
	}
	check(`[{"caption":"Old: v1","id":"att_1","role":"before"},{"id":"att_2","role":"after"}]`)
	if (*payload)["title"] != "Ship?" || (*payload)["body"] != "- a body" {
		t.Fatal(*payload)
	}
	if err := exec(`{"title":"T","attachments":[{"id":"kept"}],"items":[{"id":"a","label":"A"}]}`, "--image", plain, "ask", "-"); err != nil {
		t.Fatal(err)
	}
	check(`[{"id":"kept"},{"id":"att_1"}]`)
	if (*payload)["items"] == nil {
		t.Fatal(*payload)
	}
	if err := exec("", "ask", "Ship?"); err != nil || (*payload)["attachments"] != nil {
		t.Fatal(err, *payload)
	}
	text := imageFile(t, "x.png", "<svg/>")
	seven := []string{"ask", "T"}
	for range 7 {
		seven = append(seven, "--image", plain)
	}
	for _, args := range [][]string{
		{"ask", "T", "--image", plain, "--image", text}, {"ask", "T", "--image", plain + "x"}, {"ask", "T", "--image"},
		{"ask", "T", "--image-role", "before"}, {"ask", "T", "--image", plain, "--image-role", "left"},
		{"--image", plain, "tell", "T"}, seven,
	} {
		if err := exec("", args...); err == nil || *uploads != 0 {
			t.Errorf("%v: %v, %d uploads", args, err, *uploads)
		}
	}
}

func TestMCPAttachments(t *testing.T) {
	exec, uploads, payload := attachDesk(t)
	path := imageFile(t, "a.png", pngBytes)
	call := func(refs string) {
		t.Helper()
		if err := exec(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"desk_ask","arguments":{"title":"T","items":[{"id":"a","label":"A"}],"attachments":`+refs+`}}}`, "mcp"); err != nil {
			t.Fatal(err)
		}
	}
	quoted, _ := json.Marshal(path)
	call(`[{"id":"kept"},{"path":` + string(quoted) + `,"caption":"New","role":"after"}]`)
	got, _ := json.Marshal((*payload)["attachments"])
	if string(got) != `[{"id":"kept"},{"caption":"New","id":"att_1","role":"after"}]` || (*payload)["items"] == nil {
		t.Fatal(string(got))
	}
	*payload = nil
	call(`[{"id":"x","path":` + string(quoted) + `}]`)
	if *uploads != 0 || *payload != nil {
		t.Fatal("ambiguous reference was sent")
	}
	tools, _ := json.Marshal(toolList())
	for _, name := range []string{"attachments", "items"} {
		if bytes.Count(tools, []byte(`"`+name+`":{"items"`)) != 2 {
			t.Error(name)
		}
	}
}
