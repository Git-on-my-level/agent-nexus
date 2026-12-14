package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// truncatedTopicReportServer models a busy topic: the workspace preview is
// truncated and omits the report document, which only docs.list returns.
func truncatedTopicReportServer(t *testing.T, headContent string, creates, revisions *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/topics/omi/workspace":
			_, _ = w.Write([]byte(`{"topic":{"id":"tp_9","handle":"omi","ref":"topic:omi","thread_id":"thread_9"},"documents":[{"id":"dc_old","ref":"document:old-notes","handle":"old-notes","title":"Old notes","state":"active"}],"resources_truncated":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/docs":
			if states := r.URL.Query()["state"]; strings.Join(states, ",") != "active,archived" {
				t.Errorf("docs.list must include active and archived documents, got state=%v", states)
			}
			_, _ = w.Write([]byte(`{"documents":[` +
				`{"id":"dc_old","ref":"document:old-notes","handle":"old-notes","title":"Old notes","state":"active","refs":["topic:omi"]},` +
				`{"id":"dc_elsewhere","ref":"document:release-report-elsewhere","handle":"release-report-elsewhere","title":"Release Report","state":"active","refs":["topic:other"]},` +
				`{"id":"dc_9","ref":"document:release-report","handle":"release-report","title":"Release Report","state":"active","refs":["topic:omi"]}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/docs/dc_9":
			_, _ = w.Write([]byte(`{"document":{"id":"dc_9","ref":"document:release-report","handle":"release-report","title":"Release Report","head_revision_id":"rev_1"},"revision":{"revision_id":"rev_1","content_type":"text","content":` + mustJSONString(t, headContent) + `}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/docs/dc_old":
			_, _ = w.Write([]byte(`{"document":{"id":"dc_old","ref":"document:old-notes","handle":"old-notes","title":"Old notes","head_revision_id":"rev_o"},"revision":{"revision_id":"rev_o","content_type":"text","content":"prose"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/docs/dc_9/revisions":
			*revisions++
			_, _ = w.Write([]byte(`{"document":{"id":"dc_9","head_revision_id":"rev_2"},"revision":{"revision_id":"rev_2"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/docs/dc_9/revisions/rev_2":
			_, _ = w.Write([]byte(`{"document_id":"dc_9","revision":{"revision_id":"rev_2","content_type":"text","content":` + mustJSONString(t, minimalVisualReport) + `}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/docs":
			*creates++
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"conflict","message":"document already exists"}}`))
		default:
			t.Errorf("unexpected report publish request %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
}

func writeReportFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	writeDerivedAgentFixture(t, home, "agent-report", `{"agent":"agent-report","actor_id":"actor-report","access_token":"token-report","access_token_expires_at":"2099-01-01T00:00:00Z"}`)
	file := filepath.Join(home, "report.json")
	if err := os.WriteFile(file, []byte(minimalVisualReport), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, file
}

func TestReportPublishExplicitDocResolvesBeyondTruncatedTopicWorkspace(t *testing.T) {
	t.Parallel()
	for _, docRef := range []string{"doc:release-report", "document:release-report", "release-report", "document:dc_9", "dc_9"} {
		t.Run(docRef, func(t *testing.T) {
			t.Parallel()
			var creates, revisions int
			server := truncatedTopicReportServer(t, minimalVisualReport, &creates, &revisions)
			defer server.Close()
			home, file := writeReportFixture(t)
			payload := assertEnvelopeOK(t, runCLIForTest(t, home, nil, nil, []string{
				"--json", "--base-url", server.URL, "--as", "agent-report", "report", "publish", file, "--topic", "topic:omi", "--doc", docRef,
			}))
			result := asMap(payload["result"])
			if result["action"] != "revised" || result["doc_ref"] != "document:release-report" || creates != 0 || revisions != 1 {
				t.Fatalf("expected --doc %s to revise the topic report: result=%#v creates=%d revisions=%d", docRef, result, creates, revisions)
			}
		})
	}
}

func TestReportPublishAutomaticRevisesReportBeyondTruncatedTopicWorkspace(t *testing.T) {
	t.Parallel()
	var creates, revisions int
	server := truncatedTopicReportServer(t, minimalVisualReport, &creates, &revisions)
	defer server.Close()
	home, file := writeReportFixture(t)
	// The report title is "Release report"; the stored document title differs only in case.
	payload := assertEnvelopeOK(t, runCLIForTest(t, home, nil, nil, []string{
		"--json", "--base-url", server.URL, "--as", "agent-report", "report", "publish", file, "--topic", "topic:omi",
	}))
	result := asMap(payload["result"])
	if result["action"] != "revised" || result["doc_ref"] != "document:release-report" || creates != 0 || revisions != 1 {
		t.Fatalf("expected automatic publish to revise the existing report instead of creating: result=%#v creates=%d revisions=%d", result, creates, revisions)
	}
}

func TestReportPublishCreateConflictWithNonReportDocSuggestsReplace(t *testing.T) {
	t.Parallel()
	var creates, revisions int
	server := truncatedTopicReportServer(t, "plain prose, not a report", &creates, &revisions)
	defer server.Close()
	home, file := writeReportFixture(t)
	response := assertEnvelopeError(t, runCLIForTest(t, home, nil, nil, []string{
		"--json", "--base-url", server.URL, "--as", "agent-report", "report", "publish", file, "--topic", "topic:omi",
	}))
	errBody := asMap(response["error"])
	text := anyStringValue(errBody["message"]) + " " + anyStringValue(asMap(errBody["details"])["hint"])
	if anyStringValue(errBody["code"]) != "report_document_conflict" || !strings.Contains(text, "--doc document:release-report --replace") || creates != 1 || revisions != 0 {
		t.Fatalf("expected a clear conflict naming --doc ... --replace: error=%#v creates=%d revisions=%d", errBody, creates, revisions)
	}
}

// A truncated preview that already holds the target must not trigger the
// workspace-wide docs.list: the fallback is paid only on a miss.
func TestReportPublishSkipsFullDocListWhenTruncatedPreviewHasTarget(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--doc", "doc:release-report"}, {}} {
		var revisions int
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/topics/omi/workspace":
				_, _ = w.Write([]byte(`{"topic":{"id":"tp_9","handle":"omi","ref":"topic:omi"},"documents":[{"id":"dc_9","ref":"document:release-report","handle":"release-report","title":"Release Report","state":"active"}],"resources_truncated":true}`))
			case r.Method == http.MethodGet && r.URL.Path == "/docs/dc_9":
				_, _ = w.Write([]byte(`{"document":{"id":"dc_9","ref":"document:release-report","handle":"release-report","title":"Release Report","head_revision_id":"rev_1"},"revision":{"revision_id":"rev_1","content_type":"text","content":` + mustJSONString(t, minimalVisualReport) + `}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/docs/dc_9/revisions":
				revisions++
				_, _ = w.Write([]byte(`{"document":{"id":"dc_9","head_revision_id":"rev_2"},"revision":{"revision_id":"rev_2"}}`))
			case r.Method == http.MethodGet && r.URL.Path == "/docs/dc_9/revisions/rev_2":
				_, _ = w.Write([]byte(`{"document_id":"dc_9","revision":{"revision_id":"rev_2","content_type":"text","content":` + mustJSONString(t, minimalVisualReport) + `}}`))
			default:
				t.Errorf("unexpected request %s %s (docs.list must not run on a preview hit)", r.Method, r.URL.String())
				http.NotFound(w, r)
			}
		}))
		home, file := writeReportFixture(t)
		argv := append([]string{"--json", "--base-url", server.URL, "--as", "agent-report", "report", "publish", file, "--topic", "topic:omi"}, args...)
		payload := assertEnvelopeOK(t, runCLIForTest(t, home, nil, nil, argv))
		server.Close()
		if asMap(payload["result"])["action"] != "revised" || revisions != 1 {
			t.Fatalf("args %v: expected a revision from the preview hit, got %#v revisions=%d", args, payload["result"], revisions)
		}
	}
}
