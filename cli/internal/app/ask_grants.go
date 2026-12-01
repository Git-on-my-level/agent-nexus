package app

import (
	"context"
	"net/url"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

func parseAskGrant(verb string, args []string) (string, map[string]any, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", nil, errnorm.Usage("invalid_args", "provide an ask ref")
	}
	fs := newSilentFlagSet("ask " + verb)
	fields := map[string]*trackedString{}
	names := []string{"topic", "priority", "note"}
	if verb == "resolve" {
		names = []string{"under", "answer"}
	}
	for _, name := range names {
		fields[name] = &trackedString{}
		fs.Var(fields[name], name, name)
	}
	if err := fs.Parse(args[1:]); err != nil {
		return "", nil, errnorm.Usage("invalid_flags", err.Error())
	}
	body := map[string]any{}
	for _, name := range names {
		if fields[name].set {
			body[name] = fields[name].value
		}
	}
	if fs.NArg() != 0 || len(body) == 0 || (verb == "resolve" && (!strings.HasPrefix(anyString(body["under"]), "ruling:") || anyString(body["answer"]) == "")) {
		return "", nil, errnorm.Usage("invalid_args", "invalid flags for ask "+verb)
	}
	return args[0], body, nil
}

func (a *App) runAskGrant(ctx context.Context, cfg config.Resolved, verb string, args []string) (*commandResult, error) {
	ref, body, err := parseAskGrant(verb, args)
	if err != nil {
		return nil, err
	}
	return a.invokeRawJSON(ctx, cfg, "ask "+verb, "POST", "/asks/"+url.PathEscape(ref)+"/"+verb, body)
}
