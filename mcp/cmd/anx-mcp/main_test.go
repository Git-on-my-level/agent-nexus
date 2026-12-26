package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestLogsEnabled(t *testing.T) {
	cases := []struct {
		level string
		want  bool
	}{
		{"debug", true},
		{"INFO", true},
		{"  info  ", true},
		{"warn", false},
		{"warning", false},
		{"error", false},
		{"", false},
		{"unknown", false},
	}
	for _, tc := range cases {
		if got := logsEnabled(tc.level); got != tc.want {
			t.Errorf("logsEnabled(%q) = %v, want %v", tc.level, got, tc.want)
		}
	}
}

func TestDefaultCatalogBuilds(t *testing.T) {
	cat, err := defaultCatalog()
	if err != nil {
		t.Fatalf("defaultCatalog() error = %v", err)
	}
	if len(cat.Tools()) == 0 {
		t.Fatal("defaultCatalog() returned zero tools")
	}
}

func TestRunRejectsInvalidFlagsAndArgs(t *testing.T) {
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open devnull: %v", err)
	}
	defer devNull.Close()

	if err := run(context.Background(), []string{"--not-a-flag"}, devNull, devNull, devNull); err == nil {
		t.Fatal("expected flag parse error for unknown flag")
	}
	if err := run(context.Background(), []string{"unexpected"}, devNull, devNull, devNull); err == nil || !strings.Contains(err.Error(), "unexpected arguments") {
		t.Fatalf("expected unexpected arguments error, got %v", err)
	}
	t.Setenv("ANX_AS", "")
	if err := run(context.Background(), nil, devNull, devNull, devNull); err == nil || !strings.Contains(err.Error(), "--as") {
		t.Fatalf("expected missing --as error, got %v", err)
	}
}
