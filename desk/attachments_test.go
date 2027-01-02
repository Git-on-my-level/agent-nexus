package desk

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func testPNG(t *testing.T, width int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, 1))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func attachmentServer(t *testing.T, s *SQLiteStore) func(token, method, path, contentType string, data []byte, status int) (http.Header, string) {
	t.Helper()
	for _, a := range []Agent{{"a", "w"}, {"b", "w"}, {"x", "other"}} {
		if err := s.Register(context.Background(), a, string(a.ID)); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(Handler(s, Bearer{s, Human{"h", []WorkspaceID{"w"}}, "h"}))
	t.Cleanup(server.Close)
	return func(token, method, path, contentType string, data []byte, status int) (http.Header, string) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Fatalf("%s %s got %d, want %d: %.200s %v", method, path, resp.StatusCode, status, body, err)
		}
		return resp.Header, string(body)
	}
}

func TestAttachmentUploadAndRead(t *testing.T) {
	s := setup(t)
	call := attachmentServer(t, s)
	const path = "/v2/w/attachments"
	img := testPNG(t, 3)
	_, body := call("a", "POST", path, "image/png", img, 201)
	got := parseJSON[Attachment](t, body)
	if got.ID != "att_"+got.SHA256 || got.ContentType != "image/png" || got.Size != int64(len(img)) || len(got.SHA256) != 64 {
		t.Fatal(body)
	}
	// A retry, even through a different encoding, keeps the same id.
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	if err := w.WriteField("note", "ignored"); err != nil {
		t.Fatal(err)
	}
	part, err := w.CreateFormFile("file", "shot.png")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(img)
	w.Close()
	if _, again := call("b", "POST", path, w.FormDataContentType(), form.Bytes(), 201); again != body {
		t.Fatal(again)
	}
	for _, token := range []string{"a", "b", "h"} {
		header, data := call(token, "GET", path+"/"+got.ID, "", nil, 200)
		if data != string(img) {
			t.Fatal("bytes differ")
		}
		for k, v := range map[string]string{
			"Content-Type": "image/png", "X-Content-Type-Options": "nosniff",
			"Content-Security-Policy": "default-src 'none'; sandbox",
			"Cache-Control":           "private, max-age=86400, immutable",
			"Vary":                    "Authorization, Cookie",
		} {
			if header.Get(k) != v {
				t.Errorf("%s = %q", k, header.Get(k))
			}
		}
	}
	// Another workspace neither reads the route nor finds the id in its own.
	call("x", "GET", path+"/"+got.ID, "", nil, 403)
	call("x", "GET", "/v2/other/attachments/"+got.ID, "", nil, 404)
	call("h", "GET", "/v2/other/attachments/"+got.ID, "", nil, 403)
	call("", "GET", path+"/"+got.ID, "", nil, 401)
	call("a", "GET", path+"/att_missing", "", nil, 404)
	call("x", "POST", path, "image/png", img, 403)
	call("h", "POST", path, "image/png", img, 403)
	call("", "POST", path, "image/png", img, 401)
}

func TestAttachmentValidation(t *testing.T) {
	call := attachmentServer(t, setup(t))
	const path = "/v2/w/attachments"
	img := testPNG(t, 1)
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	call("a", "POST", path, "image/jpeg", jpg.Bytes(), 201)
	call("a", "POST", path, "image/webp", []byte("RIFF\x10\x00\x00\x00WEBPVP8 \x00\x00\x00\x00"), 201)
	for name, tc := range map[string]struct{ kind, data string }{
		"svg":            {"image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg"/>`},
		"svg as png":     {"image/png", `<svg xmlns="http://www.w3.org/2000/svg"/>`},
		"html as png":    {"image/png", "<!DOCTYPE html><script>alert(1)</script>"},
		"gif":            {"image/gif", "GIF89a\x01\x00\x01\x00"},
		"gif as png":     {"image/png", "GIF89a\x01\x00\x01\x00"},
		"signature only": {"image/png", "\x89PNG\r\n\x1a\n<script>alert(1)</script>"},
		"wrong type":     {"image/jpeg", string(img)},
		"no type":        {"", string(img)},
		"empty":          {"image/png", ""},
	} {
		t.Run(name, func(t *testing.T) { call("a", "POST", path, tc.kind, []byte(tc.data), 415) })
	}
	full := append(bytes.Clone(img), make([]byte, MaxAttachmentBytes-len(img))...)
	call("a", "POST", path, "image/png", full, 201)
	call("a", "POST", path, "image/png", append(full, 0), 413)
	call("a", "POST", path, "multipart/form-data; boundary=x", []byte("--x--\r\n"), 400)
}

func TestAskAttachments(t *testing.T) {
	s := setup(t)
	call := attachmentServer(t, s)
	upload := func(token, w string, width int) string {
		_, body := call(token, "POST", "/v2/"+w+"/attachments", "image/png", testPNG(t, width), 201)
		return parseJSON[Attachment](t, body).ID
	}
	before, after, foreign := upload("a", "w", 1), upload("a", "w", 2), upload("x", "other", 3)
	send := func(path, data string, status int) string {
		t.Helper()
		_, body := call("a", "POST", "/v2/w/"+path, "", []byte(data), status)
		return body
	}
	refs := fmt.Sprintf(`[{"id":%q,"caption":"Old","role":"before"},{"id":%q,"role":"after"}]`, before, after)
	ask := `{"idempotency_key":"k","title":"Ship?","attachments":` + refs + `}`
	r := parseJSON[Receipt](t, send("asks", ask, 200))
	if again := parseJSON[Receipt](t, send("asks", ask, 200)); again != r {
		t.Fatal(again)
	}
	_, detail := call("h", "GET", "/v2/w/inbox/threads/"+string(r.ID), "", nil, 200)
	contains(t, detail, `"caption":"Old"`, `"role":"before"`, `"url":"/v2/w/attachments/`+before+`"`)

	one := func(ref string) string {
		return `{"idempotency_key":"bad","title":"Ship?","attachments":[` + ref + `]}`
	}
	for ref, want := range map[string]string{
		`{"id":"` + foreign + `"}`:              "not found",
		`{"id":"att_nope"}`:                     "not found",
		`{"id":""}`:                             "required",
		`{"id":"` + before + `","role":"left"}`: "role",
		`{"id":"` + before + `","caption":"` + strings.Repeat("é", 161) + `"}`: "caption",
		strings.TrimSuffix(strings.Repeat(`{"id":"`+before+`"},`, 7), ","):     "at most 6",
	} {
		contains(t, send("asks", one(ref), 400), want)
	}
	send("asks", one(`{"id":"`+before+`","caption":"`+strings.Repeat("é", 160)+`"}`), 200)
	send("tells", strings.Replace(one(`{"id":"`+before+`"}`), `"bad"`, `"tell"`, 1), 400)

	revise := "asks/" + string(r.ID) + "/revise"
	send(revise, `{"attachments":[{"id":"`+foreign+`"}]}`, 400)
	contains(t, send(revise, `{"title":"Ship it?"}`, 200), `"proposal_revision":2`, before)
	if body := send(revise, `{"attachments":[]}`, 200); strings.Contains(body, before) {
		t.Fatal(body)
	}
}

// A database created before this table existed gains it on open.
func TestAttachmentTableUpgrade(t *testing.T) {
	file := filepath.Join(t.TempDir(), "desk.db")
	for range 2 {
		s, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.In("w").PutAttachment(context.Background(), Agent{"a", "w"}, testPNG(t, 1)); err != nil {
			t.Fatal(err)
		}
		if _, err = s.db.Exec("DROP TABLE attachments"); err != nil {
			t.Fatal(err)
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
