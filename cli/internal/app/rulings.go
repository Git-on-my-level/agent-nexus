package app

import (
	"context"
	"fmt"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

func rulingsUsage() string {
	return "usage: anx rulings list|show|pull|check|propose|import|withdraw|confirm|test (see anx rulings --help)"
}

type rulingsArgs struct {
	verb, ref, surfaces, file    string
	includeRevoked, strictLegacy bool
	dryRun                       bool
	paths, ids                   []string
	decision, mode               string
	supersededBy, reason         string
	maxEntries                   int
	proposal                     rulingProposalArgs
}

func parseRulingsArgs(args []string) (rulingsArgs, error) {
	var parsed rulingsArgs
	if len(args) == 0 {
		return parsed, errnorm.Usage("invalid_args", rulingsUsage())
	}
	parsed.verb = args[0]
	fs := newSilentFlagSet("rulings " + parsed.verb)
	input := args[1:]
	switch parsed.verb {
	case "list":
		fs.BoolVar(&parsed.includeRevoked, "include-revoked", false, "Include inactive and proposed rulings")
	case "show", "pull":
	case "test":
		if len(input) == 0 {
			return parsed, errnorm.Usage("invalid_args", "usage: anx rulings test <id> --ask-file ask.md")
		}
		parsed.ref = strings.TrimPrefix(input[0], "ruling:")
		input = input[1:]
		fs.StringVar(&parsed.file, "ask-file", "", "Ask Markdown file")
	case "check":
		fs.StringVar(&parsed.surfaces, "surfaces", "", "Enforcement surface globs")
		fs.BoolVar(&parsed.strictLegacy, "strict-legacy", false, "Fail bare active legacy citations")
		// The check accepts flags before or after explicit paths.
		var options []string
		for i := 0; i < len(input); i++ {
			token := input[i]
			if token == "--" {
				parsed.paths = append(parsed.paths, input[i+1:]...)
				break
			}
			if strings.HasPrefix(token, "-") {
				options = append(options, token)
				if token == "--surfaces" || token == "-surfaces" {
					if i+1 < len(input) {
						i++
						options = append(options, input[i])
					}
				}
			} else {
				parsed.paths = append(parsed.paths, token)
			}
		}
		input = options
	case "propose":
		parsed.proposal.bind(fs)
	case "withdraw", "confirm":
		if parsed.verb == "confirm" {
			fs.StringVar(&parsed.mode, "mode", "", "shadow or live")
		}
		fs.StringVar(&parsed.decision, "decision", "", "event:<ask-id> of an ask listing the rulings' content digests that the human answered Confirm all")
		if parsed.verb == "withdraw" {
			fs.StringVar(&parsed.supersededBy, "superseded-by", "", "Active ruling that replaces these proposals")
			fs.StringVar(&parsed.reason, "reason", "", "Why the proposals are withdrawn")
		}
		// Accept --decision before or after the ruling IDs.
		var options []string
		for i := 0; i < len(input); i++ {
			token := input[i]
			switch {
			case token == "--":
				parsed.ids = append(parsed.ids, input[i+1:]...)
				i = len(input)
			case strings.HasPrefix(token, "-"):
				options = append(options, token)
				if (token == "--decision" || token == "-decision" || token == "--mode" || token == "-mode" || token == "--superseded-by" || token == "-superseded-by" || token == "--reason" || token == "-reason") && i+1 < len(input) {
					i++
					options = append(options, input[i])
				}
			default:
				parsed.ids = append(parsed.ids, token)
			}
		}
		input = options
	case "import":
		fs.StringVar(&parsed.file, "file", "", "Generated rulings index")
		fs.IntVar(&parsed.maxEntries, "max-entries", defaultRulingImportMax, "Maximum index entries to submit")
		fs.BoolVar(&parsed.dryRun, "dry-run", false, "Validate and preview the import and its one confirmation ask without submitting proposals")
		fs.StringVar(&parsed.decision, "decision", "", "event:<ask-id> of the answered ask that lists every content digest from --dry-run")
	default:
		return parsed, errnorm.Usage("unknown_subcommand", rulingsUsage())
	}
	if err := fs.Parse(input); err != nil {
		return parsed, errnorm.Usage("invalid_flags", err.Error())
	}
	if parsed.verb == "withdraw" || parsed.verb == "confirm" {
		if parsed.verb == "withdraw" && parsed.decision != "" {
			return parsed, errnorm.Usage("invalid_flags", "withdraw takes no --decision")
		}
		if len(parsed.ids) == 0 {
			return parsed, errnorm.Usage("invalid_args", "usage: anx rulings "+parsed.verb+" R-YYYYMMDD-NN...")
		}
		seen := map[string]bool{}
		for _, id := range parsed.ids {
			if !validRulingDateID(id) || seen[id] {
				return parsed, errnorm.Usage("invalid_ruling_id", "pass distinct R-YYYYMMDD-NN ruling IDs")
			}
			seen[id] = true
		}
		if parsed.mode != "" && parsed.mode != "shadow" && parsed.mode != "live" {
			return parsed, errnorm.Usage("invalid_flags", "--mode must be shadow or live")
		}
		if parsed.verb == "confirm" && (parsed.decision != "" || parsed.mode == "") && !strings.HasPrefix(parsed.decision, "event:") {
			return parsed, errnorm.Usage("invalid_flags", "--decision event:<ask-id> is required: file one anx ask listing each ruling's content_digest with proposals Confirm all and Hold, and pass it once the human answers")
		}
		return parsed, nil
	}
	switch {
	case parsed.verb == "test" && (!validRulingDateID(parsed.ref) || parsed.file == ""):
		return parsed, errnorm.Usage("invalid_args", "usage: anx rulings test <id> --ask-file ask.md")
	case parsed.verb == "show" && fs.NArg() == 1:
		parsed.ref = fs.Arg(0)
	case parsed.verb == "show" || fs.NArg() != 0:
		return parsed, errnorm.Usage("invalid_args", rulingsUsage())
	case parsed.verb == "import" && parsed.file == "":
		return parsed, errnorm.Usage("invalid_args", "usage: anx rulings import --file index.json")
	case parsed.verb == "import" && parsed.decision != "" && (parsed.dryRun || !strings.HasPrefix(parsed.decision, "event:")):
		return parsed, errnorm.Usage("invalid_flags", "--decision takes event:<ask-id> and cannot be combined with --dry-run")
	case parsed.verb == "import" && parsed.file != "" && !parsed.dryRun && parsed.decision == "":
		return parsed, errnorm.Usage("invalid_flags", rulingImportDecisionRequired)
	case parsed.verb == "import" && parsed.maxEntries <= 0:
		return parsed, errnorm.Usage("invalid_flags", "--max-entries must be positive")
	case parsed.verb == "propose":
		return parsed, parsed.proposal.validate()
	}
	return parsed, nil
}

func rulingsCommandName(args []string) string {
	if len(args) > 0 {
		return "rulings " + args[0]
	}
	return "rulings"
}

func (a *App) runRulings(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	p, err := parseRulingsArgs(args)
	if err != nil {
		return nil, err
	}
	switch p.verb {
	case "propose":
		return a.proposeRuling(ctx, cfg, p.proposal)
	case "import":
		return a.importRulings(ctx, cfg, p.file, p.maxEntries, p.dryRun, p.decision)
	case "withdraw":
		return a.withdrawRulings(ctx, cfg, p.ids, p.supersededBy, p.reason)
	case "confirm":
		return a.confirmRulings(ctx, cfg, p.ids, p.decision, p.mode)
	case "test":
		sample, err := a.askSample(ctx, cfg, p.file)
		if err != nil {
			return nil, err
		}
		return a.invokeRawJSON(ctx, cfg, "rulings test", "POST", "/rulings/"+p.ref+"/matcher/test", sampleAskRequest(sample))
	}
	snapshot, err := a.collectRulings(ctx, cfg, p.verb == "pull", p.verb == "list" || p.verb == "show")
	if err != nil {
		if p.verb == "check" {
			return nil, errnorm.Usage("rulings_index_unavailable", err.Error())
		}
		return nil, err
	}
	switch p.verb {
	case "pull":
		if snapshot.projections[0]["source_revision"] == rulingRevisionLegacy {
			return nil, errnorm.Usage("rulings_index_unavailable", "the selected workspace does not serve an operating ruling projection to pull")
		}
		return &commandResult{Data: map[string]any{"rulings": len(snapshot.rows), "projections": snapshot.projections}, Warnings: snapshot.warnings}, nil
	case "check":
		for _, projection := range snapshot.projections {
			if projection["source_revision"] == rulingRevisionLegacy {
				return nil, errnorm.Usage("rulings_index_unavailable", "no operating ruling projection for "+anyString(projection["workspace_url"]))
			}
		}
		return a.checkRulings(ctx, cfg, p, snapshot)
	case "show":
		ref := strings.TrimPrefix(p.ref, "ruling:")
		if homes := snapshot.collisions[ref]; len(homes) > 0 {
			return nil, errnorm.New(errnorm.KindRemote, "conflict", rulingNameCollisionWarning(ref, homes).Message)
		}
		ruling := snapshot.names[ref]
		if ruling == nil {
			return nil, errnorm.New(errnorm.KindRemote, "ruling_not_found", "ruling not found: "+p.ref)
		}
		return a.rulingsOutput(cfg, map[string]any{"ruling": ruling}, []string{formatRuling(ruling, true)}, snapshot), nil
	default:
		rows := []map[string]any{}
		lines := []string{}
		for _, ruling := range snapshot.rows {
			if !p.includeRevoked && ruling["active"] != true {
				continue
			}
			rows = append(rows, ruling)
			lines = append(lines, formatRuling(ruling, false))
		}
		if len(lines) == 0 {
			lines = append(lines, "no active standing rulings")
		}
		// Keep the original list response path for scripts that read
		// data.body.rulings. A combined projection has no single header set.
		data := map[string]any{"rulings": rows, "status_code": 200, "headers": map[string]string{}, "body": map[string]any{"rulings": rows}}
		return a.rulingsOutput(cfg, data, lines, snapshot), nil
	}
}

func (a *App) rulingsOutput(cfg config.Resolved, data any, lines []string, snapshot rulingCollection) *commandResult {
	if cfg.JSON {
		return &commandResult{Data: data, Warnings: snapshot.warnings}
	}
	a.writeOutput(a.Stdout, strings.Join(lines, "\n")+"\n")
	for _, warning := range snapshot.warnings {
		fmt.Fprintf(a.Stderr, "warning code=%s %s\n", warning.Code, warning.Message)
	}
	return &commandResult{RawWritten: true}
}

func formatRuling(ruling map[string]any, detail bool) string {
	if anyString(ruling["kind"]) == "operating" {
		line := fmt.Sprintf("%s  %q · %s · %s/%s", anyString(ruling["ruling_id"]), anyString(ruling["question"]), anyString(ruling["status"]), anyString(ruling["scope"]), anyString(ruling["topic"]))
		if next := anyString(ruling["superseded_by"]); next != "" {
			line += " → " + next
		}
		if m := asMap(ruling["matcher"]); m != nil {
			line += fmt.Sprintf(" · matcher %s/%s", anyString(m["mode"]), anyString(m["effect"]))
			if detail {
				p := asMap(ruling["preview"])
				line += fmt.Sprintf("\nHistory preview: %d of %d matched, %d open", intValue(p["matched"]), intValue(p["scanned"]), intValue(p["open_now"]))
			}
		}
		if detail {
			line += "\n" + anyString(ruling["body"]) + "\nSource quote: " + anyString(ruling["source_quote"])
			if source := anyString(ruling["source"]); source != "" {
				line += "\nSource: " + source
			}
		}
		return line
	}
	line := fmt.Sprintf("%s  %q", anyString(ruling["ref"]), anyString(ruling["question"]))
	if anyString(ruling["kind"]) == "not_a_decision" {
		line += fmt.Sprintf(" → not a decision when %s asks: use anx tell", firstNonEmpty(anyString(ruling["requester"]), "this requester"))
	} else {
		line += fmt.Sprintf(" → %q · applies whoever asks", anyString(ruling["answer"]))
	}
	line += fmt.Sprintf(" · used %d×", intValue(ruling["uses"]))
	if ruling["active"] == false {
		line += " · revoked"
	}
	return line
}
