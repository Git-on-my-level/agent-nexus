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
	"strings"
	"syscall"

	"agent-nexus-core/internal/storage"
)

func runPrivateAccessMaintenanceCLI(args []string, out, diagnostics io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := privateAccessMaintenanceCLI(ctx, args, out, diagnostics); err != nil {
		fmt.Fprintln(diagnostics, err)
		return 1
	}
	return 0
}

func privateAccessMaintenanceCLI(ctx context.Context, args []string, out, diagnostics io.Writer) error {
	const command = "drop-legacy-access-index"
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	flags.Usage = func() {
		fmt.Fprintln(diagnostics, "Usage: anx-core storage-maintenance drop-legacy-access-index {status|plan|pin-recovery|prepare|verify-parity|drop} [options]")
		fmt.Fprintln(diagnostics, "Run from a human operator shell with local workspace access. Stop core for pin-recovery, prepare, verify-parity and drop.")
		flags.PrintDefaults()
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") ||
		len(args) == 2 && args[0] == command && (args[1] == "--help" || args[1] == "-h") {
		flags.Usage()
		return nil
	}
	if len(args) == 0 || args[0] != command {
		flags.Usage()
		return errors.New("expected storage-maintenance drop-legacy-access-index")
	}
	args = args[1:]
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		flags.Usage()
		return errors.New("an explicit storage maintenance action is required")
	}
	action, args := args[0], args[1:]
	root := flags.String("workspace", envString("ANX_WORKSPACE_ROOT", defaultWorkspaceRoot), "initialized workspace directory")
	backup := flags.String("backup", "", "path to a verified backup bundle, defaults to the newest local bundle")
	maxAge := flags.Duration("backup-max-age", storage.DefaultPrivateAccessBackupMaxAge, "maximum backup age")
	copySource := flags.String("copy", "", "checkpointed SQLite source to qualify read-only with verify-parity")
	copyState := flags.String("state-dir", "", "private scratch directory for resuming verify-parity --copy")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected storage maintenance arguments")
	}
	if *copySource != "" {
		if action != "verify-parity" {
			return errors.New("--copy is available with verify-parity")
		}
		encoder := json.NewEncoder(out)
		err := storage.RunPrivateAccessCopyParity(ctx, *copySource, *copyState, func(progress storage.PrivateAccessCopyParityProgress) error {
			return encoder.Encode(progress)
		})
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return encoder.Encode(storage.PrivateAccessCopyParityProgress{Phase: "paused"})
		}
		return err
	}
	if *copyState != "" {
		return errors.New("--state-dir requires verify-parity --copy")
	}
	encode := json.NewEncoder(out)
	encode.SetIndent("", "  ")
	switch action {
	case "status":
		status, err := storage.ReadPrivateAccessDropStatus(ctx, *root)
		if err != nil {
			return err
		}
		return encode.Encode(status)
	case "pin-recovery":
		return storage.RunPrivateAccessPreDrop(ctx, *root, action, *backup, *maxAge)
	case "prepare", "verify-parity":
		if err := storage.RunPrivateAccessPreDrop(ctx, *root, action, *backup, *maxAge); err != nil {
			return err
		}
		status, err := storage.ReadPrivateAccessDropStatus(ctx, *root)
		if err != nil {
			return err
		}
		return encode.Encode(status)
	case "plan":
		plan, err := storage.PlanPrivateAccessDrop(ctx, *root, *backup, *maxAge)
		if err != nil {
			return err
		}
		return encode.Encode(plan)
	case "drop":
		result, err := storage.RunPrivateAccessDrop(ctx, *root, *backup, *maxAge)
		if err != nil {
			return err
		}
		return encode.Encode(result)
	default:
		flags.Usage()
		return fmt.Errorf("unknown storage maintenance action %q", action)
	}
}
