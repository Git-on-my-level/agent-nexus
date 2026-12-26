package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"agent-nexus-tools-anx-http-record/internal/compiler"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if stderr == nil {
		stderr = io.Discard
	}
	fs := flag.NewFlagSet("anx-http-compile", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var inputPath string
	var outputPath string
	fs.StringVar(&inputPath, "input", "", "required input JSONL recording path")
	fs.StringVar(&outputPath, "output", "", "required output compiled JSON path")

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
	if inputPath == "" || outputPath == "" {
		fmt.Fprintln(stderr, "--input and --output are required")
		return 2
	}

	inputFile, err := os.Open(inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "open input: %v\n", err)
		return 1
	}
	defer inputFile.Close()

	compiledRun, err := compiler.CompileJSONL(inputFile, compiler.Options{SourceRecording: inputPath})
	if err != nil {
		fmt.Fprintf(stderr, "compile recording: %v\n", err)
		return 1
	}

	raw, err := json.MarshalIndent(compiledRun, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "encode output: %v\n", err)
		return 1
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(outputPath, raw, 0o644); err != nil {
		fmt.Fprintf(stderr, "write output: %v\n", err)
		return 1
	}
	return 0
}
