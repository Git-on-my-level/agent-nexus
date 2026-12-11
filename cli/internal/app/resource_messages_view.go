package app

import (
	"context"
	"strconv"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

// Message read commands (messages listings) and message result formatting.

func (a *App) runCardMessagesCommand(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	leadingCardID, args := popLeadingPositional(args)
	fs := newSilentFlagSet("cards messages")
	var actorIDFlag trackedString
	var maxEventsFlag trackedInt
	var mineFlag, fullIDFlag trackedBool
	var includeArchived, archivedOnly, includeTrashed, trashedOnly bool
	fs.Var(&actorIDFlag, "actor-id", "Filter to one actor id")
	fs.Var(&mineFlag, "mine", "Filter to messages authored by resolved agent actor_id")
	fs.Var(&fullIDFlag, "full-id", "(debug/admin) Render full event ids in default text output")
	fs.Var(&maxEventsFlag, "max-events", "Return at most N most-recent matching messages (0 means unlimited)")
	fs.BoolVar(&includeArchived, "include-archived", false, "Include archived events")
	fs.BoolVar(&archivedOnly, "archived-only", false, "Show only archived events")
	fs.BoolVar(&includeTrashed, "include-trashed", false, "Include trashed events")
	fs.BoolVar(&trashedOnly, "trashed-only", false, "Show only trashed events")
	if err := fs.Parse(args); err != nil {
		return nil, errnorm.Usage("invalid_flags", err.Error())
	}
	if err := validateLifecycleFilterFlags(includeArchived, archivedOnly, includeTrashed, trashedOnly); err != nil {
		return nil, err
	}
	positionals := fs.Args()
	cardID := strings.TrimSpace(leadingCardID)
	if cardID == "" && len(positionals) > 0 {
		cardID = strings.TrimSpace(positionals[0])
		positionals = positionals[1:]
	}
	if len(positionals) > 0 {
		return nil, errnorm.Usage("invalid_args", "unexpected positional arguments for `anx cards messages`")
	}
	if err := validateID(cardID, "card id"); err != nil {
		return nil, err
	}
	card, err := a.fetchCardBody(ctx, cfg, cardID)
	if err != nil {
		return nil, err
	}
	target, err := cardMessageTarget(card, cardID)
	if err != nil {
		return nil, err
	}
	eventArgs := []string{"--thread-id", target.ThreadID, "--type", "message_posted"}
	if strings.TrimSpace(actorIDFlag.value) != "" {
		eventArgs = append(eventArgs, "--actor-id", strings.TrimSpace(actorIDFlag.value))
	}
	if mineFlag.set && mineFlag.value {
		eventArgs = append(eventArgs, "--mine")
	}
	if fullIDFlag.set && fullIDFlag.value {
		eventArgs = append(eventArgs, "--full-id")
	}
	if maxEventsFlag.set {
		eventArgs = append(eventArgs, "--max-events", strconv.Itoa(maxEventsFlag.value))
	}
	if includeArchived {
		eventArgs = append(eventArgs, "--include-archived")
	}
	if archivedOnly {
		eventArgs = append(eventArgs, "--archived-only")
	}
	if includeTrashed {
		eventArgs = append(eventArgs, "--include-trashed")
	}
	if trashedOnly {
		eventArgs = append(eventArgs, "--trashed-only")
	}
	var result *commandResult
	if maxEventsFlag.value > 0 && !includeTrashed && !trashedOnly {
		actor := strings.TrimSpace(actorIDFlag.value)
		if mineFlag.value {
			if actor != "" && actor != "me" {
				return nil, errnorm.Usage("invalid_request", "--mine cannot be combined with --actor-id unless --actor-id=me")
			}
			actor = "me"
		}
		actorID, resolveErr := resolveActorIDAlias(actor, cfg)
		if resolveErr != nil {
			return nil, resolveErr
		}
		result, err = a.readBoundedCardMessages(ctx, cfg, target.ThreadID, actorID, maxEventsFlag.value, fullIDFlag.value, includeArchived, archivedOnly)
	} else {
		result, err = a.runEventsListCommand(ctx, eventArgs, cfg)
	}
	if err != nil {
		return nil, err
	}
	data := asMap(result.Data)
	body := asMap(data["body"])
	body["card_id"] = target.SubjectID
	body["card_title"] = target.Title
	body["thread_id"] = target.ThreadID
	data["body"] = body
	result.Data = data
	result.Text = formatTypedCommandText("cards.messages", intValue(data["status_code"]), headerValues(data["headers"]), body, cfg.Verbose, cfg.Headers)
	return result, nil
}

func (a *App) runTopicMessagesCommand(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	leadingTopicID, args := popLeadingPositional(args)
	fs := newSilentFlagSet("topics messages")
	var actorIDFlag trackedString
	var maxEventsFlag trackedInt
	var mineFlag, fullIDFlag trackedBool
	var includeArchived, archivedOnly, includeTrashed, trashedOnly bool
	fs.Var(&actorIDFlag, "actor-id", "Filter to one actor id")
	fs.Var(&mineFlag, "mine", "Filter to messages authored by resolved agent actor_id")
	fs.Var(&fullIDFlag, "full-id", "(debug/admin) Render full event ids in default text output")
	fs.Var(&maxEventsFlag, "max-events", "Return at most N most-recent matching messages (0 means unlimited)")
	fs.BoolVar(&includeArchived, "include-archived", false, "Include archived events")
	fs.BoolVar(&archivedOnly, "archived-only", false, "Show only archived events")
	fs.BoolVar(&includeTrashed, "include-trashed", false, "Include trashed events")
	fs.BoolVar(&trashedOnly, "trashed-only", false, "Show only trashed events")
	if err := fs.Parse(args); err != nil {
		return nil, errnorm.Usage("invalid_flags", err.Error())
	}
	if err := validateLifecycleFilterFlags(includeArchived, archivedOnly, includeTrashed, trashedOnly); err != nil {
		return nil, err
	}
	positionals := fs.Args()
	topicID := strings.TrimSpace(leadingTopicID)
	if topicID == "" && len(positionals) > 0 {
		topicID = strings.TrimSpace(positionals[0])
		positionals = positionals[1:]
	}
	if len(positionals) > 0 {
		return nil, errnorm.Usage("invalid_args", "unexpected positional arguments for `anx topics messages`")
	}
	if err := validateID(topicID, "topic id"); err != nil {
		return nil, err
	}
	topic, err := a.fetchTopicBody(ctx, cfg, topicID)
	if err != nil {
		return nil, err
	}
	target, err := topicMessageTarget(topic, topicID)
	if err != nil {
		return nil, err
	}
	return a.runTargetMessagesCommand(ctx, cfg, target, "topics.messages", "Topic", actorIDFlag.value, mineFlag, fullIDFlag, maxEventsFlag, includeArchived, archivedOnly, includeTrashed, trashedOnly)
}

func (a *App) runDocMessagesCommand(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	leadingDocumentID, args := popLeadingPositional(args)
	fs := newSilentFlagSet("docs messages")
	var actorIDFlag trackedString
	var maxEventsFlag trackedInt
	var mineFlag, fullIDFlag trackedBool
	var includeArchived, archivedOnly, includeTrashed, trashedOnly bool
	fs.Var(&actorIDFlag, "actor-id", "Filter to one actor id")
	fs.Var(&mineFlag, "mine", "Filter to messages authored by resolved agent actor_id")
	fs.Var(&fullIDFlag, "full-id", "(debug/admin) Render full event ids in default text output")
	fs.Var(&maxEventsFlag, "max-events", "Return at most N most-recent matching messages (0 means unlimited)")
	fs.BoolVar(&includeArchived, "include-archived", false, "Include archived events")
	fs.BoolVar(&archivedOnly, "archived-only", false, "Show only archived events")
	fs.BoolVar(&includeTrashed, "include-trashed", false, "Include trashed events")
	fs.BoolVar(&trashedOnly, "trashed-only", false, "Show only trashed events")
	if err := fs.Parse(args); err != nil {
		return nil, errnorm.Usage("invalid_flags", err.Error())
	}
	if err := validateLifecycleFilterFlags(includeArchived, archivedOnly, includeTrashed, trashedOnly); err != nil {
		return nil, err
	}
	positionals := fs.Args()
	documentID := strings.TrimSpace(leadingDocumentID)
	if documentID == "" && len(positionals) > 0 {
		documentID = strings.TrimSpace(positionals[0])
		positionals = positionals[1:]
	}
	if len(positionals) > 0 {
		return nil, errnorm.Usage("invalid_args", "unexpected positional arguments for `anx docs messages`")
	}
	if err := validateID(documentID, "document id"); err != nil {
		return nil, err
	}
	document, err := a.fetchDocumentBody(ctx, cfg, documentID)
	if err != nil {
		return nil, err
	}
	target, err := documentMessageTarget(document, documentID)
	if err != nil {
		return nil, err
	}
	return a.runTargetMessagesCommand(ctx, cfg, target, "docs.messages", "Document", actorIDFlag.value, mineFlag, fullIDFlag, maxEventsFlag, includeArchived, archivedOnly, includeTrashed, trashedOnly)
}

func (a *App) runTargetMessagesCommand(ctx context.Context, cfg config.Resolved, target messageTarget, commandID string, subjectLabel string, actorID string, mineFlag trackedBool, fullIDFlag trackedBool, maxEventsFlag trackedInt, includeArchived bool, archivedOnly bool, includeTrashed bool, trashedOnly bool) (*commandResult, error) {
	eventArgs := []string{"--thread-id", target.ThreadID, "--type", "message_posted"}
	if strings.TrimSpace(actorID) != "" {
		eventArgs = append(eventArgs, "--actor-id", strings.TrimSpace(actorID))
	}
	if mineFlag.set && mineFlag.value {
		eventArgs = append(eventArgs, "--mine")
	}
	if fullIDFlag.set && fullIDFlag.value {
		eventArgs = append(eventArgs, "--full-id")
	}
	if maxEventsFlag.set {
		eventArgs = append(eventArgs, "--max-events", strconv.Itoa(maxEventsFlag.value))
	}
	if includeArchived {
		eventArgs = append(eventArgs, "--include-archived")
	}
	if archivedOnly {
		eventArgs = append(eventArgs, "--archived-only")
	}
	if includeTrashed {
		eventArgs = append(eventArgs, "--include-trashed")
	}
	if trashedOnly {
		eventArgs = append(eventArgs, "--trashed-only")
	}
	result, err := a.runEventsListCommand(ctx, eventArgs, cfg)
	if err != nil {
		return nil, err
	}
	data := asMap(result.Data)
	body := asMap(data["body"])
	body["events"] = filterMessageEventsBySubjectRef(asSlice(body["events"]), target.SubjectRef)
	body["returned_events"] = len(asSlice(body["events"]))
	body["subject_kind"] = target.SubjectKind
	body["subject_id"] = target.SubjectID
	body["subject_title"] = target.Title
	body["thread_id"] = target.ThreadID
	data["body"] = body
	result.Data = data
	result.Text = formatTypedCommandText(commandID, intValue(data["status_code"]), headerValues(data["headers"]), body, cfg.Verbose, cfg.Headers)
	return result, nil
}

func filterMessageEventsBySubjectRef(events []any, subjectRef string) []any {
	subjectRef = strings.TrimSpace(subjectRef)
	if subjectRef == "" {
		return events
	}
	out := make([]any, 0, len(events))
	for _, raw := range events {
		event := asMap(raw)
		if event == nil {
			continue
		}
		refs := stringList(event["refs"])
		if stringSliceContains(refs, subjectRef) {
			out = append(out, raw)
			continue
		}
		payload := asMap(event["payload"])
		if strings.TrimSpace(anyString(payload["subject_ref"])) == subjectRef {
			out = append(out, raw)
		}
	}
	return out
}

func stringSliceContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func (a *App) decorateMessageWriteResult(result *commandResult, callErr error, cfg config.Resolved, commandID string, card map[string]any) *commandResult {
	if result == nil || callErr != nil {
		return result
	}
	data := asMap(result.Data)
	body := asMap(data["body"])
	event := extractNestedMap(body, "event")
	target, targetErr := cardMessageTarget(card, strings.TrimSpace(anyString(card["id"])))
	if targetErr == nil {
		body["card_id"] = target.SubjectID
		body["card_title"] = target.Title
		body["thread_id"] = target.ThreadID
		body["refs"] = stringList(event["refs"])
	}
	data["body"] = body
	result.Data = data
	result.Text = formatTypedCommandText(commandID, intValue(data["status_code"]), headerValues(data["headers"]), body, cfg.Verbose, cfg.Headers)
	return result
}

func decorateThreadMessageWriteResult(result *commandResult, callErr error, cfg config.Resolved, commandID string, target messageTarget) *commandResult {
	if result == nil || callErr != nil {
		return result
	}
	data := asMap(result.Data)
	body := asMap(data["body"])
	event := extractNestedMap(body, "event")
	if target.SubjectKind != "" && target.SubjectKind != "thread" {
		body["subject_kind"] = target.SubjectKind
		body["subject_id"] = target.SubjectID
		body["subject_title"] = target.Title
	}
	body["thread_id"] = target.ThreadID
	body["refs"] = stringList(event["refs"])
	data["body"] = body
	result.Data = data
	result.Text = formatTypedCommandText(commandID, intValue(data["status_code"]), headerValues(data["headers"]), body, cfg.Verbose, cfg.Headers)
	return result
}

func messageWriteText(body any, subjectLabel string) string {
	root := asMap(body)
	event := extractNestedMap(root, "event")
	lines := []string{"Message posted."}
	switch subjectLabel {
	case "Card":
		title := strings.TrimSpace(anyString(root["card_title"]))
		cardID := strings.TrimSpace(anyString(root["card_id"]))
		if title != "" && cardID != "" {
			lines = append(lines, "Card: "+title+" ("+cardID+")")
		} else if cardID != "" {
			lines = append(lines, "Card: "+cardID)
		}
	case "Topic", "Document":
		title := strings.TrimSpace(anyString(root["subject_title"]))
		id := strings.TrimSpace(anyString(root["subject_id"]))
		if title != "" && id != "" {
			lines = append(lines, subjectLabel+": "+title+" ("+id+")")
		} else if id != "" {
			lines = append(lines, subjectLabel+": "+id)
		}
	case "Thread":
		if threadID := strings.TrimSpace(anyString(root["thread_id"])); threadID != "" {
			lines = append(lines, "Thread: "+threadID)
		}
	}
	if subjectLabel == "Card" || subjectLabel == "Topic" || subjectLabel == "Document" {
		if threadID := strings.TrimSpace(anyString(root["thread_id"])); threadID != "" {
			lines = append(lines, "Thread: "+threadID)
		}
	}
	if eventID := strings.TrimSpace(anyString(event["id"])); eventID != "" {
		lines = append(lines, "Event: "+eventID)
	}
	return strings.Join(lines, "\n")
}

func formatTopicMessages(body any) string {
	return formatSubjectMessages(body, "Topic")
}

func formatDocMessages(body any) string {
	return formatSubjectMessages(body, "Document")
}

func formatSubjectMessages(body any, label string) string {
	root := asMap(body)
	lines := []string{label + " messages"}
	title := strings.TrimSpace(anyString(root["subject_title"]))
	id := strings.TrimSpace(anyString(root["subject_id"]))
	if title != "" && id != "" {
		lines = append(lines, label+": "+title+" ("+id+")")
	} else if id != "" {
		lines = append(lines, label+": "+id)
	}
	lines = appendScalar(lines, "thread_id", root, "thread_id")
	lines = appendScalar(lines, "total_events", root, "total_events")
	lines = appendScalar(lines, "returned_events", root, "returned_events")
	lines = appendEventListSection(lines, "messages", asSlice(root["events"]), asBool(root["full_id"]))
	return strings.Join(lines, "\n")
}

func formatCardsMessages(body any) string {
	root := asMap(body)
	lines := []string{"Card messages"}
	title := strings.TrimSpace(anyString(root["card_title"]))
	cardID := strings.TrimSpace(anyString(root["card_id"]))
	if title != "" && cardID != "" {
		lines = append(lines, "Card: "+title+" ("+cardID+")")
	} else if cardID != "" {
		lines = append(lines, "Card: "+cardID)
	}
	lines = appendScalar(lines, "thread_id", root, "thread_id")
	lines = appendScalar(lines, "total_events", root, "total_events")
	lines = appendScalar(lines, "returned_events", root, "returned_events")
	lines = appendEventListSection(lines, "messages", asSlice(root["events"]), asBool(root["full_id"]))
	return strings.Join(lines, "\n")
}
