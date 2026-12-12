package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	hostbridge "agent-nexus-cli/internal/bridge"
	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/integrations"
)

// bridgeReconcileOutcomes maps an operator-verified outcome to the retained
// receipt state the supervisor already understands:
//   - completed: delivered, so the next sight of the wake reports complete;
//   - failed: failed, so the next sight reports runtime_failed;
//   - discard: acknowledged, a local fence that never re-runs or reports.
var bridgeReconcileOutcomes = map[string]string{"completed": "delivered", "failed": "failed", "discard": "acknowledged"}

func bridgeReconcileUsage() string {
	return "anx bridge reconcile [--as <agent>] [--workspace <id|alias>] [--wakeup-id <id> | --all] [--dry-run | --yes --outcome completed|failed|discard [--force]]"
}

func init() {
	localHelperTopics = append(localHelperTopics, localHelperTopic{
		Path:        "bridge reconcile",
		Summary:     "Inspect and settle wake runtime receipts left executing or uncertain after an interrupted run.",
		JSONShape:   "`dry_run`, `outcome`, `receipts`, `reconciled`, `refused`",
		Composition: "Lists every stuck runtime receipt with workspace_id, agent, wakeup_id, state and age. Without --yes it only previews (no flags previews the whole host). --yes needs an explicit --outcome and a target (--as, --workspace or --wakeup-id) or --all: completed reports the wake complete on its next delivery, failed reports runtime_failed, discard fences it locally without reporting. The original receipt is archived under runtime-receipts/reconciled. An executing receipt is refused while its recorded runtime process (group) lives, or, when none was recorded, while its bridge process or namespace owner lives. Stop the consumer with anx bridge stop before settling an executing handoff or using --force after confirming the wake is idle (PID reuse, a lost final receipt write). Verify the external outcome first; reconcile never re-runs a wake.",
		Flags: []localHelperFlag{
			{Name: "--as <agent>", Description: "Only receipts of this registered agent."},
			{Name: "--workspace <id|alias>", Description: "Only receipts of this workspace ID or configured alias."},
			{Name: "--wakeup-id <id>", Description: "Only the receipt for this wake."},
			{Name: "--dry-run", Description: "Preview only; never mutates (the default without --yes)."},
			{Name: "--yes", Description: "Apply --outcome to every listed, settleable receipt; needs a target filter or --all."},
			{Name: "--outcome <completed|failed|discard>", Description: "Verified outcome to record; required with --yes."},
			{Name: "--all", Description: "With --yes, apply to every stuck receipt on this host."},
			{Name: "--force", Description: "With --yes --outcome, stop the consumer first and confirm the wake is idle before overriding a busy check."},
		},
		Examples: []string{"anx bridge reconcile --as worker --dry-run", "anx bridge reconcile --as worker --workspace example --yes --outcome failed"},
	})
}

type bridgeReconcileOptions struct {
	dryRun, yes, all, force bool
	outcome, wake           string
	as, workspace           string
}

func parseBridgeReconcileOptions(args []string, cfg config.Resolved) (bridgeReconcileOptions, error) {
	o := bridgeReconcileOptions{as: strings.TrimSpace(cfg.Sources["bridge_as"]), workspace: strings.TrimSpace(cfg.Sources["bridge_workspace"])}
	fs := newSilentFlagSet("bridge reconcile")
	fs.BoolVar(&o.dryRun, "dry-run", false, "Preview only")
	fs.BoolVar(&o.yes, "yes", false, "Apply the outcome")
	fs.StringVar(&o.outcome, "outcome", "", "completed, failed or discard")
	fs.StringVar(&o.wake, "wakeup-id", "", "Only this wake")
	fs.BoolVar(&o.all, "all", false, "Apply to every stuck receipt on this host")
	fs.BoolVar(&o.force, "force", false, "Settle receipts that still look running")
	if e := fs.Parse(args); e != nil {
		return o, errnorm.Usage("invalid_flags", e.Error())
	}
	if len(fs.Args()) != 0 {
		return o, errnorm.Usage("invalid_args", "usage: "+bridgeReconcileUsage())
	}
	o.outcome = strings.ToLower(strings.TrimSpace(o.outcome))
	o.wake = strings.TrimSpace(o.wake)
	if _, ok := bridgeReconcileOutcomes[o.outcome]; o.outcome != "" && !ok {
		return o, errnorm.Usage("invalid_flags", "--outcome must be completed, failed or discard")
	}
	targeted := o.as != "" || o.workspace != "" || o.wake != ""
	if o.all && targeted {
		return o, errnorm.Usage("invalid_flags", "--all cannot be combined with --as, --workspace or --wakeup-id")
	}
	if o.yes && o.outcome == "" {
		return o, errnorm.Usage("invalid_flags", "--yes requires an explicit --outcome completed|failed|discard")
	}
	if o.yes && !targeted && !o.all {
		return o, errnorm.Usage("invalid_flags", "--yes requires --as, --workspace or --wakeup-id, or --all for every stuck receipt on this host")
	}
	if o.force && !o.yes {
		return o, errnorm.Usage("invalid_flags", "--force requires --yes --outcome completed|failed|discard")
	}
	if o.all && !o.yes {
		return o, errnorm.Usage("invalid_flags", "--all applies only with --yes; a preview already lists every stuck receipt")
	}
	if o.as != "" && !agentNamePattern.MatchString(o.as) {
		return o, errnorm.Usage("invalid_flags", "--as must name a registered agent")
	}
	if o.dryRun && o.yes {
		return o, errnorm.Usage("invalid_flags", "--dry-run and --yes are mutually exclusive")
	}
	return o, nil
}

func (a *App) reconcileHostBridge(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	o, e := parseBridgeReconcileOptions(args, cfg)
	if e != nil {
		return nil, e
	}
	root, e := a.hostBridgeRoot()
	if e != nil {
		return nil, e
	}
	reg, e := hostbridge.Load(root)
	if e != nil {
		return nil, e
	}
	aliases := map[string]string{}
	if o.workspace != "" {
		if catalog, _, err := a.workspaceCatalog(cfg); err == nil {
			aliases = catalog.File.Aliases
		}
	}
	apply := o.yes && !o.dryRun
	now := a.clockNow()
	rows := []map[string]any{}
	reconciled, refused := 0, 0
	pending := 0
	for _, w := range reg.Workspaces {
		if o.workspace != "" && o.workspace != w.ID && strings.TrimRight(aliases[o.workspace], "/") != w.BaseURL {
			continue
		}
		for _, agent := range w.Agents {
			if o.as != "" && o.as != agent.Name {
				continue
			}
			for _, dir := range agent.RegistryDirs {
				found, err := stuckRuntimeReceipts(dir)
				if err != nil {
					return nil, errnorm.Local("receipt_unreadable", safeBridgeInspectionError(err))
				}
				live := askBridgeLockState(filepath.Join(dir, "consumer.lock")) == answerBridgeRunning
				for _, s := range found {
					if o.wake != "" && s.receipt.Wake != o.wake {
						continue
					}
					row := map[string]any{
						"workspace_id": w.ID, "agent": agent.Name, "actor_id": agent.ActorID,
						"wakeup_id": s.receipt.Wake, "state": s.receipt.State, "receipt": filepath.Base(s.path),
						"updated_at": s.modified.UTC().Format(time.RFC3339), "age_seconds": int64(now.Sub(s.modified).Seconds()),
						"handoff": strings.HasPrefix(s.receipt.Wake, "handoff-"),
					}
					if s.receipt.PID > 0 {
						row["pid"] = s.receipt.PID
					}
					if s.receipt.RuntimePID > 0 {
						row["runtime_pid"] = s.receipt.RuntimePID
					}
					if s.receipt.RuntimePGID > 0 {
						row["runtime_pgid"] = s.receipt.RuntimePGID
					}
					if s.receipt.State == "failed" {
						pending++
						row["action"] = "pending_failure_report"
						rows = append(rows, row)
						continue
					}
					if reason := runtimeReceiptBusy(s.receipt, live); reason != "" {
						if !o.force {
							row["action"], row["refused"] = "refused", reason
							refused++
							rows = append(rows, row)
							continue
						}
						row["forced"] = reason
					}
					row["action"] = "would_" + firstNonEmpty(o.outcome, "settle")
					if apply {
						if err = settleRuntimeReceipt(ctx, s, o.outcome, now); err != nil {
							return nil, err
						}
						row["action"], row["new_state"] = o.outcome, bridgeReconcileOutcomes[o.outcome]
						reconciled++
					}
					rows = append(rows, row)
				}
			}
		}
	}
	data := map[string]any{"dry_run": !apply, "outcome": o.outcome, "receipts": rows, "reconciled": reconciled, "refused": refused}
	if !apply && len(rows) > refused+pending {
		outcome := firstNonEmpty(o.outcome, "<completed|failed|discard>")
		next := []string{"anx", "bridge", "reconcile"}
		if o.as != "" {
			next = append(next, "--as", o.as)
		}
		if o.workspace != "" {
			next = append(next, "--workspace", o.workspace)
		}
		if o.wake != "" {
			next = append(next, "--wakeup-id", o.wake)
		}
		if o.as == "" && o.workspace == "" && o.wake == "" {
			next = append(next, "--all")
		}
		data["next"] = strings.Join(append(next, "--yes", "--outcome", outcome), " ")
	}
	return &commandResult{Data: data}, nil
}

type stuckRuntimeReceipt struct {
	path     string
	modified time.Time
	receipt  runtimeWakeReceipt
}

// stuckRuntimeReceipts lists receipts a crashed or interrupted wake left
// executing or uncertain, plus failures pending reporting, oldest first.
func stuckRuntimeReceipts(namespace string) ([]stuckRuntimeReceipt, error) {
	var out []stuckRuntimeReceipt
	err := walkRuntimeReceipts(namespace, func(path string, r runtimeWakeReceipt) error {
		if r.State != "executing" && r.State != "uncertain" && r.State != "failed" {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		out = append(out, stuckRuntimeReceipt{path: path, modified: info.ModTime(), receipt: r})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].modified.Equal(out[j].modified) {
			return out[i].path < out[j].path
		}
		return out[i].modified.Before(out[j].modified)
	})
	return out, nil
}

const reconcileBusyRemedy = "; wait for it to finish or stop the service with anx bridge stop, then confirm the wake is idle before rerunning with --yes --outcome <completed|failed|discard> --force"

// runtimeReceiptBusy names why an executing receipt may still change.
//   - A recorded runtime child decides: the wake runs while that process
//     group (or, without one, that PID) lives, even after the bridge that
//     launched it crashed and restarted. When it is gone but the launching
//     bridge still lives, the bridge may be writing the final receipt.
//   - Without a recorded runtime (pre-start or legacy receipt) the wake may
//     run while its bridge process or any namespace owner lives.
func runtimeReceiptBusy(r runtimeWakeReceipt, live bool) string {
	if r.State != "executing" {
		return ""
	}
	if r.RuntimePID > 0 {
		if r.RuntimePGID > 0 && bridgeProcessGroupAlive(r.RuntimePGID) {
			return fmt.Sprintf("wake_running: runtime process group %d is still running", r.RuntimePGID) + reconcileBusyRemedy
		}
		if bridgeProcessAlive(r.RuntimePID) {
			return fmt.Sprintf("wake_running: runtime process %d is still running", r.RuntimePID) + reconcileBusyRemedy
		}
		if r.PID > 0 && bridgeProcessAlive(r.PID) {
			return fmt.Sprintf("wake_finishing: runtime exited but bridge process %d may still record its outcome", r.PID) + reconcileBusyRemedy
		}
		return ""
	}
	if r.PID > 0 && bridgeProcessAlive(r.PID) {
		return fmt.Sprintf("wake_running: bridge process %d that started this wake is still running", r.PID) + reconcileBusyRemedy
	}
	if live {
		return "wake_running: the bridge service still owns this namespace and no runtime process was recorded" + reconcileBusyRemedy
	}
	return ""
}

// settleRuntimeReceipt archives the original receipt, then atomically
// replaces it with the settled state.
func settleRuntimeReceipt(ctx context.Context, s stuckRuntimeReceipt, outcome string, now time.Time) error {
	// Legacy dispatchers can still finish a live command or convert an
	// executing handoff to uncertain. In those cases --force cannot replace
	// the common consumer fence with the newer receipt lock.
	if s.receipt.State == "executing" && (strings.HasPrefix(s.receipt.Wake, "handoff-") || runtimeReceiptBusy(s.receipt, true) != "") {
		dir := filepath.Dir(filepath.Dir(s.path))
		release, err := lockResumeRoots([]string{dir})
		if err != nil {
			return fmt.Errorf("stop the namespace consumer with anx bridge stop before settling this execution: %w", err)
		}
		defer release()
	}
	unlock, err := lockRuntimeReceipt(ctx, s.path, s.receipt)
	if err != nil {
		return err
	}
	defer unlock()
	archive := filepath.Join(filepath.Dir(s.path), "reconciled")
	if e := os.MkdirAll(archive, 0700); e != nil {
		return e
	}
	name := strings.TrimSuffix(filepath.Base(s.path), ".json") + fmt.Sprintf(".%d.json", now.UnixNano())
	if e := integrations.PrivateWrite(filepath.Join(archive, name), integrations.JSON(s.receipt)); e != nil {
		return e
	}
	r := s.receipt
	r.State, r.PID, r.RuntimePID, r.RuntimePGID, r.Failure = bridgeReconcileOutcomes[outcome], 0, 0, 0, ""
	if outcome == "failed" {
		r.Failure = runtimeFailedCode
	}
	return integrations.PrivateWrite(s.path, integrations.JSON(r))
}
