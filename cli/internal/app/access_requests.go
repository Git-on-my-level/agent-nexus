package app

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

var accessRequestsSubcommandSpec = subcommandSpec{command: "auth access-requests", valid: []string{"request", "list", "approve", "deny", "summary"}, examples: []string{"anx auth access-requests request --grant asks.triage --reason 'Merge duplicate asks in the nightly sweep'", "anx auth access-requests request --grant asks.triage --grant asks.answer_under_ruling --reason 'Answer asks the standing rulings already cover'", "anx auth access-requests list", "anx auth access-requests approve <request-id>", "anx auth access-requests deny <request-id> --reason 'Use the release bot instead'"}}

// requestableGrants are the names `request --grant` accepts; auth-admin is
// the older spelling of access.admin.
var requestableGrants = []string{"access.admin", "asks.triage", "asks.answer_under_ruling", "auth-admin"}

func init() {
	for _, verb := range accessRequestsSubcommandSpec.valid {
		flags := []localHelperFlag{}
		switch verb {
		case "request":
			flags = []localHelperFlag{{Name: "--grant <name>", Description: "Grant to request; repeat for several: access.admin (Manage agent access), asks.triage (Triage and revise asks) or asks.answer_under_ruling (Answer asks under a ruling). auth-admin means access.admin."}, {Name: "--reason <text>", Description: "Why this agent needs the grants; a person reads it before deciding."}}
		case "deny":
			flags = []localHelperFlag{{Name: "--reason <text>", Description: "Optional. Why the request was denied; the requesting agent sees it."}}
		}
		summary := "Agents request their own named grants; only humans list or decide access. Retries while a request is pending return it unchanged; after a denial, an expiry (14 days) or a revoke the agent may ask again."
		if verb == "request" {
			summary += " Grants the agent already holds are dropped; asks.* grants are only for host agents and adapter names cannot ask for access.admin. A pending request returns `anx await access-request:<id>`. That command exits 0 when approved, 9 when denied and 12 when the request expired, and the decision wakes the requesting agent the same way an ask answer does."
		}
		localHelperTopics = append(localHelperTopics, localHelperTopic{Path: "auth access-requests " + verb, Summary: summary, Flags: flags, Examples: accessRequestsSubcommandSpec.examples})
	}
}

// Shared parsing makes usage errors win over host enrollment and token lookup.
func parseAccessRequestCommand(args []string) (name, method, path string, body any, err error) {
	name = "auth access-requests"
	if len(args) == 0 {
		err = accessRequestsSubcommandSpec.requiredError()
		return
	}
	verb := args[0]
	name += " " + verb
	switch verb {
	case "request":
		fs := newSilentFlagSet(name)
		var grants trackedStrings
		fs.Var(&grants, "grant", "Grant to request (repeatable)")
		reason := fs.String("reason", "", "Reason for requesting access")
		if e := fs.Parse(args[1:]); e != nil {
			err = errnorm.Usage("invalid_flags", e.Error())
			return
		}
		valid := len(grants.values) > 0 && len(grants.values) <= len(requestableGrants)
		for _, grant := range grants.values {
			valid = valid && slices.Contains(requestableGrants, grant)
		}
		if len(fs.Args()) != 0 || !valid || strings.TrimSpace(*reason) == "" || len([]rune(strings.TrimSpace(*reason))) > 4000 {
			err = errnorm.Usage("invalid_request", "request requires one or more --grant (access.admin, asks.triage or asks.answer_under_ruling) and a nonempty --reason of at most 4000 characters")
			return
		}
		method, path, body = "POST", "/auth/access-requests", map[string]any{"grants": grants.values, "reason": strings.TrimSpace(*reason)}
	case "list", "summary":
		if len(args) != 1 {
			err = errnorm.Usage("invalid_args", verb+" takes no arguments")
			return
		}
		method, path = "GET", "/auth/access-requests"
		if verb == "summary" {
			path = "/auth/access/summary"
		}
	case "approve":
		target, e := adminTarget(args[1:])
		if e != nil {
			err = e
			return
		}
		method, path = "POST", "/auth/access-requests/"+url.PathEscape(target)+"/"+verb
	case "deny":
		positional, rest := args[1:], []string{}
		for i, arg := range positional {
			if strings.HasPrefix(arg, "-") {
				positional, rest = args[1:1+i], args[1+i:]
				break
			}
		}
		target, e := adminTarget(positional)
		if e != nil {
			err = e
			return
		}
		fs := newSilentFlagSet(name)
		reason := fs.String("reason", "", "Why the request was denied")
		if e := fs.Parse(rest); e != nil || len(fs.Args()) != 0 || len([]rune(strings.TrimSpace(*reason))) > 4000 {
			err = errnorm.Usage("invalid_flags", "deny takes a request id and an optional --reason of at most 4000 characters")
			return
		}
		method, path = "POST", "/auth/access-requests/"+url.PathEscape(target)+"/"+verb
		if r := strings.TrimSpace(*reason); r != "" {
			body = map[string]any{"reason": r}
		}
	default:
		err = accessRequestsSubcommandSpec.unknownError(verb)
	}
	return
}

func (a *App) runAccessRequests(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, string, error) {
	name, method, path, body, err := parseAccessRequestCommand(args)
	if err != nil {
		return nil, name, err
	}
	result, err := a.invokeRawJSON(ctx, cfg, name, method, path, body)
	return result, name, err
}
