package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"agent-nexus-core/internal/storage"
)

func accessIndexRetirementUsage(w io.Writer) {
	fmt.Fprintln(w, "  anx-core storage-maintenance access-index prepare [--workspace <root>]")
	fmt.Fprintln(w, "  anx-core storage-maintenance access-index plan [--bundle <dir>] [--verify-bundle] [--verify-tmpdir <dir>] [--workspace <root>]")
	fmt.Fprintln(w, "  anx-core storage-maintenance access-index drop [--defer-reclaim] [--direct-drop] [--fast-cold-bundle] [--bundle <dir>] [--verify-tmpdir <dir>] [--workspace <root>]")
}

// runAccessIndexRetirementCLI serves prepare, plan and drop. drop needs core
// stopped; rerunning it resumes an interrupted drop from its journal.
func runAccessIndexRetirementCLI(verb string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("access-index "+verb, flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("workspace", envString("ANX_WORKSPACE_ROOT", defaultWorkspaceRoot), "initialized workspace root containing state.sqlite")
	var bundle, tmpdir *string
	var verify *bool
	var options storage.PrivateAccessDropOptions
	if verb == "drop" {
		flags.BoolVar(&options.DeferReclaim, "defer-reclaim", false, "leave free pages for online incremental vacuum")
		flags.BoolVar(&options.DirectDrop, "direct-drop", false, "drop eligible legacy tables directly and checkpoint each one")
		flags.BoolVar(&options.FastColdBundle, "fast-cold-bundle", false, "require a byte-identical cold zstd bundle instead of integrity and row scans")
	}
	if verb != "prepare" {
		bundle = flags.String("bundle", "", "pre-drop backup bundle (default <workspace>/recovery/pre-drop)")
		tmpdir = flags.String("verify-tmpdir", os.Getenv(storage.PrivateAccessBackupVerifyTmpEnv), "scratch volume for decoding the bundle when streaming verification cannot run (or "+storage.PrivateAccessBackupVerifyTmpEnv+")")
	}
	if verb == "plan" {
		verify = flags.Bool("verify-bundle", false, "also verify the pre-drop bundle (holds the writer; run with core stopped)")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *root == "" {
		flags.Usage()
		return 2
	}
	if tmpdir != nil && *tmpdir != "" {
		os.Setenv(storage.PrivateAccessBackupVerifyTmpEnv, *tmpdir)
	}
	if bundle != nil && *bundle == "" {
		*bundle = storage.PrivateAccessDropBundlePath(*root)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var result any
	var err error
	code := 0
	switch verb {
	case "prepare":
		err = storage.PreparePrivateAccessIndependentAt(ctx, *root)
		result = map[string]any{"prepared": err == nil}
	case "plan":
		var status storage.PrivateAccessRetirementStatus
		status, err = storage.PlanPrivateAccessDrop(ctx, *root, *bundle, *verify)
		result = status
		if err == nil && len(status.BlockedBy) != 0 {
			code = 3
		}
	case "drop":
		result, err = storage.RunPrivateAccessDropWithOptions(ctx, *root, *bundle, options)
	}
	if err != nil {
		fmt.Fprintf(stderr, "access-index %s: %v\n", verb, err)
		if verb == "drop" {
			fmt.Fprintln(stderr, "access-index drop: rerun the same command to resume; it continues from the retirement journal.")
		}
		return 1
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return 1
	}
	return code
}
