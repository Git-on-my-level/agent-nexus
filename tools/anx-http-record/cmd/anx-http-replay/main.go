package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"agent-nexus-tools-anx-http-record/internal/compiled"
	"agent-nexus-tools-anx-http-record/internal/replay"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if stderr == nil {
		stderr = io.Discard
	}
	fs := flag.NewFlagSet("anx-http-replay", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var inputPath string
	var baseURL string
	var bindingsPath string
	fs.StringVar(&inputPath, "input", "", "required compiled replay JSON path")
	fs.StringVar(&baseURL, "base-url", "", "required target core base URL")
	fs.StringVar(&bindingsPath, "bindings-output", "", "optional output path for resolved runtime bindings JSON")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if inputPath == "" || baseURL == "" {
		fmt.Fprintln(stderr, "--input and --base-url are required")
		return 2
	}

	raw, err := os.ReadFile(inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "read input: %v\n", err)
		return 1
	}

	var compiledRun compiled.Run
	if err := json.Unmarshal(raw, &compiledRun); err != nil {
		fmt.Fprintf(stderr, "decode input: %v\n", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	bindings, err := replay.Replay(ctx, compiledRun, replay.Options{BaseURL: baseURL})
	if err != nil {
		fmt.Fprintf(stderr, "replay compiled seed: %v\n", err)
		return 1
	}

	if bindingsPath != "" {
		payload, err := json.MarshalIndent(bindings, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "encode bindings: %v\n", err)
			return 1
		}
		payload = append(payload, '\n')
		if err := os.WriteFile(bindingsPath, payload, 0o644); err != nil {
			fmt.Fprintf(stderr, "write bindings: %v\n", err)
			return 1
		}
	}
	return 0
}
