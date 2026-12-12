package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	contractenums "agent-nexus-contracts-go-client/enums"
	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/storage"
)

func runStorageMaintenanceCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "pin-status" || args[0] == "pin-recovery") {
		return runRecoveryPinCLI(args, stdout, stderr)
	}
	if len(args) > 0 && args[0] == "audit-migrations" {
		return runMigrationAuditCLI(args[1:], stdout, stderr)
	}
	if len(args) > 1 && args[0] == "access-index" && args[1] == "verify-parity" {
		return runAccessIndexParityCLI(args[2:], stdout, stderr)
	}
	if len(args) > 1 && args[0] == "access-index" && (args[1] == "prepare" || args[1] == "plan" || args[1] == "drop") {
		return runAccessIndexRetirementCLI(args[1], args[2:], stdout, stderr)
	}
	usage := func() {
		fmt.Fprintln(stderr, "Usage:")
		fmt.Fprintln(stderr, "  anx-core storage-maintenance access-index status [--workspace <root>]")
		fmt.Fprintln(stderr, "  anx-core storage-maintenance access-index set-mode <off|compare|on> [--workspace <root>]")
		fmt.Fprintln(stderr, "  anx-core storage-maintenance access-index verify-parity --scratch-dir <dir> [--workspace <root>]")
		accessIndexRetirementUsage(stderr)
		fmt.Fprintln(stderr, "  anx-core storage-maintenance audit-migrations [--workspace <root>]")
		recoveryPinUsage(stderr)
		fmt.Fprintln(stderr, "The workspace defaults to ANX_WORKSPACE_ROOT or .anx-workspace.")
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		usage()
		return 0
	}
	if len(args) < 2 || args[0] != "access-index" {
		usage()
		return 2
	}

	var mode string
	verb, args := args[1], args[2:]
	switch verb {
	case "status":
	case "set-mode":
		if len(args) > 0 && contractenums.IsPrivateAccessMode(args[0]) {
			mode, args = args[0], args[1:]
		}
	default:
		usage()
		return 2
	}
	flags := flag.NewFlagSet("access-index "+verb, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = usage
	root := flags.String("workspace", envString("ANX_WORKSPACE_ROOT", defaultWorkspaceRoot), "initialized workspace root containing state.sqlite")
	// Output is always JSON; --json is accepted for scripts that ask for it
	// (the hosted Release B cutover runs status --json).
	flags.Bool("json", true, "print JSON (the only output format)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if verb == "set-mode" && mode == "" {
		fmt.Fprintln(stderr, "access-index set-mode: specify off, compare, or on")
		return 2
	}
	if flags.NArg() != 0 || *root == "" {
		usage()
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := runAccessIndexMaintenance(ctx, *root, mode, stdout); err != nil {
		fmt.Fprintf(stderr, "access-index %s: %v\n", verb, err)
		return 1
	}
	return 0
}

func runAccessIndexMaintenance(ctx context.Context, root, mode string, stdout io.Writer) error {
	db, err := storage.OpenMaintenanceDatabase(root, mode != "")
	if err != nil {
		return err
	}
	defer db.Close()

	var state auth.PrivateAccessIndexState
	if mode == "" {
		state, err = auth.ReadPrivateAccessIndexState(ctx, db)
	} else {
		state, err = auth.SetPrivateAccessIndexMode(ctx, db, mode)
	}
	if err != nil {
		return err
	}
	// Status and set-mode stay O(1): the full-ledger parity diff and the
	// classified plan belong to access-index plan and drop. set-mode has
	// already committed, so this read only reports the state it left.
	retirement, err := storage.ReadPrivateAccessRetirementStatus(ctx, db, root)
	if err != nil {
		return err
	}
	// Retired and LegacyRetired repeat the retirement fields at the top
	// level, where the hosted cutover script reads them.
	return json.NewEncoder(stdout).Encode(struct {
		auth.PrivateAccessIndexState
		Retired       bool                                  `json:"retired"`
		LegacyRetired bool                                  `json:"legacy_retired"`
		CompareNote   string                                `json:"compare_note"`
		Retirement    storage.PrivateAccessRetirementStatus `json:"retirement"`
	}{state, retirement.Retired, retirement.LegacyRetired,
		"Compare counters are in-process only. See the serving core's logs or GET /auth/access/index.", retirement})
}

// runMigrationAuditCLI runs the row-level migration audits that boot skips.
// It opens the workspace read-only and may take minutes on a large database.
func runMigrationAuditCLI(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("audit-migrations", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("workspace", envString("ANX_WORKSPACE_ROOT", defaultWorkspaceRoot), "initialized workspace root containing state.sqlite")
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
	db, err := storage.OpenMaintenanceDatabase(*root, false)
	if err != nil {
		fmt.Fprintf(stderr, "audit-migrations: %v\n", err)
		return 1
	}
	defer db.Close()
	if err := storage.AuditRecordedMigrations(context.Background(), db); err != nil {
		fmt.Fprintf(stderr, "audit-migrations: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, `{"ok":true}`)
	return 0
}
