// Default bounds for list reads. Every list returns at most 20 rows unless the
// caller passes --limit or --all, and says so in the result when rows were
// left out. Lists the server pages keep its cursor; the others are cut here.

package app

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

const defaultListLimit = 20

// boundedList says where a list's rows are and which command flag limits them.
// An empty limitFlag means the endpoint has no paging, so the CLI cuts rows.
type boundedList struct {
	field     string
	limitFlag string
}

var boundedLists = map[string]boundedList{
	"actors list":            {"actors", "limit"},
	"auth audit list":        {"events", "limit"},
	"auth principals list":   {"principals", "limit"},
	"boards cards list":      {"cards", "limit"},
	"boards list":            {"boards", "limit"},
	"cards list":             {"cards", "limit"},
	"docs comments":          {"comments", "limit"},
	"docs list":              {"documents", "limit"},
	"docs search":            {"documents", "limit"},
	"runs list":              {"runs", "limit"},
	"threads list":           {"threads", "limit"},
	"topics list":            {"topics", "limit"},
	"work list":              {"work", "limit"},
	"work observations list": {"observations", "limit"},
	"work participants list": {"participants", "limit"},

	"cards messages":  {"events", "max-events"},
	"docs messages":   {"events", "max-events"},
	"events list":     {"events", "max-events"},
	"topics messages": {"events", "max-events"},

	"adapters list":         {field: "adapters"},
	"artifacts list":        {field: "artifacts"},
	"auth invites list":     {field: "invites"},
	"docs history":          {field: "revisions"},
	"host enrollments list": {field: "enrollments"},
	"host tokens list":      {field: "enrollment_tokens"},
	"notifications list":    {field: "items"},
	"series list":           {field: "series"},
}

// listRequest is the bound in force for one invocation. limit 0 means the CLI
// cuts nothing; followCursor reads every remaining server page.
type listRequest struct {
	boundedList
	limit        int
	followCursor bool
}

func matchBoundedList(args []string) (string, int, bool) {
	skip := 0
	if len(args) > 0 && args[0] == "debug" {
		skip = 1
	}
	for width := min(len(args)-skip, 3); width >= 2; width-- {
		words := append([]string(nil), args[skip:skip+width]...)
		if last := len(words) - 1; words[last] == "ls" && words[0] != "work" {
			words[last] = "list"
		}
		path := strings.Join(words, " ")
		if _, ok := boundedLists[path]; ok {
			return path, skip + width, true
		}
	}
	return "", 0, false
}

// applyListBounds rewrites --limit and --all into flags the command accepts and
// adds the default limit. It returns nil when the command is not a bounded list.
func applyListBounds(args []string) ([]string, *listRequest, error) {
	path, start, ok := matchBoundedList(args)
	if !ok {
		return args, nil, nil
	}
	list := boundedLists[path]
	specs := preflightFlagSpecs()[path]
	out := append([]string(nil), args[:start]...)
	limit, all, limited, terminated := defaultListLimit, false, false, false
	for i := start; i < len(args); i++ {
		token := args[i]
		if token == "--" {
			out, terminated = append(out, args[i:]...), true
			break
		}
		name, value, inline, isFlag := parseLongOptionToken(token)
		if isFlag && name == "all" {
			parsed, err := true, error(nil)
			if inline {
				parsed, err = strconvParseBool(value)
			}
			if err != nil {
				return nil, nil, errnorm.Usage("invalid_flags", fmt.Sprintf("invalid boolean value %q for --all", value))
			}
			all = parsed
			continue
		}
		if isFlag && (name == "limit" || name == list.limitFlag || name == "max" && list.limitFlag == "max-events") {
			if !inline {
				if i+1 >= len(args) {
					return nil, nil, errnorm.Usage("invalid_flags", "flag needs an argument: --"+name)
				}
				i++
				value = args[i]
			}
			limited = true
			if list.limitFlag != "" {
				// The command validates its own limit range.
				out = append(out, "--"+list.limitFlag, value)
				continue
			}
			parsed, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || parsed < 1 {
				return nil, nil, errnorm.Usage("invalid_flags", fmt.Sprintf("invalid value %q for --limit; use a positive integer or --all", value))
			}
			limit = parsed
			continue
		}
		out = append(out, token)
		if spec, known := specs[name]; isFlag && !inline && (!known || spec.kind != preflightFlagBool) && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			out = append(out, args[i])
		}
	}
	if all && limited {
		return nil, nil, errnorm.Usage("invalid_flags", "use either --limit or --all")
	}
	request := &listRequest{boundedList: list, limit: limit}
	switch {
	case all:
		request.limit = 0
		if list.limitFlag == "max-events" && !terminated {
			out = append(out, "--max-events", "0")
		}
	case list.limitFlag == "":
	case limited:
		request.limit = 0 // The command and server apply the explicit limit.
	case !terminated:
		out = append(out, "--"+list.limitFlag, strconv.Itoa(defaultListLimit))
	}
	request.followCursor = all && list.limitFlag == "limit"
	return out, request, nil
}

// finishList follows the cursor for --all, cuts rows past the limit and marks
// the result when rows were left out.
func (a *App) finishList(ctx context.Context, request *listRequest, command string, args []string, cfg config.Resolved, root map[string]any, result *commandResult) error {
	if request == nil || root == nil {
		return nil
	}
	rows, ok := listRows(root[request.field])
	if !ok {
		return nil
	}
	changed := false
	if request.followCursor {
		seen := map[string]bool{}
		for page := 0; page < cardListPageCap; page++ {
			cursor := anyString(root["next_cursor"])
			if cursor == "" || seen[cursor] {
				break
			}
			seen[cursor] = true
			_, next, err := a.runCommand(ctx, withoutCursor(args, cursor), cfg)
			if err != nil {
				return err
			}
			body, _ := sanitizeEnvelopeResult(flattenEnvelopeData(next.Data, false)).(map[string]any)
			more, _ := listRows(body[request.field])
			rows = append(rows, more...)
			delete(root, "next_cursor")
			delete(root, "has_more")
			if token := anyString(body["next_cursor"]); token != "" {
				root["next_cursor"] = token
			}
			changed = true
		}
	}
	total := len(rows)
	if request.limit > 0 && total > request.limit {
		if request.limitFlag == "max-events" {
			rows = rows[total-request.limit:] // Messages and events end with the newest.
		} else {
			rows = rows[:request.limit]
		}
		root["total"] = total
		// The server cursor points past rows cut here; following it would skip them.
		delete(root, "next_cursor")
		changed = true
	}
	root[request.field] = rows
	pageInfo := asMap(root["page_info"])
	matched := root["total_events"]
	truncated := total > len(rows) || anyString(root["next_cursor"]) != "" || anyString(pageInfo["next_cursor"]) != "" ||
		request.limit > 0 && len(rows) == request.limit && matched != nil && intValue(matched) > len(rows)
	if truncated {
		root["truncated"] = true
	}
	if changed && result.Text != "" {
		if request.field == "work" {
			result.Text = formatWorkCommandText("work list", root)
		} else {
			result.Text = formatCommandSummary(resolveMachineCommandIdentity(command).CommandID, root)
		}
	}
	if request.field == "cards" {
		result.Text = "" // The cards list line format covers these rows.
	}
	summarizeCardRows(root, request.field, cfg)
	if truncated && result.Text != "" {
		result.Text += fmt.Sprintf("\ntruncated shown=%d; use --limit or --all for more", len(rows))
	}
	return nil
}

func listRows(raw any) ([]any, bool) {
	switch rows := raw.(type) {
	case nil:
		return nil, false
	case []any:
		return rows, true
	}
	value := reflect.ValueOf(raw)
	if value.Kind() != reflect.Slice {
		return nil, false
	}
	out := make([]any, value.Len())
	for i := range out {
		out[i] = value.Index(i).Interface()
	}
	return out, true
}

// withoutCursor replaces any --cursor in args with the given one.
func withoutCursor(args []string, cursor string) []string {
	out := make([]string, 0, len(args)+2)
	for i := 0; i < len(args); i++ {
		if args[i] == "--cursor" {
			i++
			continue
		}
		if strings.HasPrefix(args[i], "--cursor=") {
			continue
		}
		out = append(out, args[i])
	}
	return append(out, "--cursor", cursor)
}

// cardSummaryFields are the row fields a card or work list returns by default;
// --verbose returns complete rows and `anx work get` reads one item.
var cardSummaryFields = []string{"ref", "title", "phase", "column_key", "owner", "assignee_refs", "priority", "due_at", "updated_at", "archived_at", "trashed_at"}

func summarizeCardRows(root map[string]any, field string, cfg config.Resolved) {
	if field != "work" && field != "cards" || cfg.Verbose || root["view"] == "compact" {
		return
	}
	rows, _ := listRows(root[field])
	summaries := make([]any, len(rows))
	for i, raw := range rows {
		card := asMap(raw)
		if nested := asMap(card["card"]); nested != nil {
			card = nested
		}
		if card == nil {
			summaries[i] = raw
			continue
		}
		summary := map[string]any{}
		for _, key := range cardSummaryFields {
			if value, present := card[key]; present {
				summary[key] = value
			}
		}
		if anyString(summary["ref"]) == "" {
			if handle := firstNonEmpty(anyString(card["handle"]), anyString(card["id"])); handle != "" {
				summary["ref"] = "card:" + strings.TrimPrefix(handle, "card:")
			}
		}
		// Work rows repeat the column as phase and the assignee as owner.
		if anyString(summary["phase"]) != "" {
			delete(summary, "column_key")
		}
		if anyString(summary["owner"]) != "" {
			delete(summary, "assignee_refs")
		}
		if freshness := asMap(card["freshness"]); freshness != nil {
			if status := anyString(freshness["status"]); status == "error" || status == "stale" {
				summary["freshness"] = status
			}
		}
		summaries[i] = summary
	}
	root[field] = summaries
	root["view"] = "summary"
}
