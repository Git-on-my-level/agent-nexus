package app

import (
	"context"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

const attentionHelp = `Dashboard activity

Usage: anx attention visits --scope-ref <doc|builtin:initiatives>
       anx attention changes --scope-ref <doc|builtin:initiatives>
`

type attentionCommand struct {
	name, id string
	body     map[string]any
	query    []queryParam
}

func parseAttentionCommand(args []string) (attentionCommand, error) {
	p := attentionCommand{name: "attention"}
	if len(args) == 0 {
		return p, errnorm.Usage("invalid_args", "run anx help attention")
	}
	verb := args[0]
	if verb != "visits" && verb != "changes" {
		return p, errnorm.Usage("unknown_subcommand", "unknown attention subcommand "+verb)
	}
	p.name, p.id = "attention "+verb, "attention."+verb
	fs := newSilentFlagSet(p.name)
	scope := fs.String("scope-ref", "", "Dashboard document ref or builtin:initiatives")
	if err := fs.Parse(args[1:]); err != nil {
		return p, errnorm.Usage("invalid_flags", err.Error())
	}
	if *scope == "" || fs.NArg() != 0 {
		return p, errnorm.Usage("invalid_args", "provide --scope-ref; run anx help attention")
	}
	if verb == "visits" {
		p.body = map[string]any{"scope_ref": *scope}
	} else {
		p.query = []queryParam{{name: "scope_ref", values: []string{*scope}}}
	}
	return p, nil
}

func (a *App) runAttentionCommand(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, string, error) {
	if len(args) == 0 || isHelpToken(args[0]) {
		return &commandResult{Text: attentionHelp}, "attention", nil
	}
	p, err := parseAttentionCommand(args)
	if err != nil {
		return nil, p.name, err
	}
	result, err := a.invokeTypedJSON(ctx, cfg, p.name, p.id, nil, p.query, p.body)
	return result, p.name, err
}
