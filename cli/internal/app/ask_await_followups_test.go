package app

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const awaitFollowupReply = `{"event_id":"msg-1","actor_id":"human-1","actor_display":"Dana","text":"Use eu-west instead.","at":"2026-12-09T10:00:00Z"}`

// followupAskServer serves an open ask whose stream carries one human
// followup and then, unless open is set, a terminal outcome.
func followupAskServer(t *testing.T, terminal string, acks *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/asks/ask-1":
			_, _ = w.Write([]byte(`{"ask_id":"event:ask-1","status":"open","response":null}`))
		case r.Method == http.MethodPost && r.URL.Path == "/asks/ask-1/subscriptions":
			_, _ = w.Write([]byte(`{"id":"sub-1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/asks/ask-1/delivery":
			acks.Add(1)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stream/asks/ask-1":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: outcome\ndata: {\"ask_id\":\"event:ask-1\",\"status\":\"open\"}\n\n")
			fmt.Fprintf(w, "event: followup\ndata: %s\n\n", strings.Replace(awaitFollowupReply, `{`, `{"ask_id":"event:ask-1","inbox_thread_ref":"thread:ask-1",`, 1))
			if terminal == "" {
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			fmt.Fprint(w, "event: outcome\ndata: "+terminal+"\n\n")
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
}

func TestAwaitFollowupNoticeKeepsWaitingAndExitCodes(t *testing.T) {
	for _, tc := range []struct {
		name, terminal string
		exit           int
	}{
		{"answered", `{"status":"answered","response":{"response_text":"Go","outcome":"answered","responding_actor_id":"human-1"}}`, 0},
		{"rejected", `{"status":"answered","response":{"response_text":"No","outcome":"rejected","responding_actor_id":"human-1"}}`, 9},
		{"withdrawn", `{"status":"withdrawn","response":{}}`, 11},
		{"expired", `{"status":"expired","response":{}}`, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var acks atomic.Int32
			server := followupAskServer(t, tc.terminal, &acks)
			defer server.Close()
			a, out := dailyTestApp(t, server.URL)
			if exit := a.Run([]string{"--as", "worker", "await", "event:ask-1", "--timeout", "2s"}); exit != tc.exit {
				t.Fatalf("exit=%d want=%d: %s", exit, tc.exit, out.String())
			}
			stderr := a.Stderr.(*bytes.Buffer).String()
			if !strings.Contains(stderr, `followup ask=event:ask-1 from="Dana"`) || !strings.Contains(stderr, `text="Use eu-west instead."`) || !strings.Contains(stderr, `next anx reply thread:ask-1 "<message>"`) {
				t.Fatalf("followup notice missing from stderr: %q", stderr)
			}
			if strings.Contains(out.String(), "eu-west") {
				t.Fatalf("followup notice leaked into stdout: %s", out.String())
			}
			if acks.Load() != 1 {
				t.Fatalf("terminal outcome acks=%d", acks.Load())
			}
		})
	}
}

func TestAwaitFollowupJSONStaysQuiet(t *testing.T) {
	var acks atomic.Int32
	server := followupAskServer(t, `{"status":"answered","response":{"response_text":"Go","outcome":"answered","responding_actor_id":"human-1"}}`, &acks)
	defer server.Close()
	a, out := dailyTestApp(t, server.URL)
	if exit := a.Run([]string{"--json", "--as", "worker", "await", "event:ask-1", "--timeout", "2s"}); exit != 0 {
		t.Fatalf("exit=%d: %s", exit, out.String())
	}
	if stderr := a.Stderr.(*bytes.Buffer).String(); strings.Contains(stderr, "followup") {
		t.Fatalf("json mode printed a notice: %q", stderr)
	}
	if asMap(commandDoc(t, a, out)["result"])["answer"] != "Go" {
		t.Fatalf("answer lost: %s", out.String())
	}
}

func TestAwaitStopOnFollowupReturnsTheReply(t *testing.T) {
	var acks atomic.Int32
	server := followupAskServer(t, "", &acks)
	defer server.Close()
	a, out := dailyTestApp(t, server.URL)
	if exit := a.Run([]string{"--json", "--as", "worker", "await", "event:ask-1", "--stop-on-followup", "--timeout", "2s"}); exit != 0 {
		t.Fatalf("exit=%d: %s", exit, out.String())
	}
	result := asMap(commandDoc(t, a, out)["result"])
	followup := asMap(result["followup"])
	if result["status"] != "open" || result["stopped_on"] != "followup" || followup["text"] != "Use eu-west instead." || result["inbox_thread_ref"] != "thread:ask-1" {
		t.Fatalf("stop-on-followup result: %s", out.String())
	}
	if acks.Load() != 0 {
		t.Fatalf("an open ask must not be acknowledged: acks=%d", acks.Load())
	}
}

func TestAwaitStopOnFollowupTextModePrintsReplyAndNext(t *testing.T) {
	var acks atomic.Int32
	server := followupAskServer(t, "", &acks)
	defer server.Close()
	a, out := dailyTestApp(t, server.URL)
	if exit := a.Run([]string{"--text", "--as", "worker", "await", "event:ask-1", "--stop-on-followup", "--timeout", "2s"}); exit != 0 {
		t.Fatalf("exit=%d: %s", exit, out.String())
	}
	text := out.String()
	if !strings.Contains(text, "Use eu-west instead.") || !strings.Contains(text, "next anx reply thread:ask-1") {
		t.Fatalf("text mode stop-on-followup missing reply or next hint: %q", text)
	}
}

func TestAwaitStopOnFollowupUsage(t *testing.T) {
	for _, args := range [][]string{
		{"await", "--answers", "--stop-on-followup"},
		{"await", "card:task-1", "--stop-on-followup"},
	} {
		a, out := dailyTestApp(t, "http://127.0.0.1:1")
		if exit := a.Run(append([]string{"--json", "--as", "worker"}, args...)); exit != 2 {
			t.Fatalf("%v exit=%d: %s", args, exit, out.String())
		}
	}
}
