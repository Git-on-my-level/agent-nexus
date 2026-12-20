package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
)

const cardListPageSize = "50"
const cardListPageCap = 200

// collectPagedCards reads a card collection one bounded page at a time and
// combines the inventory into one command result.
func (a *App) collectPagedCards(ctx context.Context, cfg config.Resolved, commandName, commandID string, pathParams map[string]string, query []queryParam) (*commandResult, error) {
	compact := url.Values(queryValuesFromParams(query)).Get("view") == "compact"
	query = withQueryValue(query, "limit", cardListPageSize)
	var first *commandResult
	var cards []any
	seen := map[string]struct{}{}
	resume := ""
	capped := false
	for page := 0; page < cardListPageCap; page++ {
		result, err := a.invokeTypedJSON(ctx, cfg, commandName, commandID, pathParams, query, nil)
		if err != nil {
			return result, err
		}
		body := commandResultBody(result)
		if compact && body["view"] != "compact" {
			return nil, errnorm.New(errnorm.KindRemote, "card_view_unsupported", "Core did not return the compact card view. Update Core to use `anx cards list --compact`.")
		}
		cards = append(cards, asSlice(body["cards"])...)
		cursor := strings.TrimSpace(anyString(body["next_cursor"]))
		if first == nil {
			first = result
		}
		if cursor == "" {
			resume = ""
			if page == 0 {
				if compact {
					delete(body, "next_cursor")
				}
				return result, nil
			}
			break
		}
		if _, dup := seen[cursor]; dup {
			resume = ""
			break
		}
		seen[cursor] = struct{}{}
		resume = cursor
		query = withQueryValue(query, "cursor", cursor)
		if page == cardListPageCap-1 {
			capped = true
		}
	}
	body := commandResultBody(first)
	if body == nil {
		return first, nil
	}
	body["cards"] = cards
	// Card list commands do not accept --cursor, so never emit next_cursor
	// (which would synthesize an unrunnable `--cursor` next_action). When the
	// page cap is reached with more pages remaining, surface list_truncated
	// and a warning instead of making the inventory look complete.
	delete(body, "next_cursor")
	if capped && resume != "" {
		body["list_truncated"] = true
		first.Warnings = append(first.Warnings, output.Warning{
			Code:    "list_truncated",
			Message: fmt.Sprintf("showing %d cards; reached the %d-page limit", len(cards), cardListPageCap),
		})
	}
	status := intValue(asMap(first.Data)["status_code"])
	first.Text = formatTypedCommandText(commandID, status, headerValues(asMap(first.Data)["headers"]), body, cfg.Verbose, cfg.Headers)
	return first, nil
}

func withQueryValue(query []queryParam, name, value string) []queryParam {
	out := append([]queryParam(nil), query...)
	for i := range out {
		if out[i].name == name {
			out[i].values = []string{value}
			return out
		}
	}
	return append(out, queryParam{name: name, values: []string{value}})
}
