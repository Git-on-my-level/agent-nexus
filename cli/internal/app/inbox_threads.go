// Threaded inbox commands: anx thread, anx reply, anx inbox (thread list),
// and anx inbox settings. They call the inbox HTTP routes directly and keep
// the older ask inbox (anx inbox list --status) on its own path.

package app

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

func stripThreadRef(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) >= len("thread:") && strings.EqualFold(raw[:len("thread:")], "thread:") {
		return strings.TrimSpace(raw[len("thread:"):])
	}
	return raw
}

const inboxReplyFlags = "(--ask | --update | --resolve)"
const inboxReplyHint = "agent replies require exactly one of --ask (need input), --update (progress), or --resolve (done)"
const inboxReplyGuidance = `The human can read your reply. Keep it brief and address them as "you".
Choose exactly one flag:
  --ask      Say what you need from the human. Returns to Inbox, unread.
  --update   Share progress or an FYI. Stays in Waiting, read. You keep the turn.
  --resolve  Finish the conversation. Moves to Done.
Put instructions for other agents on the owning card (anx note) or issue, never in this thread.
`

func agentReplyUsage(ref string) string {
	return "anx reply " + ref + ` "<message>" ` + inboxReplyFlags
}

func inboxThreadHelp(topic string) (string, bool) {
	switch topic {
	case "thread":
		return "anx thread <thread-ref>: read one inbox thread — subject, mailbox, turn, linked initiative, participants, and the chronological message, proposal, decision, and system timeline. Accepts an Inbox URL, thread:<handle>, event:<id> or a bare id (read_only).\n", true
	case "reply":
		return agentReplyUsage("<thread-ref>") + ` [--to <actor>] (remote_coordination_write)
Accepts an Inbox URL, ref or bare id. --to does not make a reply private.
A human reply passes the turn to the agent (waiting_on_agent).
Human messages with --ask, --update or --resolve are rejected.
Either sender can close without a message using anx reply <thread-ref> --resolve.

For agents:
` + inboxReplyGuidance, true
	case "inbox settings":
		return "anx inbox settings [--default-recipient <actor|none>]: read or set the workspace default Inbox recipient. none clears it.\n", true
	case "inbox threads":
		return "anx inbox [--mailbox inbox|waiting|snoozed|done] [--q <query>]: list inbox threads (default mailbox inbox). anx inbox list --mailbox <mailbox> is the same list. anx inbox list --status open|answered|all still lists your own asks.\n", true
	default:
		return "", false
	}
}

func preferInboxThreadText(command string) bool {
	switch command {
	case "thread", "reply", "inbox threads", "inbox settings", "inbox settings set":
		return true
	default:
		return false
	}
}

func inboxThreadListInvocation(args []string) bool {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return true
	}
	if inboxSubcommandSpec.normalize(args[0]) != "list" {
		return false
	}
	for _, arg := range args[1:] {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if name == "mailbox" || name == "q" {
			return true
		}
	}
	return false
}

func inboxThreadListArgs(args []string) []string {
	if len(args) > 0 && inboxSubcommandSpec.normalize(args[0]) == "list" {
		return args[1:]
	}
	return args
}

func inboxTarget(raw string) (resourceLocator, error) {
	raw = strings.TrimSpace(raw)
	if !strings.ContainsAny(raw, ":/") {
		return resourceLocator{}.inboxThread(raw)
	}
	loc, err := ParseANXLink(raw)
	if err != nil {
		return resourceLocator{}, err
	}
	switch loc.Kind {
	case "thread", "event", "inbox_thread":
	case "ruling", "inbox":
		loc.ID = loc.Ref
	default:
		return resourceLocator{}, errnorm.Usage("invalid_request", "expected an Inbox thread URL, thread ref or event ref")
	}
	return loc, nil
}

func parseInboxThreadShowArgs(args []string) (resourceLocator, error) {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return resourceLocator{}, errnorm.Usage("invalid_args", "usage: anx thread <thread-ref>")
	}
	return inboxTarget(args[0])
}

func parseInboxReplyArgs(args []string) (target resourceLocator, message string, to string, disposition string, err error) {
	leading, flagArgs := splitLeadingPositionals(args)
	fs := newSilentFlagSet("reply")
	var toFlag trackedString
	fs.Var(&toFlag, "to", "Actor id to wake")
	for _, name := range []string{"ask", "update", "resolve"} {
		fs.BoolFunc(name, "Agent reply disposition", func(value string) error {
			if value != "true" || disposition != "" {
				return fmt.Errorf("%s", inboxReplyHint)
			}
			disposition = name
			return nil
		})
	}
	if err = fs.Parse(flagArgs); err != nil {
		return resourceLocator{}, "", "", "", errnorm.Usage("invalid_flags", err.Error())
	}
	pos := append(append([]string{}, leading...), fs.Args()...)
	if len(pos) == 0 || len(pos) > 2 {
		return resourceLocator{}, "", "", "", errnorm.Usage("invalid_args", "usage: "+agentReplyUsage("<thread-ref>")+" [--to <actor>]")
	}
	target, err = inboxTarget(pos[0])
	if err != nil {
		return resourceLocator{}, "", "", "", err
	}
	if len(pos) == 2 {
		message = pos[1]
	}
	if strings.TrimSpace(message) == "" && disposition != "resolve" {
		return resourceLocator{}, "", "", "", errnorm.Usage("invalid_request", "a message is required unless --resolve is set")
	}
	if strings.TrimSpace(message) == "" && strings.TrimSpace(toFlag.value) != "" {
		return resourceLocator{}, "", "", "", errnorm.Usage("invalid_flags", "--to applies to a reply; omit it when resolving without a message")
	}
	return target, message, strings.TrimSpace(toFlag.value), disposition, nil
}

type inboxThreadListFlags struct {
	mailbox string
	query   string
}

func parseInboxThreadListArgs(args []string) (inboxThreadListFlags, error) {
	fs := newSilentFlagSet("inbox")
	var mailbox trackedString
	var query trackedString
	fs.Var(&mailbox, "mailbox", "inbox, waiting, snoozed, or done")
	fs.Var(&query, "q", "Search threads")
	if err := fs.Parse(args); err != nil {
		return inboxThreadListFlags{}, errnorm.Usage("invalid_flags", err.Error())
	}
	if len(fs.Args()) > 0 {
		return inboxThreadListFlags{}, errnorm.Usage("invalid_args", "usage: anx inbox [--mailbox inbox|waiting|snoozed|done] [--q <query>]")
	}
	value := strings.ToLower(strings.TrimSpace(mailbox.value))
	if value == "" {
		value = "inbox"
	}
	switch value {
	case "inbox", "waiting", "snoozed", "done":
	default:
		return inboxThreadListFlags{}, errnorm.Usage("invalid_request", "--mailbox must be one of: inbox, waiting, snoozed, done")
	}
	return inboxThreadListFlags{mailbox: value, query: strings.TrimSpace(query.value)}, nil
}

func parseInboxSettingsArgs(args []string) (set bool, recipient string, clear bool, err error) {
	fs := newSilentFlagSet("inbox settings")
	var recipientFlag trackedString
	fs.Var(&recipientFlag, "default-recipient", "Actor id, or none to clear")
	if err = fs.Parse(args); err != nil {
		return false, "", false, errnorm.Usage("invalid_flags", err.Error())
	}
	if len(fs.Args()) > 0 {
		return false, "", false, errnorm.Usage("invalid_args", "usage: anx inbox settings [--default-recipient <actor|none>]")
	}
	if !recipientFlag.set {
		return false, "", false, nil
	}
	value := strings.TrimSpace(recipientFlag.value)
	if value == "" || strings.EqualFold(value, "none") {
		return true, "", true, nil
	}
	return true, value, false, nil
}

func (a *App) runInboxThreadShow(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	target, err := parseInboxThreadShowArgs(args)
	if err != nil {
		return nil, err
	}
	result, err := a.invokeRawJSON(ctx, cfg, "thread", "GET", "/inbox/threads/"+url.PathEscape(target.ID), nil)
	if err != nil {
		return nil, err
	}
	result.InboxThread = true
	result.Text = formatInboxThreadDetail(commandResultBody(result))
	return result, nil
}

func (a *App) runInboxThreadReply(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	target, message, to, disposition, err := parseInboxReplyArgs(args)
	if err != nil {
		return nil, err
	}
	// An explicit bearer without an agent name can be a human session.
	// Core checks the authenticated principal for every reply.
	if disposition == "" && (cfg.As != "" || cfg.AccessToken == "") {
		return nil, errnorm.Usage("invalid_flags", inboxReplyHint)
	}
	path := "/inbox/threads/" + url.PathEscape(target.ID)
	var body map[string]any
	if strings.TrimSpace(message) == "" {
		path += "/resolve"
		body = map[string]any{}
	} else {
		path += "/reply"
		body = map[string]any{"body": message}
		if disposition != "" {
			body["disposition"] = disposition
		}
		if to != "" {
			body["to_actor_id"] = to
		}
	}
	result, err := a.invokeRawJSON(ctx, cfg, "reply", "POST", path, body)
	if err != nil {
		return nil, err
	}
	result.Text = formatInboxThreadDetail(commandResultBody(result))
	return result, nil
}

func (a *App) runInboxThreadList(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	flags, err := parseInboxThreadListArgs(args)
	if err != nil {
		return nil, err
	}
	query := url.Values{}
	query.Set("mailbox", flags.mailbox)
	if flags.query != "" {
		query.Set("q", flags.query)
	}
	result, err := a.invokeRawJSON(ctx, cfg, "inbox threads", "GET", "/inbox/threads?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	result.Text = formatInboxThreadList(commandResultBody(result))
	return result, nil
}

func (a *App) runInboxSettings(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, string, error) {
	set, recipient, clear, err := parseInboxSettingsArgs(args)
	if err != nil {
		return nil, "inbox settings", err
	}
	name := "inbox settings"
	method := "GET"
	var body any
	if set {
		name = "inbox settings set"
		method = "PUT"
		if clear {
			body = map[string]any{"default_recipient_actor_id": nil}
		} else {
			body = map[string]any{"default_recipient_actor_id": recipient}
		}
	}
	result, err := a.invokeRawJSON(ctx, cfg, name, method, "/inbox/settings", body)
	if err != nil {
		return nil, name, err
	}
	result.Text = formatInboxSettings(commandResultBody(result))
	return result, name, nil
}

func formatInboxThreadDetail(body map[string]any) string {
	thread := asMap(body["thread"])
	if len(thread) == 0 {
		thread = body
	}
	var b strings.Builder
	ref := firstNonEmpty(anyString(thread["ref"]), threadRefLine(inboxScalar(thread["thread_id"])))
	fmt.Fprintf(&b, "thread ref=%s subject=%s mailbox=%s turn=%s\n", ref, strconv.Quote(anyString(thread["subject"])), inboxScalar(thread["mailbox"]), inboxScalar(thread["turn"]))
	if summary := anyString(body["summary_text"]); summary != "" {
		fmt.Fprintf(&b, "summary %s\n", strconv.Quote(summary))
	}
	subject := asMap(body["context"])
	if len(subject) == 0 {
		subject = asMap(thread["subject_item"])
	}
	if len(subject) > 0 {
		fmt.Fprintf(&b, "initiative ref=%s title=%s state=%s\n", inboxScalar(subject["ref"]), strconv.Quote(anyString(subject["title"])), inboxScalar(subject["state"]))
	}
	for _, raw := range asSlice(body["participants"]) {
		if line := formatInboxActorLine("participant", raw); line != "" {
			b.WriteString(line + "\n")
		}
	}
	if owner := formatInboxActorLine("owner", thread["owner_agent"]); owner != "" {
		b.WriteString(owner + "\n")
	}
	for _, raw := range asSlice(body["entries"]) {
		b.WriteString(formatInboxTimelineEntry(asMap(raw)))
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatInboxThreadList(body map[string]any) string {
	var b strings.Builder
	counts := asMap(body["counts"])
	if len(counts) > 0 {
		fmt.Fprintf(&b, "counts inbox=%s waiting=%s snoozed=%s done=%s\n", inboxScalar(counts["inbox"]), inboxScalar(counts["waiting"]), inboxScalar(counts["snoozed"]), inboxScalar(counts["done"]))
	}
	if recipient := anyString(body["default_recipient_actor_id"]); recipient != "" {
		fmt.Fprintf(&b, "default_recipient %s\n", recipient)
	}
	for _, raw := range asSlice(body["threads"]) {
		thread := asMap(raw)
		ref := firstNonEmpty(anyString(thread["ref"]), threadRefLine(inboxScalar(thread["thread_id"])))
		fmt.Fprintf(&b, "thread ref=%s subject=%s mailbox=%s turn=%s unread=%s preview=%s\n", ref, strconv.Quote(anyString(thread["subject"])), inboxScalar(thread["mailbox"]), inboxScalar(thread["turn"]), inboxScalar(thread["unread"]), strconv.Quote(anyString(thread["last_preview"])))
	}
	if b.Len() == 0 {
		return "threads 0"
	}
	return strings.TrimRight(b.String(), "\n")
}

func formatInboxSettings(body map[string]any) string {
	recipient := anyString(body["default_recipient_actor_id"])
	if recipient == "" {
		recipient = "none"
	}
	line := "inbox_settings default_recipient=" + recipient
	if updated := anyString(body["updated_at"]); updated != "" {
		line += " updated_at=" + updated
	}
	return line
}

func formatInboxTimelineEntry(entry map[string]any) string {
	if len(entry) == 0 {
		return ""
	}
	kind := anyString(entry["kind"])
	when := inboxScalar(entry["created_at"])
	actor := formatInboxActorLine("actor", entry["actor"])
	var b strings.Builder
	switch kind {
	case "message":
		fmt.Fprintf(&b, "timeline kind=message at=%s\n", when)
		if actor != "" {
			b.WriteString(actor + "\n")
		}
		if text := anyString(entry["body"]); text != "" {
			b.WriteString(indentInboxText(text))
		}
	case "proposal":
		fmt.Fprintf(&b, "timeline kind=proposal at=%s title=%s status=%s\n", when, strconv.Quote(anyString(entry["title"])), inboxScalar(entry["status"]))
		if actor != "" {
			b.WriteString(actor + "\n")
		}
		if text := anyString(entry["situation"]); text != "" {
			b.WriteString("situation " + strconv.Quote(text) + "\n")
		}
		if rec := asMap(entry["recommendation"]); len(rec) > 0 {
			fmt.Fprintf(&b, "recommendation action=%s why=%s\n", strconv.Quote(anyString(rec["action"])), strconv.Quote(anyString(rec["why"])))
		}
	case "decision":
		fmt.Fprintf(&b, "timeline kind=decision at=%s outcome=%s chosen=%s\n", when, inboxScalar(entry["outcome"]), strconv.Quote(anyString(entry["chosen_text"])))
		if actor != "" {
			b.WriteString(actor + "\n")
		}
	case "system":
		fmt.Fprintf(&b, "timeline kind=system at=%s subtype=%s text=%s\n", when, inboxScalar(entry["subtype"]), strconv.Quote(anyString(entry["text"])))
	default:
		fmt.Fprintf(&b, "timeline kind=%s at=%s\n", kind, when)
	}
	return b.String()
}

func formatInboxActorLine(prefix string, raw any) string {
	actor := asMap(raw)
	if len(actor) == 0 {
		if text := inboxScalar(raw); text != "" {
			return prefix + " " + text
		}
		return ""
	}
	return fmt.Sprintf("%s id=%s display=%s kind=%s host=%s", prefix, inboxScalar(actor["id"]), strconv.Quote(anyString(actor["display"])), inboxScalar(actor["kind"]), inboxScalar(actor["host"]))
}

func indentInboxText(text string) string {
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	return b.String()
}

func threadRefLine(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(id), "thread:") {
		return id
	}
	return "thread:" + id
}

func inboxScalar(raw any) string {
	switch value := raw.(type) {
	case string:
		return strings.TrimSpace(value)
	case bool:
		return strconv.FormatBool(value)
	case float64:
		if value == float64(int64(value)) {
			return strconv.FormatInt(int64(value), 10)
		}
		return strconv.FormatFloat(value, 'f', -1, 64)
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}
