package app

import (
	"context"
	"encoding/json"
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
	return "anx bridge reconcile [--as <agent>] [--workspace <id|alias>] [--wakeup-id <id>] [--dry-run] [--yes] [--outcome completed|failed|discard]"
}

func init() {
	localHelperTopics = append(localHelperTopics, localHelperTopic{
		Path:        "bridge reconcile",
		Summary:     "Inspect and settle wake runtime receipts left executing or uncertain after an interrupted run.",
		JSONShape:   "`dry_run`, `outcome`, `receipts`, `reconciled`, `refused`",
		Composition: "Lists every stuck runtime receipt with workspace_id, agent, wakeup_id, state and age. Without --yes it only previews. --yes applies --outcome (default discard): completed reports the wake complete on its next delivery, failed reports runtime_failed, discard fences it locally without reporting. The original receipt is archived under runtime-receipts/reconciled. A receipt whose wake is still running (live namespace owner or live recorded PID) is refused. Verify the external outcome first; reconcile never re-runs a wake.",
		Flags: []localHelperFlag{
			{Name: "--as <agent>", Description: "Only receipts of this registered agent."},
			{Name: "--workspace <id|alias>", Description: "Only receipts of this workspace ID or configured alias."},
			{Name: "--wakeup-id <id>", Description: "Only the receipt for this wake."},
			{Name: "--dry-run", Description: "Preview only; never mutates (the default without --yes)."},
			{Name: "--yes", Description: "Apply --outcome to every listed, settleable receipt."},
			{Name: "--outcome <completed|failed|discard>", Description: "Verified outcome to record (default discard)."},
		},
		Examples: []string{"anx bridge reconcile --as worker --dry-run", "anx bridge reconcile --as worker --workspace example --yes --outcome failed"},
	})
}

type bridgeReconcileOptions struct {
	dryRun, yes   bool
	outcome, wake string
	as, workspace string
}

func parseBridgeReconcileOptions(args []string, cfg config.Resolved) (bridgeReconcileOptions, error) {
	o := bridgeReconcileOptions{as: strings.TrimSpace(cfg.Sources["bridge_as"]), workspace: strings.TrimSpace(cfg.Sources["bridge_workspace"])}
	fs := newSilentFlagSet("bridge reconcile")
	fs.BoolVar(&o.dryRun, "dry-run", false, "Preview only")
	fs.BoolVar(&o.yes, "yes", false, "Apply the outcome")
	fs.StringVar(&o.outcome, "outcome", "discard", "completed, failed or discard")
	fs.StringVar(&o.wake, "wakeup-id", "", "Only this wake")
	if e := fs.Parse(args); e != nil {
		return o, errnorm.Usage("invalid_flags", e.Error())
	}
	if len(fs.Args()) != 0 {
		return o, errnorm.Usage("invalid_args", "usage: "+bridgeReconcileUsage())
	}
	o.outcome = strings.ToLower(strings.TrimSpace(o.outcome))
	if _, ok := bridgeReconcileOutcomes[o.outcome]; !ok {
		return o, errnorm.Usage("invalid_flags", "--outcome must be completed, failed or discard")
	}
	if o.as != "" && !agentNamePattern.MatchString(o.as) {
		return o, errnorm.Usage("invalid_flags", "--as must name a registered agent")
	}
	if o.dryRun && o.yes {
		return o, errnorm.Usage("invalid_flags", "--dry-run and --yes are mutually exclusive")
	}
	o.wake = strings.TrimSpace(o.wake)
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
					if reason := runtimeReceiptBusy(s.receipt, live); reason != "" {
						row["action"], row["refused"] = "refused", reason
						refused++
						rows = append(rows, row)
						continue
					}
					row["action"] = "would_" + o.outcome
					if apply {
						if err = settleRuntimeReceipt(s, o.outcome, now); err != nil {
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
	if !apply && len(rows) > refused {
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
		data["next"] = strings.Join(append(next, "--yes", "--outcome", o.outcome), " ")
	}
	return &commandResult{Data: data}, nil
}

type stuckRuntimeReceipt struct {
	path     string
	modified time.Time
	receipt  runtimeWakeReceipt
}

// stuckRuntimeReceipts lists receipts a crashed or interrupted wake left
// executing or uncertain, oldest first. Settled receipts are not returned.
func stuckRuntimeReceipts(namespace string) ([]stuckRuntimeReceipt, error) {
	dir := filepath.Join(namespace, "runtime-receipts")
	files, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if len(files) > 10000 {
		return nil, fmt.Errorf("runtime receipt capacity exceeded")
	}
	out := []stuckRuntimeReceipt{}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, f.Name())
		raw, e := integrations.PrivateRead(path)
		if e != nil {
			return nil, e
		}
		var r runtimeWakeReceipt
		if e = json.Unmarshal(raw, &r); e != nil {
			return nil, e
		}
		if r.State != "executing" && r.State != "uncertain" {
			continue
		}
		info, e := f.Info()
		if e != nil {
			return nil, e
		}
		out = append(out, stuckRuntimeReceipt{path: path, modified: info.ModTime(), receipt: r})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].modified.Before(out[j].modified) })
	return out, nil
}

// runtimeReceiptBusy names why an executing receipt may still change. A
// recorded PID decides: the wake runs while that bridge process lives, even
// if a restarted service now owns the namespace. A legacy receipt without a
// PID is busy while any namespace owner is live.
func runtimeReceiptBusy(r runtimeWakeReceipt, live bool) string {
	if r.State != "executing" {
		return ""
	}
	if r.PID > 0 {
		if bridgeProcessAlive(r.PID) {
			return fmt.Sprintf("wake_running: process %d that started this wake is still running", r.PID)
		}
		return ""
	}
	if live {
		return "wake_running: the bridge service still owns this namespace; wait for the run or stop the service with anx bridge stop"
	}
	return ""
}

// settleRuntimeReceipt archives the original receipt, then atomically
// replaces it with the settled state.
func settleRuntimeReceipt(s stuckRuntimeReceipt, outcome string, now time.Time) error {
	archive := filepath.Join(filepath.Dir(s.path), "reconciled")
	if e := os.MkdirAll(archive, 0700); e != nil {
		return e
	}
	name := strings.TrimSuffix(filepath.Base(s.path), ".json") + fmt.Sprintf(".%d.json", now.UnixNano())
	if e := integrations.PrivateWrite(filepath.Join(archive, name), integrations.JSON(s.receipt)); e != nil {
		return e
	}
	r := s.receipt
	r.State, r.PID, r.Failure = bridgeReconcileOutcomes[outcome], 0, ""
	if outcome == "failed" {
		r.Failure = runtimeFailedCode
	}
	return integrations.PrivateWrite(s.path, integrations.JSON(r))
}
