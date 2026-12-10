package app

import (
	"context"
	"slices"
	"strconv"

	"agent-nexus-cli/internal/config"
)

func (a *App) readBoundedCardMessages(ctx context.Context, cfg config.Resolved, threadID, actorID string, limit int, fullID, includeArchived, archivedOnly bool) (*commandResult, error) {
	var result *commandResult
	messages := []any{}
	cursor := ""
	for {
		query := []queryParam{}
		addSingleQuery(&query, "thread_id", threadID)
		addSingleQuery(&query, "type", "message_posted")
		addSingleQuery(&query, "actor_id", actorID)
		addSingleQuery(&query, "limit", strconv.Itoa(min(200, limit-len(messages))))
		addSingleQuery(&query, "cursor", cursor)
		page, err := a.invokeTypedJSON(ctx, cfg, "cards messages", "events.list", nil, query, nil)
		if err != nil {
			return nil, err
		}
		if result == nil {
			result = page
		}
		body := asMap(asMap(page.Data)["body"])
		rows := filterEventsByLifecycleState(asSlice(body["events"]), includeArchived, archivedOnly, false, false)
		messages = append(messages, rows...)
		next := anyString(asMap(body["page_info"])["next_cursor"])
		if len(messages) >= limit || next == "" || next == cursor {
			break
		}
		cursor = next
	}
	// /events pages run newest first. Card conversations display the selected
	// messages in chronological order.
	messages = messages[:min(limit, len(messages))]
	slices.Reverse(messages)
	data := asMap(result.Data)
	data["body"] = map[string]any{
		"thread_id":       threadID,
		"thread_ids":      []string{threadID},
		"events":          enrichEventsForList(messages),
		"full_id":         fullID,
		"returned_events": len(messages),
		"artifacts":       map[string]any{},
	}
	result.Data = data
	return result, nil
}
