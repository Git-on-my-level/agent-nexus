package app

import (
	"context"
	"fmt"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

type messageTarget struct {
	SubjectKind string
	SubjectID   string
	SubjectRef  string
	Title       string
	ThreadID    string
	BoardRef    string
	MessageKind string
}

func (a *App) parseTopicMessageInput(ctx context.Context, args []string, cfg config.Resolved, commandName string, replyToEventID string) (map[string]any, messageTarget, bool, error) {
	leadingTopicID, args := popLeadingPositional(args)
	fs := newSilentFlagSet(commandName)
	var threadIDFlag, bodyFlag, bodyFileFlag, summaryFlag, actorIDFlag trackedString
	var refFlags trackedStrings
	var dryRunFlag trackedBool
	fs.Var(&threadIDFlag, "thread", "Backing thread id to message")
	fs.Var(&threadIDFlag, "thread-id", "Backing thread id to message")
	fs.Var(&bodyFlag, "body", "Message body text")
	fs.Var(&bodyFileFlag, "body-file", "Load message body text from a local file")
	fs.Var(&summaryFlag, "summary", "Optional short event summary")
	fs.Var(&actorIDFlag, "actor-id", "Actor id; defaults from the resolved agent")
	fs.Var(&refFlags, "ref", "Additional typed ref to attach to the message, repeatable")
	fs.Var(&dryRunFlag, "dry-run", "Validate and render request without sending the mutation")
	if err := fs.Parse(args); err != nil {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_flags", err.Error())
	}
	positionals := fs.Args()
	topicID := strings.TrimSpace(leadingTopicID)
	if topicID == "" && len(positionals) > 0 {
		topicID = strings.TrimSpace(positionals[0])
		positionals = positionals[1:]
	}
	if len(positionals) > 0 {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_args", fmt.Sprintf("unexpected positional arguments for `anx %s`", commandName))
	}
	threadID := strings.TrimSpace(threadIDFlag.value)
	if topicID != "" && threadID != "" {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_request", fmt.Sprintf("provide only one of a topic positional or --thread for `anx %s`", commandName))
	}
	if topicID == "" && threadID == "" {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_request", fmt.Sprintf("topic id is required for `anx %s`; pass a positional topic ref or --thread", commandName))
	}
	if topicID != "" {
		if err := validateID(topicID, "topic id"); err != nil {
			return nil, messageTarget{}, false, err
		}
	} else if err := validateID(threadID, "thread id"); err != nil {
		return nil, messageTarget{}, false, err
	}
	message, err := a.readMessageText(bodyFlag.value, bodyFileFlag.value, commandName)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	var target messageTarget
	if threadID != "" {
		target = threadMessageTarget(threadID)
	} else {
		topic, err := a.fetchTopicBody(ctx, cfg, topicID)
		if err != nil {
			return nil, messageTarget{}, false, err
		}
		target, err = topicMessageTarget(topic, topicID)
		if err != nil {
			return nil, messageTarget{}, false, err
		}
	}
	body, err := buildMessagePostedBody(cfg, actorIDFlag.value, target, message, summaryFlag.value, refFlags.values, replyToEventID)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	return body, target, dryRunFlag.set && dryRunFlag.value, nil
}

func (a *App) parseTopicReplyInput(ctx context.Context, args []string, cfg config.Resolved, commandName string) (map[string]any, messageTarget, bool, error) {
	replyTo, filtered, err := extractReplyTarget(args, commandName)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	if err := validateID(replyTo, "message id"); err != nil {
		return nil, messageTarget{}, false, err
	}
	body, target, dryRun, err := a.parseTopicMessageInput(ctx, filtered, cfg, commandName, "")
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	applyReplyToMessageBody(body, replyTo)
	return body, target, dryRun, nil
}

func (a *App) parseDocMessageInput(ctx context.Context, args []string, cfg config.Resolved, commandName string, replyToEventID string) (map[string]any, messageTarget, bool, error) {
	leadingDocumentID, args := popLeadingPositional(args)
	fs := newSilentFlagSet(commandName)
	var bodyFlag, bodyFileFlag, summaryFlag, actorIDFlag trackedString
	var refFlags trackedStrings
	var dryRunFlag trackedBool
	fs.Var(&bodyFlag, "body", "Message body text")
	fs.Var(&bodyFileFlag, "body-file", "Load message body text from a local file")
	fs.Var(&summaryFlag, "summary", "Optional short event summary")
	fs.Var(&actorIDFlag, "actor-id", "Actor id; defaults from the resolved agent")
	fs.Var(&refFlags, "ref", "Additional typed ref to attach to the message, repeatable")
	fs.Var(&dryRunFlag, "dry-run", "Validate and render request without sending the mutation")
	if err := fs.Parse(args); err != nil {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_flags", err.Error())
	}
	positionals := fs.Args()
	documentID := strings.TrimSpace(leadingDocumentID)
	if documentID == "" && len(positionals) > 0 {
		documentID = strings.TrimSpace(positionals[0])
		positionals = positionals[1:]
	}
	if len(positionals) > 0 {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_args", fmt.Sprintf("unexpected positional arguments for `anx %s`", commandName))
	}
	if err := validateID(documentID, "document id"); err != nil {
		return nil, messageTarget{}, false, err
	}
	message, err := a.readMessageText(bodyFlag.value, bodyFileFlag.value, commandName)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	document, err := a.fetchDocumentBody(ctx, cfg, documentID)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	target, err := documentMessageTarget(document, documentID)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	body, err := buildMessagePostedBody(cfg, actorIDFlag.value, target, message, summaryFlag.value, refFlags.values, replyToEventID)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	return body, target, dryRunFlag.set && dryRunFlag.value, nil
}

func (a *App) parseDocReplyInput(ctx context.Context, args []string, cfg config.Resolved, commandName string) (map[string]any, messageTarget, bool, error) {
	replyTo, filtered, err := extractReplyTarget(args, commandName)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	if err := validateID(replyTo, "message id"); err != nil {
		return nil, messageTarget{}, false, err
	}
	body, target, dryRun, err := a.parseDocMessageInput(ctx, filtered, cfg, commandName, "")
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	applyReplyToMessageBody(body, replyTo)
	return body, target, dryRun, nil
}

func (a *App) parseCardMessageInput(ctx context.Context, args []string, cfg config.Resolved, commandName string, replyToEventID string) (map[string]any, map[string]any, bool, error) {
	leadingCardID, args := popLeadingPositional(args)
	fs := newSilentFlagSet(commandName)
	var bodyFlag, bodyFileFlag, summaryFlag, actorIDFlag, requestKeyFlag trackedString
	var refFlags trackedStrings
	var dryRunFlag trackedBool
	fs.Var(&bodyFlag, "body", "Message body text")
	fs.Var(&bodyFileFlag, "body-file", "Load message body text from a local file")
	fs.Var(&summaryFlag, "summary", "Optional short event summary")
	fs.Var(&actorIDFlag, "actor-id", "Actor id; defaults from the resolved agent")
	fs.Var(&requestKeyFlag, "request-key", "Reuse this key to safely retry the same message")
	fs.Var(&refFlags, "ref", "Additional typed ref to attach to the message, repeatable")
	fs.Var(&dryRunFlag, "dry-run", "Validate and render request without sending the mutation")
	if err := fs.Parse(args); err != nil {
		return nil, nil, false, errnorm.Usage("invalid_flags", err.Error())
	}
	positionals := fs.Args()
	cardID := strings.TrimSpace(leadingCardID)
	if cardID == "" && len(positionals) > 0 {
		cardID = strings.TrimSpace(positionals[0])
		positionals = positionals[1:]
	}
	if len(positionals) > 0 {
		return nil, nil, false, errnorm.Usage("invalid_args", fmt.Sprintf("unexpected positional arguments for `anx %s`", commandName))
	}
	if err := validateID(cardID, "card id"); err != nil {
		return nil, nil, false, err
	}
	message, err := a.readMessageText(bodyFlag.value, bodyFileFlag.value, commandName)
	if err != nil {
		return nil, nil, false, err
	}
	card, err := a.fetchCardBody(ctx, cfg, cardID)
	if err != nil {
		return nil, nil, false, err
	}
	target, err := cardMessageTarget(card, cardID)
	if err != nil {
		return nil, nil, false, err
	}
	body, err := buildMessagePostedBody(cfg, actorIDFlag.value, target, message, summaryFlag.value, refFlags.values, replyToEventID)
	if err != nil {
		return nil, nil, false, err
	}
	if key := strings.TrimSpace(requestKeyFlag.value); key != "" {
		body["request_key"] = key
	}
	return body, card, dryRunFlag.set && dryRunFlag.value, nil
}

func (a *App) parseCardReplyInput(ctx context.Context, args []string, cfg config.Resolved, commandName string) (map[string]any, map[string]any, bool, error) {
	replyTo, filtered, err := extractReplyTarget(args, commandName)
	if err != nil {
		return nil, nil, false, err
	}
	if err := validateID(replyTo, "message id"); err != nil {
		return nil, nil, false, err
	}
	body, card, dryRun, err := a.parseCardMessageInput(ctx, filtered, cfg, commandName, "")
	if err != nil {
		return nil, nil, false, err
	}
	applyReplyToMessageBody(body, replyTo)
	return body, card, dryRun, nil
}

func (a *App) parseThreadMessageInput(ctx context.Context, args []string, cfg config.Resolved, commandName string, replyToEventID string) (map[string]any, messageTarget, bool, error) {
	leadingThreadID, args := popLeadingPositional(args)
	fs := newSilentFlagSet(commandName)
	var threadIDFlag, bodyFlag, bodyFileFlag, summaryFlag, actorIDFlag trackedString
	var refFlags trackedStrings
	var dryRunFlag trackedBool
	fs.Var(&threadIDFlag, "thread", "Thread id to message")
	fs.Var(&threadIDFlag, "thread-id", "Thread id to message")
	fs.Var(&bodyFlag, "body", "Message body text")
	fs.Var(&bodyFileFlag, "body-file", "Load message body text from a local file")
	fs.Var(&summaryFlag, "summary", "Optional short event summary")
	fs.Var(&actorIDFlag, "actor-id", "Actor id; defaults from the resolved agent")
	fs.Var(&refFlags, "ref", "Additional typed ref to attach to the message, repeatable")
	fs.Var(&dryRunFlag, "dry-run", "Validate and render request without sending the mutation")
	if err := fs.Parse(args); err != nil {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_flags", err.Error())
	}
	positionals := fs.Args()
	threadID := firstNonEmpty(strings.TrimSpace(threadIDFlag.value), leadingThreadID)
	if threadID == "" && len(positionals) > 0 {
		threadID = strings.TrimSpace(positionals[0])
		positionals = positionals[1:]
	}
	if len(positionals) > 0 {
		return nil, messageTarget{}, false, errnorm.Usage("invalid_args", fmt.Sprintf("unexpected positional arguments for `anx %s`", commandName))
	}
	if err := validateID(threadID, "thread id"); err != nil {
		return nil, messageTarget{}, false, err
	}
	message, err := a.readMessageText(bodyFlag.value, bodyFileFlag.value, commandName)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	resolvedThreadID := threadID
	target := messageTarget{
		SubjectKind: "thread",
		SubjectID:   resolvedThreadID,
		SubjectRef:  "thread:" + resolvedThreadID,
		ThreadID:    resolvedThreadID,
	}
	body, err := buildMessagePostedBody(cfg, actorIDFlag.value, target, message, summaryFlag.value, refFlags.values, replyToEventID)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	return body, target, dryRunFlag.set && dryRunFlag.value, nil
}

func (a *App) parseThreadReplyInput(ctx context.Context, args []string, cfg config.Resolved, commandName string) (map[string]any, messageTarget, bool, error) {
	replyTo, filtered, err := extractReplyTarget(args, commandName)
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	if err := validateID(replyTo, "message id"); err != nil {
		return nil, messageTarget{}, false, err
	}
	body, target, dryRun, err := a.parseThreadMessageInput(ctx, filtered, cfg, commandName, "")
	if err != nil {
		return nil, messageTarget{}, false, err
	}
	applyReplyToMessageBody(body, replyTo)
	return body, target, dryRun, nil
}

func popLeadingPositional(args []string) (string, []string) {
	if len(args) == 0 {
		return "", args
	}
	first := strings.TrimSpace(args[0])
	if first == "" || strings.HasPrefix(first, "-") {
		return "", args
	}
	out := make([]string, 0, len(args)-1)
	out = append(out, args[1:]...)
	return first, out
}

func extractReplyTarget(args []string, commandName string) (string, []string, error) {
	replyTo := ""
	filtered := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		token := strings.TrimSpace(args[i])
		if token == "--to" {
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(strings.TrimSpace(args[i+1]), "-") {
				return "", nil, errnorm.Usage("invalid_flags", fmt.Sprintf("--to requires a value for `anx %s`", commandName))
			}
			if replyTo != "" {
				return "", nil, errnorm.Usage("invalid_flags", fmt.Sprintf("--to can only be supplied once for `anx %s`", commandName))
			}
			replyTo = strings.TrimSpace(args[i+1])
			i++
			continue
		}
		if strings.HasPrefix(token, "--to=") {
			if replyTo != "" {
				return "", nil, errnorm.Usage("invalid_flags", fmt.Sprintf("--to can only be supplied once for `anx %s`", commandName))
			}
			replyTo = strings.TrimSpace(strings.TrimPrefix(token, "--to="))
			continue
		}
		filtered = append(filtered, args[i])
	}
	return replyTo, filtered, nil
}

func buildMessagePostedBody(cfg config.Resolved, actorFlag string, target messageTarget, message string, summary string, extraRefs []string, replyToEventID string) (map[string]any, error) {
	actorID, err := resolveActorIDAlias(actorFlag, cfg)
	if err != nil {
		return nil, err
	}
	if actorID == "" {
		actorID = strings.TrimSpace(cfg.ActorID)
	}
	if actorID == "" {
		return nil, errnorm.Usage("invalid_request", "message commands require an actor_id; pass --actor-id or resolve a derived agent with actor_id")
	}
	refs := []string{target.SubjectRef, "thread:" + target.ThreadID}
	if target.BoardRef != "" {
		refs = append(refs, target.BoardRef)
	}
	refs = append(refs, normalizedStringsOrEmpty(extraRefs)...)
	payload := map[string]any{
		"kind":         firstNonEmpty(target.MessageKind, target.SubjectKind+"_message"),
		"text":         message,
		"subject_ref":  target.SubjectRef,
		"subject_kind": target.SubjectKind,
		"subject_id":   target.SubjectID,
	}
	if replyToEventID != "" {
		payload["reply_to_event_id"] = replyToEventID
		refs = append(refs, "event:"+replyToEventID)
	}
	event := map[string]any{
		"type":       "message_posted",
		"actor_id":   actorID,
		"thread_id":  target.ThreadID,
		"thread_ref": "thread:" + target.ThreadID,
		"refs":       uniqueStrings(refs),
		"summary":    firstNonEmpty(strings.TrimSpace(summary), truncatePreview(message)),
		"payload":    payload,
		"provenance": map[string]any{"sources": []any{"event:anx-cli"}},
	}
	return map[string]any{"actor_id": actorID, "event": event}, nil
}

func topicMessageTarget(topic map[string]any, fallbackTopicID string) (messageTarget, error) {
	topicID := firstNonEmpty(strings.TrimSpace(anyString(topic["id"])), strings.TrimSpace(fallbackTopicID))
	if topicID == "" {
		return messageTarget{}, errnorm.Usage("invalid_request", "topic response did not include topic id")
	}
	threadID := strings.TrimSpace(anyString(topic["thread_id"]))
	if threadID == "" {
		return messageTarget{}, errnorm.Usage("invalid_request", "topic response did not include thread_id for messages")
	}
	return messageTarget{
		SubjectKind: "topic",
		SubjectID:   topicID,
		SubjectRef:  "topic:" + topicID,
		Title:       strings.TrimSpace(anyString(topic["title"])),
		ThreadID:    threadID,
		MessageKind: "topic_message",
	}, nil
}

func documentMessageTarget(document map[string]any, fallbackDocumentID string) (messageTarget, error) {
	documentID := firstNonEmpty(strings.TrimSpace(anyString(document["id"])), strings.TrimSpace(fallbackDocumentID))
	if documentID == "" {
		return messageTarget{}, errnorm.Usage("invalid_request", "document response did not include document id")
	}
	threadID := strings.TrimSpace(anyString(document["thread_id"]))
	if threadID == "" {
		return messageTarget{}, errnorm.Usage("invalid_request", "document response did not include thread_id for messages")
	}
	return messageTarget{
		SubjectKind: "document",
		SubjectID:   documentID,
		SubjectRef:  "document:" + documentID,
		Title:       strings.TrimSpace(anyString(document["title"])),
		ThreadID:    threadID,
		MessageKind: "document_message",
	}, nil
}

func cardMessageTarget(card map[string]any, fallbackCardID string) (messageTarget, error) {
	cardID := firstNonEmpty(strings.TrimSpace(anyString(card["id"])), strings.TrimSpace(fallbackCardID))
	if cardID == "" {
		return messageTarget{}, errnorm.Usage("invalid_request", "card response did not include card id")
	}
	threadID := strings.TrimSpace(anyString(card["thread_id"]))
	if threadID == "" {
		return messageTarget{}, errnorm.Usage("invalid_request", "card response did not include thread_id for messages")
	}
	boardRef := strings.TrimSpace(anyString(card["board_ref"]))
	return messageTarget{
		SubjectKind: "card",
		SubjectID:   cardID,
		SubjectRef:  "card:" + cardID,
		Title:       strings.TrimSpace(anyString(card["title"])),
		ThreadID:    threadID,
		BoardRef:    boardRef,
	}, nil
}

func threadMessageTarget(threadID string) messageTarget {
	threadID = strings.TrimSpace(threadID)
	return messageTarget{
		SubjectKind: "thread",
		SubjectID:   threadID,
		SubjectRef:  "thread:" + threadID,
		ThreadID:    threadID,
		MessageKind: "thread_message",
	}
}

func applyReplyToMessageBody(body map[string]any, replyToEventID string) {
	event := asMap(body["event"])
	if event == nil {
		return
	}
	payload := asMap(event["payload"])
	if payload == nil {
		payload = map[string]any{}
		event["payload"] = payload
	}
	payload["reply_to_event_id"] = replyToEventID
	refs := stringList(event["refs"])
	refs = append(refs, "event:"+replyToEventID)
	event["refs"] = uniqueStrings(refs)
}

func (a *App) readMessageText(body string, bodyFile string, commandName string) (string, error) {
	body = strings.TrimSpace(body)
	bodyFile = strings.TrimSpace(bodyFile)
	sources := 0
	if body != "" {
		sources++
	}
	if bodyFile != "" {
		sources++
	}
	if sources > 1 {
		return "", errnorm.Usage("invalid_request", fmt.Sprintf("provide only one of --body or --body-file for `anx %s`", commandName))
	}
	if body != "" {
		return body, nil
	}
	if bodyFile != "" {
		content, err := a.readRawFile(bodyFile)
		if err != nil {
			return "", err
		}
		text := string(content)
		if strings.TrimSpace(text) == "" {
			return "", errnorm.Usage("invalid_request", fmt.Sprintf("message body file is empty for `anx %s`", commandName))
		}
		return text, nil
	}
	stdin, err := a.readStdinBody()
	if err != nil {
		return "", errnorm.Wrap(errnorm.KindLocal, "stdin_read_failed", "failed to read stdin", err)
	}
	if len(stdin) > 0 {
		return string(stdin), nil
	}
	return "", errnorm.Usage("invalid_request", fmt.Sprintf("message body is required for `anx %s`; use --body, --body-file, or pipe text on stdin", commandName))
}

func (a *App) readExplicitMessageText(body string, bodyFile string, commandName string) (string, error) {
	body = strings.TrimSpace(body)
	bodyFile = strings.TrimSpace(bodyFile)
	if body != "" && bodyFile != "" {
		return "", errnorm.Usage("invalid_request", fmt.Sprintf("provide only one of --body or --body-file for `anx %s`", commandName))
	}
	if body != "" {
		return body, nil
	}
	if bodyFile != "" {
		content, err := a.readRawFile(bodyFile)
		if err != nil {
			return "", err
		}
		text := string(content)
		if strings.TrimSpace(text) == "" {
			return "", errnorm.Usage("invalid_request", fmt.Sprintf("message body file is empty for `anx %s`", commandName))
		}
		return text, nil
	}
	return "", errnorm.Usage("invalid_request", fmt.Sprintf("message body is required for `anx %s`; use --body or --body-file", commandName))
}
