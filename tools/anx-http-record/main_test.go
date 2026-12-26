package main

import (
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestParseFlagsValidation(t *testing.T) {
	if _, err := parseFlags(nil); err == nil || !strings.Contains(err.Error(), "--upstream") {
		t.Fatalf("expected --upstream error, got %v", err)
	}
	if _, err := parseFlags([]string{"--upstream", "http://127.0.0.1:8000"}); err == nil || !strings.Contains(err.Error(), "--output") {
		t.Fatalf("expected --output error, got %v", err)
	}
	if _, err := parseFlags([]string{"--upstream", "ftp://example.com", "--output", "out.jsonl"}); err == nil || !strings.Contains(err.Error(), "http or https") {
		t.Fatalf("expected scheme error, got %v", err)
	}
	if _, err := parseFlags([]string{"--upstream", "http://127.0.0.1:8000", "--output", "out.jsonl", "--max-body-bytes", "-1"}); err == nil || !strings.Contains(err.Error(), "--max-body-bytes") {
		t.Fatalf("expected negative max-body-bytes error, got %v", err)
	}

	cfg, err := parseFlags([]string{"--listen", "127.0.0.1:9000", "--upstream", "http://127.0.0.1:8000", "--output", "/tmp/rec.jsonl", "--mutations-only"})
	if err != nil {
		t.Fatalf("parseFlags() error = %v", err)
	}
	if cfg.listenAddr != "127.0.0.1:9000" || cfg.outputPath != "/tmp/rec.jsonl" || !cfg.mutationsOnly || cfg.upstream.Host != "127.0.0.1:8000" {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
	if err := run([]string{"--help"}); !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("run(--help) = %v, want flag.ErrHelp", err)
	}
}
