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

// runAccessIndexParityCLI rebuilds the independent private-access projection
// in a scratch SQLite file, attached beside the read-only live database, and
// compares it with the legacy owners. It never copies the live database, so
// the scratch directory needs room for the projection, not the workspace.
func runAccessIndexParityCLI(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("access-index verify-parity", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("workspace", envString("ANX_WORKSPACE_ROOT", defaultWorkspaceRoot), "initialized workspace root containing state.sqlite")
	scratch := flags.String("scratch-dir", os.Getenv(storage.PrivateAccessParityScratchEnv), "directory for the scratch projection (or "+storage.PrivateAccessParityScratchEnv+")")
	batch := flags.Int("batch", 2048, "rows per scan transaction")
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	result, err := storage.VerifyPrivateAccessParity(ctx, *root, *scratch, *batch)
	if err != nil {
		fmt.Fprintf(stderr, "access-index verify-parity: %v\n", err)
		if errors.Is(err, storage.ErrPrivateAccessParityMoved) {
			return 4 // retryable: the pinned live snapshot did not hold
		}
		return 1
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return 1
	}
	if !result.Matches {
		return 3
	}
	return 0
}
