package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
)

type policyArgs struct {
	verb, preset, path, why, quote, notes, decision, key string
	history                                              bool
	version, before, limit                               int
	evidence                                             trackedStrings
}

func parsePolicyArgs(args []string) (policyArgs, error) {
	p := policyArgs{}
	usage := func() (policyArgs, error) {
		return p, errnorm.Usage("invalid_args", "usage: anx policy show|init|edit|propose|confirm|reject|history")
	}
	if len(args) == 0 {
		return usage()
	}
	p.verb = args[0]
	fs := newSilentFlagSet("policy " + p.verb)
	args = args[1:]
	switch p.verb {
	case "show":
		fs.BoolVar(&p.history, "history", false, "Read recent versions")
	case "history":
		fs.IntVar(&p.before, "before", 0, "Continue before this version")
		fs.IntVar(&p.limit, "limit", 20, "Maximum versions to return")
	case "init":
		fs.StringVar(&p.preset, "preset", "minimal", "minimal, solo-founder or team")
	case "edit":
		fs.StringVar(&p.path, "from-file", "", "JSON containing rules, notes_md and change_note")
	case "propose":
		fs.StringVar(&p.path, "patch", "", "JSON merge patch file")
		fs.StringVar(&p.why, "why", "", "Reason for the change")
		fs.StringVar(&p.quote, "quote", "", "Human source quote")
		fs.StringVar(&p.notes, "notes-file", "", "Optional new policy notes")
		fs.StringVar(&p.key, "idempotency-key", "", "Stable key for one intended proposal")
		fs.Var(&p.evidence, "evidence", "Readable event ref (repeatable)")
	case "confirm", "reject":
		if len(args) == 0 {
			return usage()
		}
		var err error
		p.version, err = strconv.Atoi(args[0])
		if err != nil || p.version < 1 {
			return p, errnorm.Usage("invalid_args", "provide a positive policy version")
		}
		args = args[1:]
		fs.StringVar(&p.decision, "decision", "", "event:<ask-id> that records the human decision")
	default:
		return usage()
	}
	if err := fs.Parse(args); err != nil {
		return p, errnorm.Usage("invalid_flags", err.Error())
	}
	if fs.NArg() != 0 {
		return usage()
	}
	switch {
	case p.verb == "init" && p.preset != "minimal" && p.preset != "solo-founder" && p.preset != "team":
		return p, errnorm.Usage("invalid_flags", "--preset must be minimal, solo-founder or team")
	case p.verb == "propose" && (p.path == "" || p.why == "" || p.quote == "" || len(p.evidence.values) < 1 || len(p.evidence.values) > 8):
		return p, errnorm.Usage("invalid_flags", "--patch, --why, --quote and one to eight --evidence event:<id> are required")
	case p.decision != "" && !strings.HasPrefix(p.decision, "event:"):
		return p, errnorm.Usage("invalid_flags", "--decision must be event:<ask-id>")
	case p.verb == "history" && (p.before < 0 || p.limit < 1 || p.limit > 50):
		return p, errnorm.Usage("invalid_flags", "history supports a positive --before and --limit between 1 and 50")
	}
	return p, nil
}

func (a *App) runAskPolicy(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	p, err := parsePolicyArgs(args)
	if err != nil {
		return nil, err
	}
	command := "policy " + p.verb
	switch {
	case p.verb == "history" || p.history:
		path := "/ask-policy/versions"
		if p.verb == "history" {
			path += "?limit=" + strconv.Itoa(p.limit)
			if p.before > 0 {
				path += "&before=" + strconv.Itoa(p.before)
			}
		}
		return a.invokeRawJSON(ctx, cfg, command, http.MethodGet, path, nil)
	case p.verb == "confirm" || p.verb == "reject":
		body := map[string]any{}
		if p.decision != "" {
			body["decision_ref"] = p.decision
		}
		return a.invokeRawJSON(ctx, cfg, command, http.MethodPost, fmt.Sprintf("/ask-policy/%d/%s", p.version, p.verb), body)
	}
	activeResult, err := a.invokeRawJSON(ctx, cfg, "policy show", http.MethodGet, "/ask-policy", nil)
	if err != nil || p.verb == "show" {
		return activeResult, err
	}
	active := asMap(commandResultBody(activeResult)["active"])
	if active == nil {
		return nil, errnorm.Local("policy_response_invalid", "policy response is missing its active version")
	}
	base := intValue(active["version"])
	switch p.verb {
	case "init":
		if base != 0 {
			return nil, errnorm.Usage("policy_exists", "a policy is already active; use anx policy edit")
		}
		body := map[string]any{"base_version": 0, "rules": askPolicyPreset(p.preset, a.clockNow()), "change_note": "Initialize " + p.preset + " policy"}
		return a.invokeRawJSON(ctx, cfg, command, http.MethodPut, "/ask-policy", body)
	case "edit":
		body, err := a.readAskPolicyEdit(ctx, p.path, active)
		if err != nil {
			return nil, err
		}
		if _, set := body["base_version"]; !set {
			body["base_version"] = base
		}
		return a.invokeRawJSON(ctx, cfg, command, http.MethodPut, "/ask-policy", body)
	default:
		patch, err := a.readPolicyObject(p.path)
		if err != nil {
			return nil, err
		}
		body := map[string]any{"base_version": base, "patch": patch, "rationale": p.why, "source_quote": p.quote, "evidence": p.evidence.values}
		if p.notes != "" {
			notes, err := a.readRulingInput(p.notes, 8000*utf8.UTFMax)
			if err != nil {
				return nil, err
			}
			body["notes_md"] = string(notes)
		}
		if p.key == "" {
			raw, _ := json.Marshal(body)
			p.key = fmt.Sprintf("policy:%x", sha256.Sum256(raw))
		}
		body["idempotency_key"] = p.key
		return a.invokeRawJSON(ctx, cfg, command, http.MethodPost, "/ask-policy/propose", body)
	}
}

func (a *App) readPolicyObject(path string) (map[string]any, error) {
	raw, err := a.readRulingInput(path, 64*1024)
	if err != nil {
		return nil, err
	}
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil || body == nil {
		return nil, errnorm.Usage("invalid_request", "policy file must contain a JSON object")
	}
	return body, nil
}

func (a *App) readAskPolicyEdit(ctx context.Context, path string, active map[string]any) (map[string]any, error) {
	if path != "" {
		return a.readPolicyObject(path)
	}
	editor := strings.Fields(os.Getenv("EDITOR"))
	if len(editor) == 0 {
		return nil, errnorm.Usage("invalid_flags", "use --from-file or set EDITOR")
	}
	file, err := os.CreateTemp("", "anx-ask-policy-*.json")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(map[string]any{"rules": active["rules"], "notes_md": active["notes_md"], "change_note": ""})
	closeErr := file.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	cmd := exec.CommandContext(ctx, editor[0], append(editor[1:], file.Name())...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.Stdin, a.Stderr, a.Stderr
	if err = cmd.Run(); err != nil {
		return nil, err
	}
	return a.readPolicyObject(file.Name())
}

func askPolicyPreset(name string, now time.Time) map[string]any {
	ask := map[string]any{"review_link": map[string]any{"required_for": "approval"}}
	lint := map[string]any{"mode": "warn"}
	if name != "minimal" {
		ask["require"] = []string{"topic", "by", "default", "recommendation"}
		ask["approval_topics"] = []string{"workflow-edit", "ui-approval", "config-merge", "access-grant"}
		ask["max_title_chars"], ask["max_words"], ask["max_alternatives"] = 100, 250, 3
		ask["default_after"], ask["max_by"], ask["tone"] = "48h", "14d", "plain"
		ask["batching"] = map[string]any{"min_group": 3, "group_by": []string{"by", "topic"}, "level": "warn"}
	}
	if name == "solo-founder" {
		lint["enforce_after"] = now.UTC().AddDate(0, 0, 22).Format(time.DateOnly)
		lint["rules"] = map[string]string{"review_link_required": "enforce", "possible_duplicate": "enforce"}
	}
	return map[string]any{"schema": 1, "ask": ask, "lint": lint,
		"rulings":  map[string]any{"auto_resolve": "off", "max_history_share": .25, "min_agreement": .8, "max_active_matchers": 200},
		"learning": map[string]bool{"agents_may_propose": true}}
}

func parseAskLintArgs(args []string) (string, error) {
	fs := newSilentFlagSet("ask lint")
	path := fs.String("from-file", "", "Ask Markdown file")
	if err := fs.Parse(args); err != nil {
		return "", errnorm.Usage("invalid_flags", err.Error())
	}
	if *path == "" || fs.NArg() != 0 {
		return "", errnorm.Usage("invalid_args", "usage: anx ask lint --from-file ask.md")
	}
	return *path, nil
}

func (a *App) askSample(ctx context.Context, cfg config.Resolved, path string) (map[string]any, error) {
	cfg.JSON = true
	preview, err := a.runHumanAttentionCommand(ctx, "ask", []string{"--from-file", path, "--preview"}, cfg)
	if err != nil {
		return nil, err
	}
	return asMap(preview.Data), nil
}

func (a *App) runAskLint(ctx context.Context, cfg config.Resolved, args []string) (*commandResult, error) {
	path, err := parseAskLintArgs(args)
	if err != nil {
		return nil, err
	}
	sample, err := a.askSample(ctx, cfg, path)
	if err != nil {
		return nil, err
	}
	result, err := a.invokeRawJSON(ctx, cfg, "ask lint", http.MethodPost, "/ask-lint", sampleAskRequest(sample))
	if err != nil {
		return nil, err
	}
	body := commandResultBody(result)
	body["local_lint"] = sample["lint"]
	result.Warnings = append(result.Warnings, askPolicyWarnings(body)...)
	local := asMap(sample["lint"])
	for _, message := range stringList(local["warnings"]) {
		result.Warnings = append(result.Warnings, output.Warning{Code: "ask_authoring", Message: message})
	}
	for _, message := range stringList(local["errors"]) {
		result.Warnings = append(result.Warnings, output.Warning{Code: "ask_authoring", Message: message})
	}
	if local["valid"] == false || asMap(body["ask_lint"])["blocked"] == true {
		result.ExitCode = 9
	}
	return result, nil
}

func askPolicyWarnings(body map[string]any) []output.Warning {
	var warnings []output.Warning
	var appendFindings func(map[string]any)
	appendFindings = func(lint map[string]any) {
		for _, raw := range asSlice(lint["findings"]) {
			f := asMap(raw)
			if code := anyString(f["code"]); code != "" {
				warnings = append(warnings, output.Warning{Code: "ask_lint_" + code, Message: anyString(f["message"]), Details: f})
			}
		}
		for _, member := range asSlice(lint["members"]) {
			appendFindings(asMap(member))
		}
	}
	appendFindings(asMap(body["ask_lint"]))
	return warnings
}

func sampleAskRequest(sample map[string]any) map[string]any {
	payload := asMap(sample["preview"])
	return map[string]any{"event": map[string]any{"type": humanAttentionRequestedEventType, "summary": payload["title"],
		"refs": []string{}, "payload": payload, "provenance": map[string]any{"sources": []string{"event:cli.ask"}}}}
}
