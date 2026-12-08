package app

import (
	"context"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

var accessSubcommands = subcommandSpec{command: "access", valid: []string{"index"}}
var accessIndexSubcommands = subcommandSpec{
	command:  "access index",
	valid:    []string{"status"},
	examples: []string{"anx access index status"},
}

func parseAccessIndexArgs(args []string) (string, error) {
	if len(args) == 0 {
		return "access", accessSubcommands.requiredError()
	}
	if args[0] != "index" {
		return "access", accessSubcommands.unknownError(args[0])
	}
	if len(args) == 1 {
		return "access index", accessIndexSubcommands.requiredError()
	}
	name := "access index " + args[1]
	if args[1] != "status" {
		return name, accessIndexSubcommands.unknownError(args[1])
	}
	values := args[2:]
	if err := preflightFlagUsage(values, nil); err != nil {
		return name, err
	}
	if len(values) != 0 {
		return name, errnorm.Usage("invalid_args", "status takes no arguments")
	}
	return name, nil
}

func (a *App) runAccessIndex(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, string, error) {
	name, err := parseAccessIndexArgs(args)
	if err != nil {
		return nil, name, err
	}
	if cfg.AccessToken == "" {
		err := errnorm.New(errnorm.KindRemote, "auth_required", "a human bearer session is required")
		err.Hint = "Set ANX_ACCESS_TOKEN to a human bearer session and retry."
		return nil, name, err
	}
	result, err := a.invokeTypedJSON(ctx, cfg, name, "access.index.status", nil, nil, nil)
	return result, name, err
}
