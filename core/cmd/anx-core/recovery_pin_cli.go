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
	"syscall"

	"agent-nexus-core/internal/storage"
)

func recoveryPinUsage(w io.Writer) {
	fmt.Fprintln(w, "  anx-core storage-maintenance pin-status [--json] [--workspace <root>]")
	fmt.Fprintln(w, "  anx-core storage-maintenance pin-recovery [--restored] [--workspace <root>]")
}

// runRecoveryPinCLI serves pin-status and pin-recovery. pin-recovery verifies
// <deployment_root>/recovery/pre-phase2 against the stopped workspace; set
// ANX_BACKUP_VERIFY_TMPDIR to a volume with room for the decoded SQLite
// payload plus 8 GiB.
func runRecoveryPinCLI(args []string, stdout, stderr io.Writer) int {
	verb, args := args[0], args[1:]
	flags := flag.NewFlagSet(verb, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage:")
		recoveryPinUsage(stderr)
		flags.PrintDefaults()
	}
	root := flags.String("workspace", envString("ANX_WORKSPACE_ROOT", defaultWorkspaceRoot), "initialized workspace root containing state.sqlite")
	var asJSON, restored *bool
	if verb == "pin-status" {
		asJSON = flags.Bool("json", false, "print the status as one JSON document")
	} else {
		restored = flags.Bool("restored", false, "accept a bundle recorded for another workspace directory when its verified content digest matches this workspace")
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := recoveryPinCommand(ctx, verb, *root, asJSON != nil && *asJSON, restored != nil && *restored, stdout); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", verb, err)
		return 1
	}
	return 0
}

func recoveryPinCommand(ctx context.Context, verb, root string, asJSON, restored bool, stdout io.Writer) error {
	if verb == "pin-recovery" {
		result, err := storage.PinPrePhase2Recovery(ctx, root, restored)
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(result)
	}
	status, err := storage.ReadRecoveryPinStatus(ctx, root)
	if err != nil {
		return err
	}
	if asJSON {
		return json.NewEncoder(stdout).Encode(status)
	}
	_, err = fmt.Fprintf(stdout, "required=%t pinned=%t exempt=%t claimed=%t stale=%t reason=%s ledger_max=%d recovery_path=%s\n",
		status.Required, status.Pinned, status.Exempt, status.Claimed, status.Stale, status.Reason, status.LedgerMax, status.RecoveryPath)
	return err
}
