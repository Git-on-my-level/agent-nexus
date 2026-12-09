package app

import (
	"context"
	"net/url"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

// wakeWebhookCommand is the parsed `anx wake webhook set|list|remove`. One
// strict parser serves the usage preflight and the runtime.
type wakeWebhookCommand struct {
	verb, url, label, id string
}

const (
	wakeWebhookUsage        = "use anx wake webhook set <https-url> [--label <text>] | list | remove <id>"
	wakeWebhookDefaultLabel = "wake webhook"
)

func parseWakeCommand(args []string) (wakeWebhookCommand, error) {
	p := wakeWebhookCommand{}
	if len(args) == 0 || isHelpToken(args[0]) {
		return p, errnorm.Usage("invalid_flags", wakeWebhookUsage)
	}
	if args[0] != "webhook" {
		return p, errnorm.Usage("unknown_subcommand", "unknown wake subcommand "+args[0]+"; "+wakeWebhookUsage)
	}
	args = args[1:]
	if len(args) == 0 || isHelpToken(args[0]) {
		return p, errnorm.Usage("invalid_flags", wakeWebhookUsage)
	}
	p.verb = args[0]
	usage := func(message string) (wakeWebhookCommand, error) {
		return p, errnorm.Usage("invalid_flags", message+"; "+wakeWebhookUsage)
	}
	switch p.verb {
	case "set", "list", "remove":
	default:
		return p, errnorm.Usage("unknown_subcommand", "unknown wake webhook subcommand "+p.verb+"; "+wakeWebhookUsage)
	}
	positional := []string{}
	labelSet := false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			positional = append(positional, arg)
			continue
		}
		key, value, equals := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if key != "label" || p.verb != "set" {
			return usage("unknown flag --" + key + " for wake webhook " + p.verb)
		}
		if labelSet {
			return usage("duplicate flag --label")
		}
		if !equals {
			if i+1 >= len(args) {
				return usage("missing value for --label")
			}
			i++
			value = args[i]
		}
		labelSet = true
		p.label = value
	}
	switch p.verb {
	case "set":
		if len(positional) != 1 {
			return usage("wake webhook set requires one <https-url>")
		}
		p.url = strings.TrimSpace(positional[0])
		if u, err := url.Parse(p.url); err != nil || u.Scheme != "https" || u.Host == "" {
			return usage("wake webhook set requires an https:// URL")
		}
		if !labelSet {
			p.label = wakeWebhookDefaultLabel
		}
		if strings.TrimSpace(p.label) == "" || len(p.label) > 120 {
			return usage("--label must contain 1 to 120 bytes")
		}
	case "list":
		if len(positional) != 0 {
			return usage("wake webhook list takes no arguments")
		}
	case "remove":
		if len(positional) != 1 || strings.TrimSpace(positional[0]) == "" {
			return usage("wake webhook remove requires one <id>")
		}
		p.id = strings.TrimSpace(positional[0])
	}
	return p, nil
}

func (a *App) runWakeCommand(ctx context.Context, args []string, cfg config.Resolved) (string, *commandResult, error) {
	p, err := parseWakeCommand(args)
	name := strings.TrimSpace("wake webhook " + p.verb)
	if err != nil {
		return name, nil, err
	}
	switch p.verb {
	case "set":
		// The response carries the signing secret exactly once.
		result, err := a.invokeRawJSON(ctx, cfg, name, "POST", "/agent-inbox/subscriptions", map[string]any{"kind": "webhook", "label": p.label, "url": p.url})
		return name, result, err
	case "list":
		result, err := a.invokeRawJSON(ctx, cfg, name, "GET", "/agent-inbox/subscriptions", nil)
		return name, result, err
	default:
		result, err := a.invokeRawJSON(ctx, cfg, name, "DELETE", "/agent-inbox/subscriptions/"+url.PathEscape(p.id), nil)
		return name, result, err
	}
}
