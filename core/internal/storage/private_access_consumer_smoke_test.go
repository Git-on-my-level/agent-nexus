package storage

import (
	"context"
	"maps"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPrivateAccessPostDropConsumerSmokeKeepsGateClosed(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	proof, err := requirePrivateAccessConsumers(ctx)
	if proof.Version != privateAccessConsumerSmokeVersion || len(proof.BinarySHA256) != 64 {
		t.Fatalf("smoke omitted its binary identity: %+v, %v", proof, err)
	}
	if err == nil || !strings.Contains(err.Error(), "Startup schema and ledger checks:") ||
		!strings.Contains(err.Error(), "this build cannot serve a workspace with the legacy index retired") {
		t.Fatalf("runtime smoke did not exercise the post-drop opener: %v", err)
	}
	if !strings.Contains(err.Error(), "Purge and handle reservation: smoke case missing") {
		t.Fatalf("gate accepted incomplete consumer coverage: %v", err)
	}
	if strings.Contains(err.Error(), "Offline compaction and online storage jobs:") {
		t.Fatalf("retired storage maintenance smoke failed: %v", err)
	}
}

func TestPrivateAccessConsumerSmokeCoversAuditRows(t *testing.T) {
	audit, err := os.ReadFile("../../docs/specs/legacy-access-consumers.md")
	if err != nil {
		t.Fatal(err)
	}
	consumers := make(map[string]bool)
	for _, line := range strings.Split(string(audit), "\n") {
		entry, ok := strings.CutPrefix(line, "| ")
		if !ok || strings.HasPrefix(entry, "---") {
			continue
		}
		name, _, _ := strings.Cut(entry, " |")
		name = strings.TrimSpace(name)
		if name != "Consumer" && name != "Release parity and earlier migrations" {
			consumers[name] = true
		}
	}
	smoke := make(map[string]bool)
	for _, test := range privateAccessSmokeCases {
		if smoke[test.name] {
			t.Fatalf("duplicate smoke case %q", test.name)
		}
		smoke[test.name] = true
	}
	if !maps.Equal(consumers, smoke) {
		t.Fatalf("consumer smoke inventory differs from the audit: smoke=%v audit=%v", smoke, consumers)
	}
}
