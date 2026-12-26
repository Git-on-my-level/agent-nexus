package desk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTP(t *testing.T) {
	s := setup(t)
	for _, id := range []AgentID{"a", "b"} {
		if err := s.Register(context.Background(), Agent{id, "w"}, string(id)); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(Handler(s, Bearer{s, Human{"h", []WorkspaceID{"w", "other"}}, "h"}))
	defer server.Close()
	call := func(token, method, path, data string, status int) string {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(data))
		if err != nil {
			t.Error(err)
			return ""
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Error(err)
			return ""
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Errorf("%s got %d %s %v", path, resp.StatusCode, b, err)
		}
		return string(b)
	}
	const asks = "/v2/w/asks"
	const data = `{"title":"Release","idempotency_key":"k"}`
	original := call("a", "POST", asks, data, 200)
	if call("a", "POST", asks, data, 200) != original {
		t.Fatal("receipt")
	}
	call("a", "POST", asks, strings.Replace(data, "Release", "Hold", 1), 409)
	var r Receipt
	if err := json.Unmarshal([]byte(original), &r); err != nil {
		t.Fatal(err)
	}
	path := asks + "/" + string(r.AskID)
	thread := "/v2/w/inbox/threads/" + string(r.ID)
	call("a", "POST", "/account/inbox", "{}", 403)
	call("a", "GET", "/v2/other/asks/open-count", "", 403)
	for _, action := range []string{"decide", "reply", "snooze", "resolve", "reopen"} {
		call("a", "POST", thread+"/"+action, `{"response_text":"yes"}`, 403)
	}
	call("a", "POST", path+"/decide", "{}", 404)
	for _, action := range []string{"relay", "withdraw", "witness"} {
		call("a", "POST", path+"/"+action, `{"assurance":3}`, 400)
	}
	call("a", "POST", path+"/relay", `{"answer":"yes"}`, 400)
	call("a", "POST", path+"/relay", `{"answer":"yes","evidence":"ref"}`, 200)
	call("a", "POST", path+"/witness", "{}", 403)
	call("b", "POST", path+"/witness", "{}", 200)
	call("h", "POST", thread+"/decide", `{"response_text":"no"}`, 200)
	call("a", "POST", "/v2/w/tells", `{"title":"FYI","idempotency_key":"f"}`, 200)
	if !strings.Contains(call("h", "POST", "/account/inbox", "{}", 200), `"threads":[]`) {
		t.Fatal("unexpected inbox")
	}
	if err := json.Unmarshal([]byte(call("a", "POST", asks, strings.Replace(data, `"k"`, `"z"`, 1), 200)), &r); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { done <- call("a", "GET", asks+"?ids="+string(r.ID)+"&wait=5s", "", 200) }()
	select {
	case <-done:
		t.Fatal("poll returned early")
	case <-time.After(50 * time.Millisecond):
	}
	start := time.Now()
	call("h", "POST", "/v2/w/inbox/threads/"+string(r.ID)+"/decide", `{"response_text":"yes"}`, 200)
	if body := <-done; time.Since(start) >= 200*time.Millisecond || !strings.Contains(body, `"assurance":3`) {
		t.Fatal(time.Since(start), body)
	}
	const dash = "/v2/w/dashboards/main"
	for i := 1; i <= 100; i++ {
		call("a", "PUT", dash, fmt.Sprintf(`{"generation":%d,"report":%s}`, i, report), 200)
	}
	call("a", "PUT", dash, `{"generation":99,"report":`+report+"}", 409)
	call("a", "PUT", dash, `{"generation":101,"report":`+strings.Replace(report, "Watch", strings.Repeat("a", 128<<10), 1)+"}", 400)
	var n, g int
	if err := s.db.QueryRow("SELECT count(*),max(generation) FROM desk_dashboards WHERE workspace_id='w'").Scan(&n, &g); err != nil || n != 1 || g != 100 {
		t.Fatal(n, g, err)
	}
}
