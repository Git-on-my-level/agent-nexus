package app

import (
	"context"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	contractenums "agent-nexus-contracts-go-client/enums"
)

var accessSubcommands = subcommandSpec{command: "access", valid: []string{"index"}}
var accessIndexSubcommands = subcommandSpec{
	command: "access index",
	valid:   []string{"status", "set-mode"},
	examples: []string{
		"anx access index status",
		"anx access index set-mode compare",
	},
}

func init() {
	localHelperTopics = append(localHelperTopics, localHelperTopic{
		Path: "access index set-mode", Summary: "Set the mode with a human bearer session in ANX_ACCESS_TOKEN.",
		Examples: []string{"anx access index set-mode <off|compare|on>"},
	})
}

func parseAccessIndexArgs(args []string) (name, mode string, err error) {
	if len(args) == 0 {
		return "access", "", accessSubcommands.requiredError()
	}
	if args[0] != "index" {
		return "access", "", accessSubcommands.unknownError(args[0])
	}
	if len(args) == 1 {
		return "access index", "", accessIndexSubcommands.requiredError()
	}
	name = "access index " + args[1]
	values := args[2:]
	switch args[1] {
	case "status":
		if err := preflightFlagUsage(values, nil); err != nil {
			return name, "", err
		}
		if len(values) != 0 {
			return name, "", errnorm.Usage("invalid_args", "status takes no arguments")
		}
	case "set-mode":
		if err := preflightFlagUsage(values, nil); err != nil {
			return name, "", err
		}
		if len(values) != 1 || !contractenums.IsPrivateAccessMode(values[0]) {
			return name, "", errnorm.Usage("invalid_args", "provide exactly one mode: "+strings.Join(contractenums.PrivateAccessModeValues, ", "))
		}
		mode = values[0]
	default:
		return name, "", accessIndexSubcommands.unknownError(args[1])
	}
	return name, mode, nil
}

func (a *App) runAccessIndex(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, string, error) {
	name, mode, err := parseAccessIndexArgs(args)
	if err != nil {
		return nil, name, err
	}
	if cfg.AccessToken == "" {
		err := errnorm.New(errnorm.KindRemote, "auth_required", "a human bearer session is required")
		err.Hint = "Set ANX_ACCESS_TOKEN to a human bearer session and retry."
		return nil, name, err
	}
	commandID := "access.index.status"
	var body any
	if mode != "" {
		commandID = "access.index.set-mode"
		body = map[string]string{"mode": mode}
	}
	result, err := a.invokeTypedJSON(ctx, cfg, name, commandID, nil, nil, body)
	return result, name, err
}
