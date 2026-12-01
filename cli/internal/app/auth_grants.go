package app

import (
	"context"
	"net/url"

	"agent-nexus-cli/internal/authcli"
	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

var authGrantsSubcommands = subcommandSpec{command: "auth grants", valid: []string{"list", "set"}}

func (a *App) runAuthGrants(ctx context.Context, cfg config.Resolved, args []string) (*commandResult, string, error) {
	const family = "auth grants"
	if len(args) == 0 || isHelpToken(args[0]) {
		return &commandResult{Text: "anx auth grants list [--limit <n>] [--cursor <cursor>]\nanx auth grants set <principal-id> [<grant> ...]\n"}, family, nil
	}
	if args[0] == "list" {
		res, err := a.runAuthPrincipalsList(ctx, authcli.New(cfg), args[1:])
		return res, family + " list", err
	}
	name := family + " set"
	if args[0] != "set" {
		return nil, family, authGrantsSubcommands.unknownError(args[0])
	}
	if len(args) < 2 {
		return nil, name, errnorm.Usage("invalid_args", "usage: anx auth grants set <principal-id> [<grant> ...]")
	}
	body := map[string]any{"grants": append([]string{}, args[2:]...)}
	if err := ensureGroupingRequestKey(body); err != nil {
		return nil, name, err
	}
	res, err := a.invokeRawJSON(ctx, cfg, name, "PUT", "/auth/principals/"+url.PathEscape(args[1])+"/grants", body)
	return res, name, err
}
