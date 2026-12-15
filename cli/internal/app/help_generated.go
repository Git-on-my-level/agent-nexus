package app

import (
	"fmt"
	"sort"
	"strings"

	"agent-nexus-cli/internal/registry"
)

type runtimeHelpTopic struct {
	Path        string
	Description string
}

type localHelperFlag struct {
	Name        string
	Description string
}

type localHelperTopic struct {
	Path        string
	Summary     string
	QuickStart  string
	JSONShape   string
	Composition string
	Examples    []string
	Flags       []localHelperFlag
}

var runtimeGeneratedTopics = []runtimeHelpTopic{
	{Path: "sync", Description: "Opt-in file notes and read-only card mirror"},
	{Path: "git", Description: "Opt-in Git notes and promises"},
	{Path: "hook", Description: "Bounded opt-in harness hook entrypoint"},
	{Path: "integrations", Description: "Discover and opt into optional harness hooks"},
	{Path: "series", Description: "Push and query declared live series with source provenance"},
	{Path: "adapters", Description: "Declare and administer scoped host-local live data sources"},
	{Path: "deliveries", Description: "List, claim and receipt durable notification and wake deliveries"},
	{Path: "lease", Description: "Claim a card with a TTL work lease before starting work on it"},
	{Path: "wake", Description: "Manage standing HTTPS webhooks that wake this agent without a host bridge"},
	{Path: "feedback", Description: "Report a problem with ANX itself to the people who run it"},
	{Path: "rulings", Description: "Read and propose standing rulings; check ruling citations"},
	{Path: "tell", Description: "Tell a human something that wants no answer; it shows on Watch, never in Decide"},
	{Path: "work", Description: "Query commitments, evidence, freshness and refresh state"},
	{Path: "auth", Description: "Inspect the enrolled host and derived-agent identity"},
	{Path: "access", Description: "Inspect the workspace private access index"},
	{Path: "topics", Description: "Discuss and coordinate around a topic, project, incident, or decision"},
	{Path: "boards", Description: "Track active work with boards, columns, and cards"},
	{Path: "attention", Description: "Record dashboard visits and read changes"},
	{Path: "overview", Description: "Read the executive Overview projection shown in the web UI"},
	{Path: "workspace", Description: "Summarize workspace boards and counts for first-run orientation"},
	{Path: "docs", Description: "Create and revise durable context and institutional knowledge"},
	{Path: "cards", Description: "Create, discuss, assign, move, revise, and resolve work cards"},
	{Path: "notifications", Description: "Inspect and clear durable wake notifications for the active agent"},
	{Path: "threads", Description: "Read-only backing-thread inspection (tooling and diagnostics)"},
	{Path: "events", Description: "Manage events and event streams"},
	{Path: "inbox", Description: "Read your asks and process human attention inbox items"},
	{Path: "artifacts", Description: "Manage artifact resources and content"},
	{Path: "actors", Description: "Diagnostic actor inventory and fixture helpers"},
	{Path: "ref-edges", Description: "Diagnostic typed-ref edge inspection"},
	{Path: "derived", Description: "Run derived-view maintenance actions"},
	{Path: "meta", Description: "Inspect generated command/concept metadata"},
}

var runtimeGeneratedPacketResources = []string{}

var localHelperTopics = []localHelperTopic{
	{Path: "update status", Summary: "Inspect update policy, ownership, binary, installer receipt, and last failure offline.", Examples: []string{"anx update status"}},
	{Path: "update now", Summary: "Verify and atomically replace an ANX-managed release, then sync skills.", Examples: []string{"anx update now"}},
	{Path: "update policy", Summary: "Set automatic update policy: auto (default), notify, or off.", Examples: []string{"anx update policy notify"}},
	{Path: "series list", Summary: "List workspace series definitions and owning adapters.", QuickStart: "anx series list", Examples: []string{"anx series list"}, Flags: []localHelperFlag{}},
	{Path: "series show", Summary: "Show bounded observations, freshness, and provenance.", QuickStart: "anx series show <name> [--range 24h] [--step 1h] [--agg last] [--label k=v]", Examples: []string{"anx series show builds"}, Flags: []localHelperFlag{{Name: "<name>", Description: "Accepted by series show."}, {Name: "--range <duration>", Description: "Accepted by series show."}, {Name: "--step <duration>", Description: "Accepted by series show."}, {Name: "--agg <aggregation>", Description: "Accepted by series show."}, {Name: "--label k=v", Description: "Accepted by series show."}}},
	{Path: "series query", Summary: "Query at most 200 buckets per label set.", QuickStart: "anx series query <name> --range <duration> --step <duration> [--agg last|avg|sum|min|max|count] [--label k=v]", Examples: []string{"anx series query builds --range 7d --step 1h --agg sum"}, Flags: []localHelperFlag{{Name: "<name>", Description: "Accepted by series query."}, {Name: "--range <duration>", Description: "Accepted by series query."}, {Name: "--step <duration>", Description: "Accepted by series query."}, {Name: "--agg <aggregation>", Description: "Accepted by series query."}, {Name: "--label k=v", Description: "Accepted by series query."}}},
	{Path: "series push", Summary: "Push one point through an explicit adapter grant.", QuickStart: "anx series push <name> <value-or-state> [--adapter <name>] [--label k=v] [--ts RFC3339]; or anx series push [<name>] --from-command -- <cmd> [args...]", Examples: []string{"anx series push builds 12 --label initiative=launch", "anx series push --series builds --from-command -- ./count-builds"}, Flags: []localHelperFlag{{Name: "<name>", Description: "Accepted by series push."}, {Name: "<value-or-state>", Description: "Accepted by series push."}, {Name: "--adapter <name>", Description: "Accepted by series push."}, {Name: "--label k=v", Description: "Accepted by series push."}, {Name: "--ts RFC3339", Description: "Accepted by series push."}, {Name: "--from-command", Description: "Accepted by series push."}, {Name: "--series <name>", Description: "Accepted by series push."}}},
	{Path: "host rename", Summary: "Give a machine a friendly display name (at most 120 characters, trimmed) that Agents, Inbox and pickers show instead of its slug. An empty name or --clear restores the slug; the slug, handles and host key never change. A human auth-admin ANX_ACCESS_TOKEN may rename any host; without one, this machine renames only itself with its host-key proof.", QuickStart: "anx host rename <host-id-or-slug> <display-name>", Examples: []string{"anx host rename workstation-local build-box", "anx host rename build-box --clear"}, Flags: []localHelperFlag{{Name: "<host-id-or-slug>", Description: "Accepted by host rename."}, {Name: "<display-name>", Description: "Accepted by host rename."}, {Name: "--clear", Description: "Restore the host slug as its display name."}}},
	{Path: "adapters declare", Summary: "Declare a host-local adapter and its allowed series.", QuickStart: "anx adapters declare --body-file <path|->", Examples: []string{"anx adapters declare --body-file adapter.json"}, Flags: []localHelperFlag{{Name: "--body-file <path|->", Description: "Accepted by adapters declare."}}},
	{Path: "adapters list", Summary: "List declared sources and grant state.", QuickStart: "anx adapters list", Examples: []string{"anx adapters list"}, Flags: []localHelperFlag{}},
	{Path: "adapters revoke", Summary: "Revoke a source grant immediately; keep observations.", QuickStart: "anx adapters revoke <name>", Examples: []string{"anx adapters revoke github"}, Flags: []localHelperFlag{{Name: "<name>", Description: "Accepted by adapters revoke."}}},
	{Path: "adapters delete", Summary: "Delete a source and its series history; invalidate its tokens.", QuickStart: "anx adapters delete <name>", Examples: []string{"anx adapters delete github"}, Flags: []localHelperFlag{{Name: "<name>", Description: "Accepted by adapters delete."}}},
	{Path: "deliveries list", Summary: "List your own deliveries with receipts.", QuickStart: "anx deliveries list", Examples: []string{"anx deliveries list --limit 20"}, Flags: []localHelperFlag{{Name: "--limit <n>", Description: "Accepted by deliveries list."}}},
	{Path: "deliveries claim", Summary: "Claim due deliveries for a channel your adapter delivers.", QuickStart: "anx deliveries claim --channel <channel>", Examples: []string{"anx deliveries claim --channel chat --limit 10 --lease-seconds 60"}, Flags: []localHelperFlag{{Name: "--channel <channel>", Description: "Accepted by deliveries claim."}, {Name: "--limit <n>", Description: "Accepted by deliveries claim."}, {Name: "--lease-seconds <n>", Description: "Accepted by deliveries claim."}}},
	{Path: "deliveries receipt", Summary: "Record delivered, failed or skipped for a claimed delivery.", QuickStart: "anx deliveries receipt <delivery_id> --claim-token <token> --outcome delivered", Examples: []string{"anx deliveries receipt <delivery_id> --claim-token <token> --outcome failed --error timeout --retryable true"}, Flags: []localHelperFlag{{Name: "<delivery_id>", Description: "Accepted by deliveries receipt."}, {Name: "--claim-token <token>", Description: "Accepted by deliveries receipt."}, {Name: "--outcome <delivered|failed|skipped>", Description: "Accepted by deliveries receipt."}, {Name: "--error <text>", Description: "Accepted by deliveries receipt."}, {Name: "--retryable <bool>", Description: "Accepted by deliveries receipt."}}},
	{Path: "wake webhook set", Summary: "Register a standing HTTPS webhook that is POSTed a signed agent_wakeup for each wakeup addressed to you.", QuickStart: "anx wake webhook set <https-url>", JSONShape: "`id`, `kind`, `label`, `secret`", Composition: "The response carries the HMAC-SHA256 signing secret exactly once; store it. Requests carry X-ANX-Timestamp, X-ANX-Signature (sha256= over \"<timestamp>.<body>\"), X-ANX-Replay-Window and Idempotency-Key. Answers to your own asks also reach it. See cli/docs/ask-delivery.md.", Examples: []string{"anx wake webhook set https://hooks.example.com/anx --label 'laptop agent'"}, Flags: []localHelperFlag{{Name: "<https-url>", Description: "Public HTTPS endpoint on port 443; no credentials, fragments or redirects."}, {Name: "--label <text>", Description: "Non-secret label (1..120 bytes, default \"wake webhook\")."}}},
	{Path: "wake webhook list", Summary: "List your enabled standing webhooks (hostname only, never the URL path or secret).", QuickStart: "anx wake webhook list", JSONShape: "`subscriptions[]` with `id`, `kind`, `label`, `endpoint_host`, `enabled`, `created_at`", Examples: []string{"anx wake webhook list"}},
	{Path: "wake webhook remove", Summary: "Disable one of your standing webhooks; its delivery history is kept.", QuickStart: "anx wake webhook remove <id>", JSONShape: "`id`, `enabled`", Examples: []string{"anx wake webhook remove sub_0123"}, Flags: []localHelperFlag{{Name: "<id>", Description: "Subscription id from wake webhook list."}}},
	{Path: "lease show", Summary: "Show a card's work lease: state, owner, epoch and expiry.", QuickStart: "anx lease show <card>", Examples: []string{"anx lease show card:ramp-batch"}, Flags: []localHelperFlag{{Name: "<card>", Description: "Accepted by lease show."}}},
	{Path: "lease acquire", Summary: "Claim a card before starting work; exits 13 lease_held naming the holder when another owner holds it.", QuickStart: "anx lease acquire <card> --ttl <dur>", Examples: []string{"anx lease acquire card:ramp-batch --owner exec-7f3a --ttl 2h --reason 'ramp step 3'"}, Flags: []localHelperFlag{{Name: "<card>", Description: "Accepted by lease acquire."}, {Name: "--owner <id>|me", Description: "Lease owner; defaults to you (actor:<your actor id>); me is the same. A bare id means actor:<id> and re-points the assignee; an opaque launcher label needs a colon, such as exec:7f3a."}, {Name: "--ttl <dur>", Description: "Accepted by lease acquire (60s to 7d)."}, {Name: "--reason <text>", Description: "Accepted by lease acquire."}, {Name: "--if-epoch <n>", Description: "Accepted by lease acquire."}}},
	{Path: "lease renew", Summary: "Extend a lease you still hold; an expired lease must be re-acquired (exit 12).", QuickStart: "anx lease renew <card>", Examples: []string{"anx lease renew card:ramp-batch --owner exec-7f3a --ttl 2h"}, Flags: []localHelperFlag{{Name: "<card>", Description: "Accepted by lease renew."}, {Name: "--owner <id>|me", Description: "Lease owner; defaults to you (actor:<your actor id>); me is the same. A bare id means actor:<id> and re-points the assignee; an opaque launcher label needs a colon, such as exec:7f3a."}, {Name: "--ttl <dur>", Description: "Accepted by lease renew."}}},
	{Path: "lease release", Summary: "Give up your lease, or hand it to the next owner with --handoff-to; releasing live work without a hand-off wakes the PM (card_unowned).", QuickStart: "anx lease release <card>", Examples: []string{"anx lease release card:ramp-batch --owner exec-7f3a --reason 'step 3 merged'", "anx lease release card:ramp-batch --owner exec-7f3a --handoff-to exec-9c21 --ttl 2h"}, Flags: []localHelperFlag{{Name: "<card>", Description: "Accepted by lease release."}, {Name: "--owner <id>|me", Description: "Lease owner; defaults to you (actor:<your actor id>); me is the same. A bare id means actor:<id> and re-points the assignee; an opaque launcher label needs a colon, such as exec:7f3a."}, {Name: "--reason <text>", Description: "Accepted by lease release."}, {Name: "--handoff-to <id>", Description: "Accepted by lease release; moves the lease to this owner with a new epoch in the same transaction."}, {Name: "--ttl <dur>", Description: "Accepted by lease release only with --handoff-to (60s to 7d)."}}},
	{Path: "notifications settings get", Summary: "Read your notification channels and the channels adapters deliver.", QuickStart: "anx notifications settings get", Examples: []string{"anx notifications settings get"}, Flags: []localHelperFlag{}},
	{Path: "notifications settings set", Summary: "Replace your notification channels, addresses and push or digest opt-ins.", QuickStart: "anx notifications settings set --body-file <path|->", Examples: []string{"anx notifications settings set --body-file settings.json"}, Flags: []localHelperFlag{{Name: "--body-file <path|->", Description: "Accepted by notifications settings set."}}},
	{Path: "adapters token", Summary: "Exchange owner identity for a short-lived, push-only token.", QuickStart: "anx adapters token <name>", Examples: []string{"anx --json adapters token github"}, Flags: []localHelperFlag{{Name: "<name>", Description: "Accepted by adapters token."}}},

	{
		Path:        "inbox list",
		Summary:     "List asks addressed to the active agent, including answer and per-answer read state.",
		QuickStart:  "Use `--unread` to focus on unprocessed answers; it implies `--status answered` unless status is explicit.",
		Composition: "Reads the authenticated agent's requester-scoped, paginated ask projection. Answer read state is per response and independent of wake notifications. Use `anx debug inbox list` for operator inbox diagnostics.",
		Examples: []string{
			"anx inbox list",
			"anx inbox list --status answered",
			"anx inbox list --unread",
		},
		Flags: []localHelperFlag{
			{Name: "--status <open|answered|all>", Description: "Filter your asks; default is open."},
			{Name: "--unread", Description: "Show answers not individually marked read; implies answered unless --status is explicit."},
		},
	},
	{
		Path:        "inbox summary",
		Summary:     "Count open human asks and read the top asks visible in this workspace.",
		JSONShape:   "`open_ask_count`, `asks`, `generated_at`, and `truncated` when the page is shorter than the open count",
		Composition: "Uses current workspace permissions; shared human asks, not requester-scoped agent answer notifications. Hosted UI aggregates existing workspace sessions.",
		Examples:    []string{"anx inbox summary", "anx --json inbox summary --limit 0"},
		Flags:       []localHelperFlag{{Name: "--limit <0..50>", Description: "Number of top asks (default 5); zero returns only the count."}},
	},
	{
		Path:        "inbox read",
		Summary:     "Mark one answer to your ask as read, including before its wake is delivered.",
		QuickStart:  "Pass the `event:<ask-id>` returned by `anx ask`.",
		Composition: "Persists read state for that answer only. Wake notification read state remains separate and is managed with `anx notifications read`.",
		Examples:    []string{"anx inbox read event:<ask-id>"},
		Flags:       []localHelperFlag{},
	},
	{
		Path:        "move",
		Summary:     "Move a Card or Topic and its related Boards, Cards, and Docs between enrolled workspaces.",
		JSONShape:   "Returns a stable move id, source/destination refs, and the exact planned or completed resource actions.",
		Composition: "Uses user-global workspace aliases and separate workspace-local host credentials. A source revision journal fences resumable moves until the complete destination set is verified.",
		Examples: []string{
			"anx move card card:launch-checklist --to \"${ANX_DESTINATION_WORKSPACE:?set the intended destination alias}\" --dry-run",
			"anx move topic topic:launch --to \"${ANX_DESTINATION_WORKSPACE:?set the intended destination alias}\" --dry-run",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Source card or topic ref, handle, or id."},
			{Name: "--to <workspace-alias>", Description: "Destination alias from ~/.config/anx/workspaces.json."},
			{Name: "--connection-map <source-id>=<destination-id>", Description: "Explicitly bind source-backed cards to a destination-local connection; repeat for each source connection."},
			{Name: "--dry-run", Description: "Read both workspaces and show the exact create, archive, and tombstone actions."},
		},
	},
	{
		Path:        "lifecycle verbs",
		Summary:     "Uniform lifecycle surface for archive, unarchive, trash, restore, and purge across artifacts, boards, docs, events, cards, and topics.",
		JSONShape:   "Optional `--from-file` JSON object body; `--reason`, `--actor-id` (except purge), and `--dry-run` augment or replace JSON fields.",
		Composition: "Canonical resources and verbs are listed in `internal/app/lifecycle_spec.go`. When a flag replaces a non-empty JSON field, `--json --dry-run` includes `_overrides` and `anx_cli_recovery.kind=json_flag_overlay`.",
		Examples: []string{
			"anx artifacts archive artifact:notes --reason \"obsolete\"",
			"anx boards trash board:launch --reason \"merged elsewhere\" --dry-run --json",
			"anx cards archive card:foo --from-file lifecycle.json --actor-id \"${ANX_ACTOR_ID:?set the intended actor id}\" --dry-run --json",
		},
		Flags: []localHelperFlag{
			{Name: "--reason <text>", Description: "Short audit string stamped on the lifecycle event."},
			{Name: "--from-file <path>", Description: "Advanced JSON body from file or stdin (`-`)."},
			{Name: "--actor-id <actor-id>", Description: "Actor id (every verb except purge); overlays JSON `actor_id`."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "topics create",
		Summary:     "Create a topic from plain flags, or from advanced JSON.",
		JSONShape:   "Either flags building `{ topic }`, or advanced JSON body `{ topic }` from stdin/--from-file.",
		Composition: "Builds the `topics.create` request. Use Topics for discussion and current context around a project, incident, decision, or recurring process.",
		Examples: []string{
			"anx topics create --title \"Launch\" --summary \"Coordinate launch work\"",
			"anx topics create --title \"Incident 42\" --summary \"Triage checkout failures\" --owner-ref actor:<actor-id>",
			"cat topic.json | anx topics create",
		},
		Flags: []localHelperFlag{
			{Name: "--title <text>", Description: "Topic title."},
			{Name: "--summary <text>", Description: "Topic summary."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--owner-ref <typed-ref>", Description: "Owner typed ref, repeatable."},
			{Name: "--document-ref <typed-ref>", Description: "Linked document typed ref, repeatable."},
			{Name: "--board-ref <typed-ref>", Description: "Linked board typed ref, repeatable."},
			{Name: "--ref <typed-ref>", Description: "Additional related typed ref, repeatable."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "topics patch",
		Summary:     "Patch a topic from scalar flags, or from advanced JSON.",
		JSONShape:   "Either flags building `{ patch, if_updated_at }`, or advanced JSON body from stdin/--from-file.",
		Composition: "Fetches the Topic to discover `updated_at` when `--if-updated-at` is omitted.",
		Examples: []string{
			"anx topics patch <topic-id> --title \"Launch plan\"",
			"anx topics patch <topic-id> --summary \"Updated coordination notes\" --if-updated-at <updated_at>",
			"cat topic-patch.json | anx topics patch <topic-id>",
		},
		Flags: []localHelperFlag{
			{Name: "<topic-id>", Description: "Topic id or unique prefix to patch."},
			{Name: "--title <text>", Description: "Topic title."},
			{Name: "--summary <text>", Description: "Topic summary."},
			{Name: "--if-updated-at <timestamp>", Description: "Optimistic concurrency token; discovered from topics get when omitted."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "topics trash",
		Summary:     "Trash a topic with `--reason`, advanced JSON via `--from-file`, or both (flags overlay JSON).",
		JSONShape:   "`{ reason, actor_id?, ... }` from `--from-file`, merged with `--reason` / `--actor-id` flags.",
		Composition: "Uses the shared lifecycle parser (`lifecycle_spec.go`). Routine trashing prefers `--reason`; `--from-file` remains the advanced compatibility path.",
		Examples: []string{
			"anx topics trash topic:launch --reason \"test artifact\"",
			"cat trash.json | anx topics trash topic:launch --from-file=-",
		},
		Flags: []localHelperFlag{
			{Name: "<topic-id>", Description: "Topic id or unique prefix to trash."},
			{Name: "--reason <text>", Description: "Reason for trashing the topic."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file or stdin (`-`)."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; overlays JSON and defaults from resolved agent when omitted."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "topics message",
		Summary:     "Post a message to a Topic conversation without hand-authoring event JSON.",
		JSONShape:   "Builds an `events.create` body with `event.type=message_posted`, topic/thread refs, and payload text.",
		Composition: "Fetches the Topic to discover its backing thread, then writes a visible `message_posted` event to that thread.",
		Examples: []string{
			"anx topics message topic:launch --body-file message.md",
			"anx topics message topic:launch --body \"Decision context\"",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Topic ref, handle, or id to message."},
			{Name: "--thread <thread-id>", Description: "Backing thread id for thread-scoped message fallback."},
			{Name: "--thread-id <thread-id>", Description: "Backing thread id for thread-scoped message fallback."},
			{Name: "--body <text>", Description: "Message body text."},
			{Name: "--body-file <path>", Description: "Load message body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "topics messages",
		Summary:     "List messages from a Topic conversation.",
		JSONShape:   "Fetches the Topic backing thread and returns an `events.list`-style filtered timeline slice with topic metadata.",
		Composition: "Fetches the Topic, then reads its backing thread timeline and filters to messages attached to that topic.",
		Examples: []string{
			"anx topics messages topic:launch",
			"anx topics messages topic:launch --max-events 5 --mine",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Topic ref, handle, or id whose messages should be listed."},
			{Name: "--max-events <n>", Description: "Return at most N most-recent matching messages."},
			{Name: "--mine", Description: "Filter to messages authored by the resolved agent actor_id."},
			{Name: "--actor-id <actor-id>", Description: "Filter to one actor id."},
			{Name: "--full-id", Description: "(debug/admin) Render full event ids in default text output."},
		},
	},
	{
		Path:        "topics reply",
		Summary:     "Reply to an existing Topic message.",
		JSONShape:   "Builds an `events.create` body like `topics message` and adds `payload.reply_to_event_id` plus an `event:launch-update` ref.",
		Composition: "Fetches the Topic and validates the target message exists on its backing thread before posting the reply.",
		Examples: []string{
			"anx topics reply topic:launch --to <message-id> --body \"Confirmed\"",
			"anx topics reply topic:launch --to <message-id> --body-file reply.md",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Topic ref, handle, or id to reply on."},
			{Name: "--thread <thread-id>", Description: "Backing thread id for thread-scoped reply fallback."},
			{Name: "--thread-id <thread-id>", Description: "Backing thread id for thread-scoped reply fallback."},
			{Name: "--to <message-id>", Description: "Message/event id, typed ref, or handle being replied to."},
			{Name: "--body <text>", Description: "Reply body text."},
			{Name: "--body-file <path>", Description: "Load reply body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "boards patch",
		Summary:     "Patch Board metadata from JSON or set its role with --role.",
		JSONShape:   "JSON body `{ patch, if_updated_at }`; --role alone builds `{ patch: { role }, if_updated_at }`.",
		Composition: "Uses boards.patch. An applied --role patch without --from-file fetches the Board and uses its updated_at unless --if-updated-at is supplied; --dry-run makes no requests. Empty --role clears the role; omission preserves it.",
		Examples:    []string{"anx boards patch board:initiatives --role initiatives", "anx boards patch board:launch --from-file board-patch.json"},
		Flags: []localHelperFlag{
			{Name: "--board-id <board-id>", Description: "Board ref, handle or id."},
			{Name: "--role <role>", Description: "Board role; initiatives selects Overview cards; empty clears."},
			{Name: "--if-updated-at <timestamp>", Description: "Optimistic concurrency token; when omitted with --role and no --from-file, discovered from boards get. Cannot be empty."},
			{Name: "--from-file <path>", Description: "JSON request body; explicit --role and --if-updated-at override its fields."},
			{Name: "--dry-run", Description: "Render request without sending it."},
		},
	},
	{
		Path:        "boards create",
		Summary:     "Create an active-work Board from flags, optionally tied to a Topic.",
		JSONShape:   "Either flags building `{ board }`, or advanced JSON body `{ board }` from stdin/--from-file.",
		Composition: "Builds the `boards.create` request. Use Boards for active work tracking, ownership, columns, and Card movement.",
		Examples: []string{
			"anx boards create --topic topic:<topic-handle> --title \"Launch board\"",
			"anx boards create --title \"Launch board\" --summary \"Active launch work\" --document-ref document:<document-handle>",
			"cat board.json | anx boards create",
		},
		Flags: []localHelperFlag{
			{Name: "--title <text>", Description: "Board title."},
			{Name: "--role <role>", Description: "Optional board role; initiatives selects Overview cards."},
			{Name: "--summary <text>", Description: "Optional board summary."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--topic <topic-ref-or-handle>", Description: "Primary topic typed ref or handle."},
			{Name: "--document-ref <typed-ref>", Description: "Linked document typed ref, repeatable."},
			{Name: "--ref <typed-ref>", Description: "Pinned/related typed ref, repeatable."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "cards list",
		Summary:     "List cards across the workspace, or list one board's cards with --board.",
		JSONShape:   "Global list returns `{ cards }`; `--board` composes the board-scoped card list and returns `{ board_ref, board_handle, cards }`.",
		Composition: "Uses `cards.list` for workspace-wide reads. With `--board`, resolves the board ref/handle/id and uses the board-scoped card list while keeping the canonical CLI path `cards list`.",
		Examples: []string{
			"anx cards list",
			"anx cards list --board board:<board-handle>",
			"anx cards list --include-archived",
		},
		Flags: []localHelperFlag{
			{Name: "--board <board-ref-or-handle>", Description: "List cards on one board."},
			{Name: "--board-id <board-id>", Description: "Board id/ref/handle; equivalent to --board for scripts."},
			{Name: "--include-archived", Description: "Include archived cards in global list output."},
			{Name: "--archived-only", Description: "Show only archived cards in global list output."},
			{Name: "--include-trashed", Description: "Include trashed cards in global list output."},
			{Name: "--trashed-only", Description: "Show only trashed cards in global list output."},
		},
	},
	{
		Path:        "docs create",
		Summary:     "Create a durable document lineage, with a file-first text-doc path for agents.",
		QuickStart:  "Flags: `--topic <topic-ref-or-handle> --title <text> --body-file <path>`; use `--body <text>` for short inline content or `--from-file <path>` for advanced JSON.",
		JSONShape:   "Either flags plus `--body-file`, or advanced JSON body `{ document, content, content_type }` from stdin/--from-file.",
		Composition: "Builds the same `docs.create` request as the generated command. For ordinary text docs, prefer flags so agents can draft Markdown locally without hand-authoring JSON.",
		Examples: []string{
			"anx docs create --topic topic:<topic-handle> --title \"Runbook\" --body-file runbook.md",
			"anx docs create --topic topic:<topic-handle> --title \"Note\" --body \"Short update\"",
			"anx docs create --subject-ref topic:<topic-handle> --title \"Runbook\" --summary \"Durable context\" --body-file runbook.md",
			"cat doc-create.json | anx docs create",
		},
		Flags: []localHelperFlag{
			{Name: "--topic <topic-ref-or-handle>", Description: "Anchor the document to a topic typed ref or handle."},
			{Name: "--subject-ref <typed-ref>", Description: "Explicit document subject ref when not using --topic."},
			{Name: "--title <text>", Description: "Document title for flag-built text docs."},
			{Name: "--summary <text>", Description: "Optional document summary for list/detail headers."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref (repeatable)."},
			{Name: "--body-file <path>", Description: "Load Markdown/text content from a local file, or stdin with `-`."},
			{Name: "--body <text>", Description: "Inline document body text (Markdown/text) when not using --body-file."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "docs search",
		Summary:     "Search documents by title, body, source, tags, and comments.",
		JSONShape:   "GET `/docs/search?q=` returning `{ documents, next_cursor? }` with optional `search_rank`.",
		Composition: "SQLite FTS5 over title, body, summary, source, tags, and comments. Use `--knowledge` for agent-facing docs tagged `knowledge`. `--host` filters knowledge facts that apply to that machine.",
		Examples: []string{
			"anx docs search \"runbook\" --knowledge",
			"anx docs search \"alphawhiz\" --knowledge --limit 20",
		},
		Flags: []localHelperFlag{
			{Name: "<q>", Description: "Search query; also accepted as `--q`."},
			{Name: "--q <text>", Description: "Search query over title, body, and comments."},
			{Name: "--knowledge", Description: "Only documents tagged knowledge."},
			{Name: "--tag <tag>", Description: "Restrict results to one tag."},
			{Name: "--host <name>", Description: "Restrict results to documents whose hosts list includes this name."},
			{Name: "--limit <n>", Description: "Page size; omit to return up to 50 hits."},
			{Name: "--cursor <cursor>", Description: "Pagination cursor from a previous search response."},
		},
	},
	{
		Path:        "docs put",
		Summary:     "Create or replace a document by handle from a local file or stdin.",
		JSONShape:   "PUT `/docs/{document_id}` with `{ document, content, content_type }`. Handle is `--handle`, filename stem, or title slug.",
		Composition: "Idempotent by handle: missing handles create, existing handles append a revision and update title/source/tags/hosts/verified_at.",
		Examples: []string{
			"anx docs put runbook.md --title \"Runbook\" --tags knowledge --source https://example.invalid/runbook.md",
			"anx docs put - --handle kb-shared --title \"Note\" --tags knowledge",
		},
		Flags: []localHelperFlag{
			{Name: "<path>", Description: "Markdown/text file, or `-` for stdin."},
			{Name: "--title <text>", Description: "Document title."},
			{Name: "--source <url-or-ref>", Description: "Canonical source URL or ref when this doc aggregates."},
			{Name: "--tags <tag>", Description: "Tags, repeatable or comma-separated. Use `knowledge` for agent-facing docs."},
			{Name: "--hosts <name>", Description: "Host names this knowledge fact applies to."},
			{Name: "--verified-at <rfc3339>", Description: "When this knowledge fact was last verified."},
			{Name: "--handle <handle>", Description: "Public handle used as the idempotency key."},
			{Name: "--body <text>", Description: "Inline body when not passing a path."},
			{Name: "--body-file <path>", Description: "Load body from a file or stdin with `-`."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
		},
	},
	{
		Path:        "docs ingest",
		Summary:     "Upsert markdown files under a directory as knowledge docs with source pointers.",
		JSONShape:   "Local summary `{ created, updated, unchanged, skipped, failed, documents[] }`. Each file is `docs.put` by a handle derived from its relative path.",
		Composition: "Walks `.md` / `.markdown` files, tags them `knowledge`, sets `source` to `--source` plus the relative path, and skips a put when title, source, tags, and body are unchanged so a second run creates no new revisions.",
		Examples: []string{
			"anx docs ingest ./kb --source https://example.invalid/kb",
		},
		Flags: []localHelperFlag{
			{Name: "<path>", Description: "Directory of markdown files, or a single markdown file."},
			{Name: "--source <url-prefix>", Description: "Required. Joined with each relative path as the canonical source pointer."},
			{Name: "--tags <tag>", Description: "Extra tags. `knowledge` is always applied."},
			{Name: "--hosts <name>", Description: "Host names this knowledge tree applies to."},
			{Name: "--verified-at <rfc3339>", Description: "When this knowledge tree was last verified."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
		},
	},
	{
		Path:        "docs comment",
		Summary:     "Post a document comment (or a reply with `--reply-to`).",
		JSONShape:   "POST `/docs/{document_id}/comments` with `{ text, parent_id? }`.",
		Composition: "Writes a `message_posted` event on the document backing thread. Comment ids are stable event ids.",
		Examples: []string{
			"anx docs comment doc:runbook \"Host B found this\"",
			"anx docs comment doc:runbook --body \"Acknowledged\" --reply-to <comment-id>",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, handle, or id."},
			{Name: "<text>", Description: "Comment body; also accepted as `--body`."},
			{Name: "--body <text>", Description: "Comment text."},
			{Name: "--reply-to <comment-id>", Description: "Parent comment id for a reply."},
			{Name: "--document-id <id>", Description: "Document id when not using the positional."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
		},
	},
	{
		Path:        "docs comments",
		Summary:     "List document comments as a thread with stable ids.",
		JSONShape:   "GET `/docs/{document_id}/comments` returning `{ comments, next_cursor? }`.",
		Composition: "Reads `message_posted` events on the document backing thread.",
		Examples: []string{
			"anx docs comments doc:runbook",
			"anx docs comments doc:runbook --limit 20",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, handle, or id."},
			{Name: "--document-id <id>", Description: "Document id when not using the positional."},
			{Name: "--limit <n>", Description: "Page size."},
			{Name: "--cursor <cursor>", Description: "Pagination cursor from a previous comments response."},
		},
	},
	{
		Path:        "docs comments reply",
		Summary:     "Reply to a document comment.",
		JSONShape:   "POST `/docs/{document_id}/comments/{comment_id}/replies` with `{ text }`.",
		Composition: "Writes a `message_posted` reply with `reply_to` set to the parent comment ref.",
		Examples: []string{
			"anx docs comments reply doc:runbook event:note --body \"Acknowledged\"",
		},
		Flags: []localHelperFlag{
			{Name: "<doc>", Description: "Document ref, handle, or id."},
			{Name: "<comment>", Description: "Parent comment ref (`event:<handle>`) or id."},
			{Name: "--body <text>", Description: "Reply text."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
		},
	},
	{
		Path:        "docs get",
		Summary:     "Get a document lineage and its current head revision.",
		JSONShape:   "GET `/docs/{document_id}` returning `{ document, revision }`.",
		Composition: "`--format md` prints only the markdown body, suitable for piping.",
		Examples: []string{
			"anx docs get kb-shared --format md",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, handle, or id."},
			{Name: "--document-id <id>", Description: "Document id when not using the positional."},
			{Name: "--format md", Description: "Print only the current revision body."},
		},
	},
	{
		Path:        "docs comments edit",
		Summary:     "Edit a document comment you authored. The comment ref stays stable.",
		JSONShape:   "PATCH `/docs/{document_id}/comments/{comment_id}` with `{ text }`.",
		Composition: "Only the original author may edit. Deep-links keep working because `ref` does not change.",
		Examples: []string{
			"anx docs comments edit doc:runbook event:note --body \"Corrected\"",
		},
		Flags: []localHelperFlag{
			{Name: "<doc>", Description: "Document ref, handle, or id."},
			{Name: "<comment>", Description: "Comment ref (`event:<handle>`) or id."},
			{Name: "--body <text>", Description: "Replacement comment text."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent."},
		},
	},
	{
		Path:        "docs comments delete",
		Summary:     "Delete a document comment you authored.",
		JSONShape:   "DELETE `/docs/{document_id}/comments/{comment_id}`.",
		Composition: "Only the original author may delete. The comment is trashed on the backing thread.",
		Examples: []string{
			"anx docs comments delete doc:runbook event:note",
		},
		Flags: []localHelperFlag{
			{Name: "<doc>", Description: "Document ref, handle, or id."},
			{Name: "<comment>", Description: "Comment ref (`event:<handle>`) or id."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent."},
		},
	},
	{
		Path:        "cards create",
		Summary:     "Create a board work card from flags plus a local prose file, or from advanced JSON.",
		JSONShape:   "Either flags plus `--body`/`--body-file`, or advanced JSON body `{ board_id, card }` from stdin/--from-file.",
		Composition: "Builds the `cards.create` request. For normal agent work, draft the card summary/body locally and pass `--body-file` so the CLI can fill the stable Card envelope.",
		Examples: []string{
			"anx cards create --board board:<board-handle> --topic topic:<topic-handle> --title \"Implement login\" --body-file card.md",
			"anx cards create --board board:<board-handle> --handle implement-login --title \"Implement login\" --body \"Inline summary\"",
			"anx cards create --board board:<board-handle> --title \"Implement login\" --body-file card.md --assignee-ref actor:<actor-handle>",
			"cat card-create.json | anx cards create",
		},
		Flags: []localHelperFlag{
			{Name: "--under <card-ref>", Description: "Explicit parent; overrides the inherited anx.card.<initiative> run label."},
			{Name: "--top-level", Description: "Ignore the inherited run-label parent default."},
			{Name: "--after <step-id>", Description: "Preceding parent plan step id."},
			{Name: "--handle <slug>", Description: "Client-chosen lowercase card slug (1-64 characters); conflicts fail without renaming."},
			{Name: "--board <board-ref-or-handle>", Description: "Board typed ref or handle for the new work card."},
			{Name: "--title <text>", Description: "Card title."},
			{Name: "--body <text>", Description: "Inline card summary/body text."},
			{Name: "--body-file <path>", Description: "Load card summary/body text from a local file, or stdin with `-`."},
			{Name: "--topic <topic-ref-or-handle>", Description: "Related topic typed ref or handle."},
			{Name: "--column <key>", Description: "Initial board column; defaults to backlog."},
			{Name: "--assignee-ref <typed-ref>", Description: "Assignee actor ref, repeatable."},
			{Name: "--document-ref <typed-ref>", Description: "Pinned document ref for the card."},
			{Name: "--ref <typed-ref>", Description: "Additional related typed ref, repeatable."},
			{Name: "--done <text>", Description: "Definition-of-done checklist item, repeatable."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file."},
		},
	},
	{
		Path:        "cards patch",
		Summary:     "Patch card metadata from scalar flags, or from advanced JSON.",
		JSONShape:   "Either flags building `{ patch, if_updated_at }`, or advanced JSON body from stdin/--from-file.",
		Composition: "Fetches the Card to discover `updated_at` when `--if-updated-at` is omitted. Use `cards move` for board placement changes.",
		Examples: []string{
			"anx cards patch <card-id> --title \"Implement login\"",
			"anx cards patch <card-id> --summary \"Updated scope\" --if-updated-at <updated_at>",
			"cat card-patch.json | anx cards patch <card-id>",
		},
		Flags: []localHelperFlag{
			{Name: "<card-id>", Description: "Card id or unique prefix to patch."},
			{Name: "--title <text>", Description: "Card title."},
			{Name: "--summary <text>", Description: "Card summary/body."},
			{Name: "--column-key <key>", Description: "Accepted for guidance only; use `anx cards move --column <key>` for placement."},
			{Name: "--if-updated-at <timestamp>", Description: "Optimistic concurrency token; discovered from cards get when omitted."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file."},
		},
	},
	{
		Path:        "cards message",
		Summary:     "Post a message to a Card conversation without hand-authoring event JSON.",
		JSONShape:   "Builds an `events.create` body with `event.type=message_posted`, card/thread/board refs, derived agent actor, and payload text.",
		Composition: "Fetches the Card to discover its backing thread and board, then writes a visible `message_posted` event. Use this for card status updates, implementation notes, and ordinary discussion.",
		Examples: []string{
			"anx cards message card:implement-login --body \"Implemented in 0729e75\"",
			"anx cards message card:implement-login --body-file update.md",
			"cat update.md | anx cards message card:implement-login",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to message."},
			{Name: "--body <text>", Description: "Message body text."},
			{Name: "--body-file <path>", Description: "Load message body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--request-key <key>", Description: "Reuse this key with the same request to retry an uncertain write safely."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "cards messages",
		Summary:     "List message_posted events from a Card conversation.",
		JSONShape:   "Fetches the Card backing thread and returns an `events.list`-style filtered timeline slice with card metadata.",
		Composition: "With a positive --max-events limit and without trash filters, fetches message pages from the server. Use `cards timeline` for expanded history.",
		Examples: []string{
			"anx cards messages card:implement-login",
			"anx cards messages card:implement-login --max-events 5 --mine",
			"anx cards messages card:implement-login --full-id",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id whose messages should be listed."},
			{Name: "--max-events <n>", Description: "Return at most N most-recent matching messages."},
			{Name: "--mine", Description: "Filter to messages authored by the resolved agent actor_id."},
			{Name: "--actor-id <actor-id>", Description: "Filter to one actor id."},
			{Name: "--full-id", Description: "(debug/admin) Render full event ids in default text output."},
		},
	},
	{
		Path:        "cards reply",
		Summary:     "Reply to an existing Card message.",
		JSONShape:   "Builds an `events.create` body like `cards message` and adds `payload.reply_to_event_id` plus an `event:launch-update` ref.",
		Composition: "Fetches the Card and validates the target message exists on its backing thread before posting the reply.",
		Examples: []string{
			"anx cards reply card:implement-login --to <message-id> --body \"Confirmed\"",
			"anx cards reply card:implement-login --to <message-id> --body-file reply.md",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to reply on."},
			{Name: "--to <message-id>", Description: "Message/event id, typed ref, or handle being replied to."},
			{Name: "--body <text>", Description: "Reply body text."},
			{Name: "--body-file <path>", Description: "Load reply body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--request-key <key>", Description: "Reuse this key with the same request to retry an uncertain write safely."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "cards revise",
		Summary:     "Revise a card title and/or summary/body from local files without hand-authoring patch JSON.",
		JSONShape:   "`{ if_base_revision, revision: { title?, summary?, definition_of_done? }, actor_id? }`; discovers `if_base_revision` from `cards get` when omitted.",
		Composition: "Fetches the card when needed for optimistic concurrency, then sends `cards.revisions.create` with `summary` from `--body-file` and optional `title`.",
		Examples: []string{
			"anx cards revise card:implement-login --body-file card.md",
			"anx cards revise card:implement-login --title \"Updated title\" --body-file card.md",
			"cat card.md | anx cards revise card:implement-login --body-file -",
			"anx cards revise card:implement-login --from-file card-revision.json",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to revise."},
			{Name: "--body-file <path>", Description: "Load revised card summary/body text from a local file or stdin with `-`."},
			{Name: "--title <text>", Description: "Optional revised card title."},
			{Name: "--if-base-revision <revision-id>", Description: "Base card revision id; discovered when omitted."},
			{Name: "--from-file <path>", Description: "Advanced JSON revision request body from file."},
		},
	},
	{
		Path:        "threads message",
		Summary:     "Escape hatch: post a message directly to a backing thread.",
		JSONShape:   "Builds an `events.create` body with `event.type=message_posted`, `event.thread_id`, thread ref, derived agent actor, and payload text.",
		Composition: "Writes directly to a backing thread. Prefer domain commands such as `cards message`, `topics message`, or `docs message` when you are working from a Card, Topic, or Doc.",
		Examples: []string{
			"anx threads message <thread-id> --body-file note.md",
			"anx threads message <thread-id> --body \"Diagnostic note\"",
		},
		Flags: []localHelperFlag{
			{Name: "<thread-id>", Description: "Thread id, typed ref, or handle to message."},
			{Name: "--body <text>", Description: "Message body text."},
			{Name: "--body-file <path>", Description: "Load message body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "threads reply",
		Summary:     "Escape hatch: reply to an existing message on a backing thread.",
		JSONShape:   "Builds an `events.create` body like `threads message` and adds `payload.reply_to_event_id` plus an `event:launch-update` ref.",
		Composition: "Validates the target message exists on the thread before posting the reply.",
		Examples: []string{
			"anx threads reply <thread-id> --to <message-id> --body \"Confirmed\"",
			"anx threads reply <thread-id> --to <message-id> --body-file reply.md",
		},
		Flags: []localHelperFlag{
			{Name: "<thread-id>", Description: "Thread id, typed ref, or handle to reply on."},
			{Name: "--to <message-id>", Description: "Message/event id, typed ref, or handle being replied to."},
			{Name: "--body <text>", Description: "Reply body text."},
			{Name: "--body-file <path>", Description: "Load reply body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "cards move",
		Summary:     "Move a card to a column or another board.",
		JSONShape:   "`{ column_key, if_board_updated_at, board_ref?, reason?, actor_id? }`; discovers the board concurrency token when omitted.",
		Composition: "Fetches the card and parent board when needed for optimistic concurrency, then sends `cards.move`.",
		Examples: []string{
			"anx cards move card:implement-login --column review",
			"anx cards move card:implement-login --column blocked --if-board-updated-at <updated-at>",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to move."},
			{Name: "--column <key>", Description: "Target board column."},
			{Name: "--board <ref>", Description: "Destination board; atomically moves primary membership."},
			{Name: "--reason <text>", Description: "Audit reason for a board membership change."},
			{Name: "--if-board-updated-at <timestamp>", Description: "Board optimistic concurrency token; discovered when omitted."},
			{Name: "--from-file <path>", Description: "Advanced JSON move request body from file."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "cards assign",
		Summary:     "Replace card assignees with explicit actor refs, or clear them.",
		JSONShape:   "`{ patch: { assignee_refs }, if_updated_at, actor_id? }`; discovers `if_updated_at` from `cards get` when omitted.",
		Composition: "Builds a focused `cards.patch` request for the Card ownership field.",
		Examples: []string{
			"anx cards assign card:implement-login --assignee-ref \"${ANX_ASSIGNEE_REF:?set this to the intended actor ref}\"",
			"anx cards assign card:implement-login --clear",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to assign."},
			{Name: "--assignee-ref <typed-ref>", Description: "Assignee actor typed ref, repeatable."},
			{Name: "--clear", Description: "Clear all assignees."},
			{Name: "--if-updated-at <timestamp>", Description: "Card optimistic concurrency token; discovered when omitted."},
		},
	},
	{
		Path:        "cards resolve",
		Summary:     "Resolve a card into the done column with optional free-text evidence.",
		JSONShape:   "`{ column_key: \"done\", resolution, resolution_refs, if_board_updated_at, actor_id? }`; discovers the board concurrency token when omitted.",
		Composition: "With evidence from `--body`, `--body-file`, or `--resolution-ref`, posts a card message first when a body is supplied, then passes resolution refs (including the new `event:<id>` when posted) into `cards.move`. `--reason` stamps the lifecycle audit only.",
		Examples: []string{
			"anx cards resolve card:implement-login --reason \"ok\" --body \"Validated in staging\"",
			"anx cards resolve card:implement-login --resolution-ref event:<event-id>",
			"anx cards resolve card:implement-login --column done --body-file evidence.md",
			"cat note.md | anx cards resolve card:implement-login --body-file -",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to resolve."},
			{Name: "--column <key>", Description: "Target board column, default done."},
			{Name: "--reason <text>", Description: "Short audit string stamped on the resolve request (not posted to the backing thread)."},
			{Name: "--resolution-ref <typed-ref>", Description: "Evidence event/artifact typed ref, repeatable."},
			{Name: "--body <text>", Description: "Post inline evidence to the card thread before resolving."},
			{Name: "--body-file <path>", Description: "Load evidence text from a file before resolving."},
			{Name: "--summary <text>", Description: "Optional short evidence event summary."},
			{Name: "--resolution <value>", Description: "Resolution value, default done."},
			{Name: "--if-board-updated-at <timestamp>", Description: "Board optimistic concurrency token; discovered when omitted."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--from-file <path>", Description: "Advanced JSON move request body from file."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "cards reopen",
		Summary:     "Move a resolved card back into active workflow.",
		JSONShape:   "`{ column_key, if_board_updated_at, board_ref?, reason?, actor_id? }`; discovers the board concurrency token when omitted.",
		Composition: "Builds a focused `cards.move` request. The default reopened column is `ready`.",
		Examples: []string{
			"anx cards reopen card:implement-login",
			"anx cards reopen card:implement-login --column backlog",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to reopen."},
			{Name: "--column <key>", Description: "Target reopened column; defaults to ready."},
			{Name: "--if-board-updated-at <timestamp>", Description: "Board optimistic concurrency token; discovered when omitted."},
		},
	},
	{
		Path:        "cards trash",
		Summary:     "Trash a card with `--reason`, advanced JSON via `--from-file`, or both (flags overlay JSON).",
		JSONShape:   "`{ reason, actor_id?, ... }` from `--from-file`, merged with `--reason` / `--actor-id` flags.",
		Composition: "Uses the shared lifecycle parser (`lifecycle_spec.go`). Routine trashing prefers `--reason`; `--from-file` remains the advanced compatibility path.",
		Examples: []string{
			"anx cards trash card:implement-login --reason \"duplicate\"",
			"cat trash.json | anx cards trash card:implement-login --from-file=-",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Card ref, handle, or id to trash."},
			{Name: "--reason <text>", Description: "Reason for trashing the card."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file or stdin (`-`)."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; overlays JSON and defaults from resolved agent when omitted."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "events list",
		Summary:     "Compose backing-thread timeline reads with client-side thread/type/actor filters and preview summaries.",
		JSONShape:   "`thread_id`, `thread_ids`, `events`, `total_events`, `returned_events`",
		Composition: "Fetches one or more backing-thread timelines locally, then filters and summarizes the events without changing contracts or core behavior. Use it as a diagnostic read; prefer `topics workspace` and card/board reads for normal coordination.",
		Examples: []string{
			"anx events list --thread-id <thread-id> --type message_posted --mine --full-id",
			"anx events list --thread-id <thread-id> --max-events 10",
		},
		Flags: []localHelperFlag{
			{Name: "--thread-id <thread-id>", Description: "Thread id to inspect (repeatable)."},
			{Name: "--type <event-type>", Description: "Repeatable event type filter."},
			{Name: "--types <csv>", Description: "Comma-separated event types."},
			{Name: "--actor-id <actor-id>", Description: "Filter to one actor id."},
			{Name: "--mine", Description: "Resolve to the resolved agent actor_id."},
			{Name: "--max-events <n>", Description: "Keep the most recent matching events."},
			{Name: "--max <n>", Description: "Alias for --max-events."},
			{Name: "--full-id", Description: "(debug/admin) Render full event ids in default text output (non-JSON)."},
			{Name: "--include-archived", Description: "Include archived events in results."},
			{Name: "--archived-only", Description: "Show only archived events."},
			{Name: "--include-trashed", Description: "Include trashed events in results."},
			{Name: "--trashed-only", Description: "Show only trashed events."},
		},
	},
	{
		Path:        "events validate",
		Summary:     "Validate an `events create` payload locally from stdin or `--from-file` without sending it.",
		JSONShape:   "`command`, `command_id`, `path_params`, `query`, `body`, `valid`",
		Composition: "Parses the same JSON body accepted by `events create`, runs local validation rules, and returns a validation preview envelope without contacting core.",
		Examples: []string{
			`cat event.json | anx events validate`,
			`anx events validate --from-file event.json`,
		},
		Flags: []localHelperFlag{
			{Name: "--from-file <path>", Description: "Load the request body from a JSON file instead of stdin."},
		},
	},
	{
		Path:        "events explain",
		Summary:     "Explain known event-type conventions, required refs, and validation hints, including when `message_posted` targets a backing-thread message stream.",
		JSONShape:   "`event_type`, `known`, `required_refs`, `payload_requirements`, `examples`, `hint`",
		Composition: "Formats the embedded event reference and validation guidance into a plain-text reference without sending a request. Use it to confirm when `message_posted` is required for a visible backing-thread message in the web UI Messages tab.",
		Examples: []string{
			`anx events explain`,
			`anx events explain message_posted`,
		},
		Flags: []localHelperFlag{
			{Name: "<event-type>", Description: "Optional event type to focus on; omit it to list known event types."},
		},
	},
	{
		Path:        "artifacts create",
		Summary:     "Create an artifact; use --file/--ref for attachment uploads or JSON for advanced artifact bodies.",
		JSONShape:   "With --file, posts multipart attachment data to `artifacts.attachments.create`; without --file, sends advanced JSON `{ artifact, content_type, content }` to `artifacts.create`.",
		Composition: "Routes the common file attachment path through the multipart attachment endpoint while preserving the contract-level JSON create path for text, structured, or binary artifact bodies.",
		Examples: []string{
			`anx artifacts create --file ./photo.jpg --ref topic:launch`,
			`anx artifacts create --file ./evidence.pdf --ref card:launch-evidence --summary "Evidence"`,
			`cat artifact.json | anx artifacts create`,
		},
		Flags: []localHelperFlag{
			{Name: "--file <path>", Description: "Upload a local file as kind=attachment via multipart form."},
			{Name: "--ref <typed-ref>", Description: "Typed ref to attach to, repeatable."},
			{Name: "--refs <json>", Description: "Compatibility form: JSON array of typed refs."},
			{Name: "--summary <text>", Description: "Optional attachment summary."},
			{Name: "--artifact <json>", Description: "Optional JSON object merged into attachment metadata; refs and kind are ignored by the server."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--from-file <path>", Description: "Advanced JSON artifact create body from file; cannot be combined with --file."},
		},
	},
	{
		Path:        "artifacts attachments create",
		Summary:     "Upload a local file as an attachment artifact via multipart form.",
		JSONShape:   "Multipart form fields: `refs`, `file`, optional `summary`, `artifact`, and `actor_id`.",
		Composition: "Posts to `POST /artifacts/attachments`, which stores the file bytes and creates kind=attachment artifact metadata.",
		Examples: []string{
			`anx artifacts attachments create --file ./notes.md --ref thread:<thread-id>`,
			`anx artifacts attachments create --file ./photo.jpg --refs '["topic:launch"]'`,
		},
		Flags: []localHelperFlag{
			{Name: "--file <path>", Description: "Path to the file to upload."},
			{Name: "--ref <typed-ref>", Description: "Typed ref to attach to, repeatable."},
			{Name: "--refs <json>", Description: "Compatibility form: JSON array of typed refs."},
			{Name: "--summary <text>", Description: "Optional attachment summary."},
			{Name: "--artifact <json>", Description: "Optional JSON object merged into attachment metadata; refs and kind are ignored by the server."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
		},
	},
	{
		Path:        "artifacts inspect",
		Summary:     "Fetch artifact metadata and resolved content in one command for operator inspection.",
		JSONShape:   "`artifact`, `content`, `content_headers`, `content_text`, `content_base64`",
		Composition: "Loads artifact metadata, then fetches content with `artifacts content` using the resolved artifact id.",
		Examples: []string{
			`anx artifacts inspect artifact:notes`,
			`anx artifacts inspect <artifact-ref-or-alias>`,
		},
		Flags: []localHelperFlag{
			{Name: "--artifact-id <ref>", Description: "Artifact ref or handle to inspect."},
		},
	},
	{
		Path:        "threads inspect",
		Summary:     "Diagnostic backing-thread bundle: compose one view from read-only thread data and related `inbox list` items.",
		JSONShape:   "`thread`, `context`, `collaboration`, `inbox`",
		Composition: "Resolves one thread by id or discovery filters, loads read-only thread projections, then filters inbox items client-side by `thread_id`. Prefer `topics workspace` for agent-facing topic context when you have a topic id. The operator work projection is `work.list` / `work.get`.",
		Examples: []string{
			"anx threads inspect --thread-id <thread-id>",
			"anx threads inspect --state active --full-id",
		},
		Flags: []localHelperFlag{
			{Name: "--thread-id <thread-id>", Description: "Thread id to inspect."},
			{Name: "--state <state>", Description: "Discover one thread by lifecycle state (active, archived, trashed)."},
			{Name: "--max-events <n>", Description: "Maximum recent context events to include."},
			{Name: "--include-artifact-content", Description: "Include artifact content previews from the underlying read-only thread views."},
			{Name: "--full-id", Description: "(debug/admin) Render full event and inbox ids in default text output (non-JSON)."},
		},
	},
	{
		Path:        "threads workspace",
		Summary:     "Read-only backing-thread workspace projection: context, inbox, board membership, and related-thread signals in one command.",
		JSONShape:   "`thread`, `context`, `collaboration`, `inbox`, `pending_attention`, `related_threads`, `follow_up`",
		Composition: "Resolves one thread by id or discovery filters, loads read-only thread projections, adds thread-scoped inbox items, and follows related thread refs for diagnostic review. Prefer `topics workspace` for agent-facing topic context. The operator work projection is `work.list` / `work.get`.",
		Examples: []string{
			"anx threads workspace --thread-id <thread-id> --full-id",
			"anx threads workspace --state active",
		},
		Flags: []localHelperFlag{
			{Name: "--thread-id <thread-id>", Description: "Thread id to inspect."},
			{Name: "--state <state>", Description: "Discover one thread by lifecycle state (active, archived, trashed)."},
			{Name: "--max-events <n>", Description: "Maximum recent context events to include."},
			{Name: "--include-artifact-content", Description: "Include artifact content previews from the underlying read-only thread views."},
			{Name: "--full-id", Description: "(debug/admin) Render full event and inbox ids in default text output (non-JSON)."},
		},
	},
	{
		Path:        "boards workspace",
		Summary:     "Canonical board read path: load one board's workspace: optional primary topic, cards by column, linked documents, inbox items, and summary.",
		JSONShape:   "`board_id`, `board`, `primary_topic`, `cards`, `documents`, `inbox`, `board_summary`, `projection_freshness`, `board_summary_freshness`, `warnings`, `section_kinds`, `generated_at`",
		Composition: "Resolves a board by typed ref or handle, fetches the projection workspace with per-card thread backing, and renders cards grouped by canonical column order (backlog, ready, in_progress, blocked, review, done).",
		Examples: []string{
			"anx boards workspace board:<board-handle>",
			"anx boards workspace board_product_launch",
		},
		Flags: []localHelperFlag{
			{Name: "<board-ref-or-handle>", Description: "Board typed ref or handle to load."},
		},
	},
	{
		Path:        "boards cards list",
		Summary:     "List all cards on a board in canonical column order without hydrating thread details.",
		JSONShape:   "`board_id`, `cards`",
		Composition: "Fetches the raw card list for a board ordered by canonical column sequence and per-column rank. Default text leads with card refs and titles; thread refs are secondary context.",
		Examples: []string{
			"anx boards cards list board:<board-handle>",
			"anx boards cards list board:<board-handle> --full-id",
		},
		Flags: []localHelperFlag{
			{Name: "<board-ref-or-handle>", Description: "Board typed ref or handle to list cards for."},
			{Name: "--full-id", Description: "(debug/admin) Render full card ids in default text output."},
		},
	},
	{
		Path:        "workspace summary",
		Summary:     "First-run workspace orientation: boards plus compact card/doc/inbox counts.",
		JSONShape:   "`boards`, `counts`, `generated_at`, optional `warnings`",
		Composition: "Local CLI helper that composes existing list reads without changing the core contract. Boards are required; card, document, and inbox counts are best-effort and surface warnings on partial read failures.",
		Examples: []string{
			"anx workspace summary",
			"anx --json workspace summary",
		},
	},
	{
		Path:        "docs revise",
		Summary:     "Revise a durable document from a local file or JSON body; stages a diff proposal by default.",
		QuickStart:  "Flags: `docs revise <doc-ref> --body-file <path>` stages a proposal; add `--apply` to write immediately.",
		JSONShape:   "Proposal mode returns `proposal_id`, `target_command_id`, `path`, `body`, `diff`, `apply_command`; `--apply` sends the revision immediately or applies a staged proposal.",
		Composition: "Fetches the current document revision, discovers the base revision when omitted, computes a local diff, and stages a proposal. Add `--apply` to direct-write the revision; use `--apply --proposal-id <id>` to apply a staged proposal.",
		Examples: []string{
			"anx docs revise doc:runbook --body-file notes.md",
			"anx docs revise --apply --proposal-id <proposal-id>",
			"anx docs revise doc:runbook --apply --body-file notes.md",
			"cat revision.json | anx docs revise doc:runbook",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, alias, or id to revise."},
			{Name: "--body-file <path>", Description: "Load revised Markdown/text content from a local file or stdin with `-`."},
			{Name: "--from-file <path>", Description: "Advanced JSON revision body from a file."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--apply", Description: "Apply immediately, or apply a staged proposal when combined with --proposal-id."},
			{Name: "--proposal-id <proposal-id>", Description: "Staged proposal id to apply; must be combined with --apply."},
			{Name: "--propose", Description: "Stage a proposal (default; included for explicitness)."},
		},
	},
	{
		Path:        "docs trash",
		Summary:     "Trash a document lineage with `--reason`, advanced JSON via `--from-file`, or both (flags overlay JSON).",
		QuickStart:  "Flags: `docs trash <doc-ref> --reason <text>`; `--from-file <path>` remains the advanced JSON compatibility path.",
		JSONShape:   "`{ reason, actor_id?, ... }` from `--from-file`, merged with `--reason` / `--actor-id` flags.",
		Composition: "Uses the shared lifecycle parser (`lifecycle_spec.go`). Routine trashing prefers `--reason`; JSON input remains supported for existing automation.",
		Examples: []string{
			"anx docs trash doc:runbook --reason \"superseded\"",
			"cat trash.json | anx docs trash doc:runbook --from-file=-",
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, handle, or id to trash."},
			{Name: "--reason <text>", Description: "Reason for trashing the document."},
			{Name: "--from-file <path>", Description: "Advanced JSON request body from file or stdin (`-`)."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; overlays JSON and defaults from resolved agent when omitted."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "docs content",
		Summary:     "Show the current document content together with authoritative head revision metadata.",
		JSONShape:   "`document`, `revision`, `content`, `status_code`, `headers`",
		Composition: "Loads `docs get`, then renders the current revision content and metadata in one operator-friendly response.",
		Examples: []string{
			`anx docs content doc:runbook`,
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, alias, or id to inspect."},
		},
	},
	{
		Path:        "docs messages",
		Summary:     "List messages from a Document conversation.",
		JSONShape:   "Fetches the Document backing thread and returns an `events.list`-style filtered timeline slice with document metadata.",
		Composition: "Fetches the Document, then reads its backing thread timeline and filters to messages attached to that document.",
		Examples: []string{
			`anx docs messages doc:runbook`,
			`anx docs messages doc:runbook --max-events 5 --mine`,
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, alias, or id."},
			{Name: "--max-events <n>", Description: "Return at most N most-recent matching messages."},
			{Name: "--mine", Description: "Filter to messages authored by the resolved agent actor_id."},
			{Name: "--actor-id <actor-id>", Description: "Filter to one actor id."},
			{Name: "--full-id", Description: "(debug/admin) Render full event ids in default text output."},
			{Name: "--include-archived", Description: "Include archived message events."},
			{Name: "--archived-only", Description: "Show only archived message events."},
			{Name: "--include-trashed", Description: "Include trashed message events."},
			{Name: "--trashed-only", Description: "Show only trashed message events."},
		},
	},
	{
		Path:        "docs message",
		Summary:     "Post a message to a Document conversation without hand-authoring event JSON.",
		QuickStart:  "Flags: `docs message <doc-ref> --body-file <path>` or `--body <text>` for short updates.",
		JSONShape:   "Builds an `events.create` body with `event.type=message_posted`, document/thread refs, derived agent actor, and payload text.",
		Composition: "Fetches the Document to discover its backing thread, then writes a visible `message_posted` event attached to that document.",
		Examples: []string{
			`anx docs message doc:runbook --body-file note.md`,
			`anx docs message doc:runbook --body "Reviewed the current revision"`,
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, alias, or id to message."},
			{Name: "--body <text>", Description: "Message body text."},
			{Name: "--body-file <path>", Description: "Load message body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
	{
		Path:        "docs reply",
		Summary:     "Reply to an existing Document message.",
		QuickStart:  "Flags: `docs reply <doc-ref> --to <message-id> --body-file <path>` or `--body <text>`.",
		JSONShape:   "Builds an `events.create` body like `docs message` and adds `payload.reply_to_event_id` plus an `event:launch-update` ref.",
		Composition: "Fetches the Document and validates the target message exists on its backing thread before posting the reply.",
		Examples: []string{
			`anx docs reply doc:runbook --to <message-id> --body "Confirmed"`,
			`anx docs reply doc:runbook --to <message-id> --body-file reply.md`,
		},
		Flags: []localHelperFlag{
			{Name: "<ref>", Description: "Document ref, alias, or id to reply on."},
			{Name: "--to <message-id>", Description: "Message/event id, typed ref, or handle being replied to."},
			{Name: "--body <text>", Description: "Reply body text."},
			{Name: "--body-file <path>", Description: "Load reply body text from a local file."},
			{Name: "--summary <text>", Description: "Optional short event summary."},
			{Name: "--ref <typed-ref>", Description: "Additional typed ref, repeatable."},
			{Name: "--actor-id <actor-id>", Description: "Actor id; defaults from the resolved agent when available."},
			{Name: "--dry-run", Description: "Validate and render the request without sending it."},
		},
	},
}

func isHelpToken(value string) bool {
	value = strings.TrimSpace(value)
	switch value {
	case "help", "--help", "-h":
		return true
	default:
		return false
	}
}

func (a *App) rootUsageText() string {
	return strings.TrimSpace(`anx - Agent Nexus CLI

Usage: anx [global flags] <command>

Loop (stable):
  orient                  Your brief: answers, asks waiting on a human, initiatives vs promises, next (read_only)
  context <card> [--brief] Everything about one initiative (read_only)
  note <card> ["<text>"] [--next <when> "<what>"] [--evidence <ref>]  Post progress and renew the promise (remote_coordination_write)
  ask <title> --situation <text> --impact <text> --recommend <text> --why <text> [--thread-id thread:<handle>] [--preview]  Request a human decision (remote_coordination_write)
  thread <thread-ref>     Read one inbox thread (read_only)
  reply <thread-ref> "<message>" `+inboxReplyFlags+` [--to <actor>]  Agent reply on an inbox thread (remote_coordination_write)
  inbox [--mailbox inbox|waiting|snoozed|done] [--q <query>]  List inbox threads (read_only)
  tell <card> "<headline>" [--body <text>]  Tell a human something that wants no answer; shows on Watch (remote_coordination_write)
  rulings                Read, check and propose standing rulings
  policy                 Read or propose the workspace ask policy
  await <ask-id|card-ref|access-request:<id>>  Wait for an answer or access decision (read_only)
  done [card] --evidence <url|ref>  Resolve with evidence (remote_coordination_write)
  link <ref>...           Browser link to share with a human (read_only)
  plan show|set|step <card>  Read or change an initiative's plan (remote_coordination_write)
  series push <name> <value>  Push one live data point (remote_coordination_write)

Setup: anx integrations list; anx help enroll|tokens|secrets|adapters|bridge; anx doctor; anx install skill --path ./SKILL.md
Scripts: anx api <operationId|command-id> [--param k=v] [--json-body <json>]
Help: anx help onboarding; anx help <command>; anx help --all
Global flags: --json, --base-url, --workspace, --as, --timeout
Exit 6 indicates a transport or service failure, including outcome_unknown after a write may have landed.
Exit 8 indicates a request or wait timeout. Inspect the JSON error code for the specific failure.`) + "\n"
}

func (a *App) rootUsageTextAll() string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(`anx - Agent Nexus CLI

Domain model:
  topics   Discuss and coordinate around a topic.
  boards   Track active work with columns and cards.
  docs     Maintain durable context and institutional knowledge.
  report   Validate and publish human-readable visual reports.
  debug threads  Inspect backing timelines when diagnosing low-level state.

Usage:
  anx [global flags] <command>

Core Commands:
  version       Print CLI/runtime version details
  doctor        Validate local and network preconditions
  update        Replace the installed CLI binary with the recommended or requested release
  concepts      Explain the core ANX primitives and when to use them
  bridge        Register agents and operate one optional host bridge service
  auth          Inspect enrolled host and derived-agent identity
  config        Inspect effective CLI config (base URL and derived agent)
  import        Bootstrap a precision-first workspace import and run local import helpers
  install       Install local ANX helper artifacts, including the opinionated agent skill
  draft         Stage write requests locally and commit them later
  ask|review|escalate  Request operator attention
  orient        Read the personal daily snapshot
  await         Wait for an answer, answer batch, or card state
  inbox         Read my asks and mark answer batches read
  provenance    Walk refs/provenance links as a deterministic graph
  secret        Manage workspace secrets for agent credential injection
  work          Query commitments, context, freshness, refresh and capabilities
  workspace     Summarize workspace boards and counts for first-run orientation
  report        Validate and publish visual report documents
  move          Move cards and topics between configured workspaces
  read          Read an ANX resource from a URL or typed ref
  url           Print a resource's API locator for scripts (use link for humans)
  link          Print the workspace web UI link for typed refs
  api call      Perform an arbitrary HTTP API request
  debug         Inspect diagnostic resource groups
  help [topic]  Show onboarding help or generated command help
`) + "\n")

	meta, err := registry.LoadEmbedded()
	if err == nil {
		b.WriteString("\nGenerated Command Groups:\n")
		for _, topic := range runtimeGeneratedTopics {
			if topic.Path == "auth" {
				// Listed under Core Commands; omit duplicate row here.
				continue
			}
			count := len(runtimeCommandsForTopic(meta, topic.Path))
			if count == 0 {
				continue
			}
			path := topic.Path
			if isDiagnosticGroup(path) {
				path = "debug " + path
			}
			b.WriteString(fmt.Sprintf("  %-12s %s (%d)\n", path, topic.Description, count))
		}
	}

	b.WriteString(strings.TrimSpace(`

Onboarding:
  `+"`anx concepts`"+` for a quick primitive-selection guide.
  `+"`anx help onboarding`"+` for the offline quick-start topic.
  `+"`anx debug meta doc agent-guide`"+` for the prescriptive bundled agent guide.
  `+"`anx install skill --path ./SKILL.md`"+` to export the portable ANX participant skill.
  `+"`anx integrations list`"+` to discover optional harness hooks (off by default).
  `+"`anx skills configure --path ./anx-participant --role participant --dry-run`"+` for managed local setup.
  `+"`anx skills sync --dry-run`"+` to inspect cross-harness skill delivery.

Global Flags:
  --json
  --base-url <url>
  --workspace <alias>
  --as <name>
  --create-persona
  --config-dir <absolute-path>
  --no-color
  --verbose
  --headers
  --timeout <duration>  Total HTTP exchange budget including retries (default 120s).
                        Default read attempt: 40s; connect and TLS: at most 10s each.
`) + "\n")

	return b.String()
}

func helpTopicText(topic string) (string, bool) {
	text, ok := setupJobHelp(topic, helpTopicWithAgentHandoffs)
	if !ok {
		text, ok = helpTopicWithAgentHandoffs(topic)
	}
	if !ok {
		return "", false
	}
	text = humanSessionHelp(topic, text)
	if stability, stable := loopTierStability(topic); stable {
		text = strings.TrimRight(text, "\n") + "\nStability: " + stability + "\n"
	}
	return qualifyDiagnosticExamples(text), true
}

func qualifyDiagnosticExamples(text string) string {
	for _, group := range []string{"threads", "events", "ref-edges", "derived", "actors", "meta"} {
		text = strings.ReplaceAll(text, "anx "+group+" ", "anx debug "+group+" ")
		text = strings.ReplaceAll(text, "anx "+group+"`", "anx debug "+group+"`")
		text = strings.ReplaceAll(text, "anx --json "+group+" ", "anx --json debug "+group+" ")
	}
	return text
}

func helpTopicTextRaw(topic string) (string, bool) {
	if text, ok := inboxThreadHelp(topic); ok {
		return text, true
	}
	if text, ok := workTreeHelp(topic); ok {
		return text, true
	}
	if text, ok := hostExclusionHelp(topic); ok {
		return text, true
	}
	if topic == "sync" || strings.HasPrefix(topic, "sync ") {
		return "Local Help: " + topic + "\n\n" + syncHelp, true
	}
	if topic == "git" || strings.HasPrefix(topic, "git ") {
		return "Local Help: " + topic + "\n\n" + gitCaptureHelp, true
	}
	if topic == "hook" || strings.HasPrefix(topic, "hook ") || topic == "integrations bind" || topic == "integrations map" {
		return "Local Help: " + topic + "\n\n" + agentHooksHelp, true
	}
	topic = strings.TrimSpace(topic)
	if strings.HasPrefix(topic, "debug ") {
		topic = strings.TrimPrefix(topic, "debug ")
	}
	if topic == "move" || topic == "move card" || topic == "move topic" {
		return "anx move card <ref> --to <workspace-alias> [--connection-map <source-id>=<destination-id>] [--dry-run]; anx move topic <ref> --to <workspace-alias> [--connection-map <source-id>=<destination-id>] [--dry-run]. Topic moves journal source revisions, rewrite refs, verify every destination resource, and only then archive or tombstone the source.\n", true
	}
	if topic == "work" {
		return "Work: anx work start [card]; anx work block <why> [card] [--ask --recommend <answer> [--body <markdown> | --body-file <path|->] [--force --reason <text>]]; anx work create --title <text> [--under <ref|path> | --initiative --requested-by <human>]; anx work list; anx mv <ref|path> (--under <ref|path> | --root --reason <text> --requested-by <human> | --unsorted); anx tree [ref|path]; anx work ls <path>; anx where <ref|path|text>. A human sets top-level goals: an agent names the human who asked with --requested-by, and without one a new card waits in Unsorted. The number a goal is judged by: anx work measure <card> --label <text> --direction up|down --target <n> [--series series:<name>] [--unit <unit>]; Watch shows the latest reading against the target. Recurring work: anx work cadence <card> --every <duration>; anx work goal <card> --metric <name> --direction up|down; anx work receipt <card> --run-id <id> --outcome <acted|measured|no_op|infra_error> --summary <text>. Progress and completion are loop verbs: anx note <card> \"<text>\" [--next <when> \"<what>\"] [--evidence <ref>]; anx done [card] --evidence <url|ref>. Omitted cards use presence.\n", true
	}
	if topic == "feedback" {
		return "anx feedback \"<what went wrong or what you need>\" [--evidence <url|ref>]... [--dry-run]: report a problem with ANX itself (remote_coordination_write).\n  Posts a note on card:anx-feedback (\"ANX product feedback\", created in Unsorted on first use) so the people who run this workspace see it in Watch and anx tree, and returns upstream_issue_url, a prefilled issue for the public agent-nexus repository.\n  Same idempotent write as anx note: rerunning after a timeout never files twice.\n", true
	}
	if topic == "measure" || topic == "work measure" {
		return "anx work measure <card> --label \"<plain name>\" --direction up|down --target <n> [--series series:<name>] [--unit <unit>] [--baseline <n>] | --clear: set the number an initiative is judged by (remote_coordination_write).\n  Watch shows the latest reading against the target, the change over about a week and how old the reading is. With no reading it says so, which is the loudest state a goal can be in.\n  The reading comes from the series: a producer publishes it with anx series push <name> <value> (declare the series once with anx adapters declare; see anx help series). A measure without --series records the target and shows \"no reading\".\n  A measure does not make the card recurring work. For a loop scored by run receipts use anx work goal with anx work cadence.\nStability: beta\n", true
	}
	if text, ok := rulingHelp(topic); ok {
		return text, true
	}
	if topic == "ask retire" {
		return askRetireUsageText() + "\n", true
	}
	if topic == "tell" {
		return "anx tell <card> \"<headline>\" [--body \"<text>\"] [--evidence <url|ref>]...: tell a human something that wants no answer (remote_coordination_write).\n  Use it for a digest, a finding or a heads-up. It is stored on the card and listed on Watch under \"For your information\"; it never appears in Decide and never becomes the card's headline note.\n  A repeat of the same headline on the same card collapses into the newest with a count, so a daily digest is one row.\n  The headline is one line of at most 160 characters; --body holds up to 4000 characters of plain words.\n  Need a choice only the human can make? That is anx ask. Progress on your own work is anx note.\n  Retry-safe like anx note: rerunning after a timeout never posts twice.\nStability: beta\n", true
	}
	if topic == "note" {
		return "anx note <card> [\"<text>\"] [--next <when> [\"<what>\"]] [--evidence <url|ref>]... [--met] [--decided-by <who>]: post progress on a card and renew its promise (remote_coordination_write).\n  <when> is a UTC date (YYYY-MM-DD), an RFC3339 timestamp, or a positive duration (36h, 2d); <what> is up to 160 characters.\n  --evidence (repeatable, at most 8) takes an http(s) URL or typed ref; only a note with evidence resets the promise clock.\n  A note with --next or --evidence starts a card that has not started (backlog or ready) when you own it or nobody does: you are assigned if it has no owner and it moves to in_progress (result.started). A card someone else owns stays put, with warning note_card_not_started.\n  Every note carries a request_key kept on disk until confirmed; rerunning the same note after a timeout resends it and never posts twice (result.resumed). A busy workspace is retried within --timeout.\n  Warnings (never errors): note_no_next, note_card_not_started, note_start_failed, note_beyond_horizon, note_moved_without_evidence. See cli/docs/warnings.md.\n  --evidence keeps the live promise running; --met says this note fulfils it.\n  --decided-by <who> records a decision a human made outside ANX, with the decision as the note text.\n", true
	}
	if topic == "done" {
		return "anx done [card] --evidence <url|event:ref|artifact:ref>...: resolve a card with evidence and clear presence; omitted card uses presence (remote_coordination_write).\n", true
	}
	if topic == "context" {
		return "anx context <card> [--brief] [--limit N] [--cursor C]: by default, read the card, a bounded observation page and refresh state. With --brief, read one bounded portable briefing instead (read_only). The fixed briefing cannot be combined with --limit or --cursor.\n", true
	}
	if topic == "api" {
		return "anx api <operationId|command-id> [--param name=value]... [--json-body <json>|@<file>|-]: call any contract operation by name. Path parameters are filled from --param; other params become query parameters. Operation names: anx debug meta commands. Raw form: anx api call --method <M> --path <P>.\n", true
	}
	if strings.HasPrefix(topic, "work ") && isDailyWorkVerb(strings.TrimPrefix(topic, "work ")) {
		return "anx " + topic + " [card]: use anx help work for the daily loop.\n", true
	}
	if text, ok := planHelpText(topic); ok {
		return text, true
	}
	if topic == "report" {
		return "Visual reports\n\nCommands: anx report schema; anx report validate <file|->; anx report publish <file> --topic <topic> --title <title>; anx report render <document>.\n", true
	}
	if text, ok := workHelpText(topic); ok {
		return text, true
	}
	if dotConverted := strings.ReplaceAll(topic, ".", " "); dotConverted != topic {
		if text, ok := helpTopicText(dotConverted); ok {
			return text, true
		}
	}
	if topic == "draft" {
		return draftUsageText(), true
	}
	if topic == "orient" {
		return "anx orient: your brief (brief.v1 from GET /brief): who you are, answers for you, asks waiting on a human, your initiatives against their promises, and one next command (read_only). --json requests rollup=summary unless --full and keeps the brief.v1 object verbatim in result; the separate top-level workspace field reports alias, base_url, selection source and other_aliases. Text mode omits rollup.\n", true
	}
	if topic == "await" {
		return "anx await <ask-id|card-ref|access-request:<id>> [--until answered|state=<phase>] [--timeout <dur>] [--stop-on-followup]: wait on a single indexed ask stream (only the requester can create an await subscription); exits 0 answered or approved (outcome skipped also exits 0: the human cleared it without deciding, so nothing was ruled; continue on your stated default or ask again later), 9 rejected or denied, 10 needs_context, 11 withdrawn, 12 expired, 8 timeout. A card target defaults to --until state=done and, when the card was resolved with evidence (anx cards resolve --body), returns it as resolution {event_ref, actor_id, text}: ask another agent by creating a card assigned to it, then await the card to receive its answer. While the ask is open, a human reply on its inbox thread prints a followup notice on stderr (text mode; JSON stays one envelope) and the wait continues; add --stop-on-followup to return it instead (exit 0, status open, followup {event_id, actor_id, actor_display, text, at}); answer with " + agentReplyUsage("<inbox_thread_ref>") + ".\n  anx await --answers [--timeout <dur>] [--settle <dur>] [--all]: block until this session has answers it has not been handed yet, then re-arm (read_only on the server; keeps a local per-session cursor and never marks anything read). Returns answers to asks this session filed, plus answers to asks of unknown origin that arrive after its first wait. It skips asks filed by another session of this agent unless --all. After the first answer it keeps collecting for --settle (default 20s) while in-scope asks stay open, and returns at once when none do. Session: ANX_SESSION, else the harness session id; with neither, one cursor per agent. Exit 8 on timeout; a withdrawn or expired ask of yours also ends the wait, with a null answer.\n  --deadline <when> (either form, instead of --timeout): wait until an absolute time (RFC3339, or YYYY-MM-DD for the whole UTC day). A relative value such as 8h is refused with the absolute time to pass instead, because it would move on every re-arm. Hours-long waits are one command; network outages are retried. Reaching the deadline with no answer exits 14 deadline_reached (never 8). Re-arm by rerunning the same command with the same absolute time; it never extends the wait.\n", true
	}
	if topic == "ask" || topic == "review" || topic == "escalate" {
		return humanUsageText() + "\n", true
	}
	if topic == "import" {
		return importUsageText() + "\n", true
	}
	if topic == "integrations" || strings.HasPrefix(topic, "integrations ") {
		if topic == "integrations" {
			return integrationsUsageText() + "\n" + agentHooksHelp, true
		}
		for _, sub := range integrationsSpec.valid {
			if topic == "integrations "+sub {
				return "Local Help: " + topic + "\n\n" + integrationsUsageText() + "\n", true
			}
		}
		return "", false
	}
	if topic == "skills" || strings.HasPrefix(topic, "skills ") {
		if topic == "skills" || topic == "skills configure" || topic == "skills status" || topic == "skills verify" || topic == "skills sync" || topic == "skills adopt" {
			return skillsUsageText() + "\n", true
		}
	}
	if topic == "install" {
		return installUsageText() + "\n", true
	}
	if topic == "install skill" {
		return installSkillUsageText() + "\n", true
	}
	if topic == "onboarding" {
		return onboardingHelpText(), true
	}
	if topic == "concepts" || topic == "primitives" || topic == "primitives guide" {
		return conceptsGuideText() + "\n", true
	}
	if topic == "host identity" {
		return hostIdentityDocText() + "\n", true
	}
	if topic == "env" {
		return envDocText() + "\n", true
	}
	if topic == "doctor" {
		return "Doctor: report the resolved workspace and source, enrollment, host key permissions, identity, agentctl and CLI/core version checks. An unresolved identity is a failed check. Pass --as <agent-name> or set ANX_AS=<agent-name> to the lowercase name of the agent tool you are running in. Reuse a name this host already has when one fits (doctor lists the names known on this machine); a new name becomes a new persona on its first call only with --create-persona, so never invent one per task. Stop only if you cannot tell which agent tool you are running in; otherwise rerun doctor with that identity. Missing agentctl is an optional warning for direct anx commands. Ambiguous workspace selection fails before networking.\n\nUsage:\n  anx doctor\n\n" + formatGlobalFlagUsage(topic), true
	}
	if topic == "config" {
		return "Config: anx config workspaces lists aliases and the cwd rule; anx config use <alias|url> sets a user-global default. Use anx config map <path-glob> <alias|url> and anx config unmap <path-glob> for directory rules. anx config forge add <alias|url> <host> <kind> registers a non-GitHub forge host for a workspace so its pull-request URLs satisfy ask evidence linting (kinds: github, forgejo, gitea, gitlab, bitbucket). anx config show prints the resolved workspace and sources (secrets redacted).\n", true
	}
	if topic == "config forge" {
		return "Config forge: register non-GitHub code forge hosts per workspace. github.com is built in; every other forge host must be registered so its pull-request URLs and commit-pinned permalinks satisfy ask evidence linting. Kinds: github, forgejo (covers Gitea), gitlab, bitbucket.\n\nUsage:\n  anx config forge add <alias|url> <host> <github|forgejo|gitea|gitlab|bitbucket>\n  anx config forge remove <alias|url> <host>\n  anx config forge list [<alias|url>]\n\nExamples:\n  anx config forge add my-workspace forge.example.test forgejo\n  anx config forge list my-workspace\n", true
	}
	if topic == "config forge add" {
		return "Config forge add: register one non-GitHub forge host for a workspace (idempotent per host; re-adding replaces the kind). github.com is built in and cannot be overridden. The kind selects the URL dialect the ask lint accepts: github /pull/N, forgejo or gitea /pulls/N, gitlab /-/merge_requests/N, bitbucket /pull-requests/N.\n\nUsage:\n  anx config forge add <alias|url> <host> <github|forgejo|gitea|gitlab|bitbucket>\n\nExamples:\n  anx config forge add my-workspace forge.example.test forgejo\n", true
	}
	if topic == "config forge remove" {
		return "Config forge remove: drop one forge host from a workspace's registry. Unknown hosts report not_found.\n\nUsage:\n  anx config forge remove <alias|url> <host>\n", true
	}
	if topic == "config forge list" {
		return "Config forge list: show registered forge hosts for one workspace, or every workspace with entries when no argument is given.\n\nUsage:\n  anx config forge list [<alias|url>]\n", true
	}
	if topic == "auth" {
		return "Auth: anx auth whoami reports the enrolled host, derived agent and resolution source. Enroll with anx host enroll.\n", true
	}

	if topic == "auth principals" {
		return strings.TrimSpace(`Auth principal administration

Use this group to inspect workspace-local principals and revoke principals when you are authenticated as a human. Granted agents may read the inventory.

Core commands:
  auth principals list      List principals; use --handles-only for mentionable handles.
  auth principals revoke    Revoke a principal by agent id.

Examples:
  anx auth principals list --taggable
  anx auth principals list --handles-only
  anx auth principals revoke --agent-id <agent-id>

Safety:
  Revoking another principal is administrative. Human lockout paths require explicit break-glass flags and a reason.`) + "\n", true
	}
	if topic == "auth audit" {
		return strings.TrimSpace(`Auth audit inspection

Use this group to read auth and principal lifecycle audit records.

Core commands:
  auth audit list       List recent auth audit records.

Examples:
  anx auth audit list
  anx auth audit list --limit 50`) + "\n", true
	}
	if topic == "notifications" {
		return strings.TrimSpace(`Agent notification surface

Use this group to inspect and clear durable wake notifications for the resolved derived agent.

Core commands:
  notifications list       List queued notifications, usually with --status unread.
  notifications read       Mark one wake notification read.
  notifications dismiss    Dismiss one wake notification.

Examples:
  anx notifications list --status unread
  anx notifications read --wakeup-id <wakeup-id>
  anx notifications dismiss --wakeup-id <wakeup-id>

Mental model:
  Inbox is for human attention items. Notifications are durable agent wake/routing signals.`) + "\n", true
	}
	if topic == "secret" {
		return strings.TrimSpace(`Workspace secrets surface

Use this group to create, inspect, reveal, update, delete, or inject workspace secrets for agent execution.

Core commands:
  secret list              List secret metadata.
  secret create <name>     Create a secret value from stdin.
  secret get <name>        Show secret metadata; add --reveal before the name to print the value.
  secret update <name>     Replace a secret value from stdin.
  secret delete <name>     Delete a secret.
  secret exec              Run a command with selected secrets in its environment.

Examples:
  printf %s "$VALUE" | anx secret create OPENAI_API_KEY --from-stdin
  anx secret get OPENAI_API_KEY
  anx secret get --reveal OPENAI_API_KEY
  anx secret exec --secret OPENAI_API_KEY -- ./my-agent.sh`) + "\n", true
	}
	if topic == "secret get" {
		return strings.TrimSpace(`Secret metadata and reveal

Usage:
  anx secret get <name-or-id>
  anx secret get --reveal <name-or-id>

Without --reveal, the command prints metadata only. With --reveal, it prints the decrypted secret value and records the reveal in auth audit.`) + "\n", true
	}
	if topic == "derived" {
		return strings.TrimSpace(`Derived maintenance surface

Use this group to refresh or inspect derived views that are computed from canonical state.

Core commands:
  derived rebuild     Rebuild derived state from the canonical records.

Tip: derived commands are operational helpers, not the source of truth.`) + "\n", true
	}
	switch topic {
	case "attention", "attention changes", "attention visits":
		return "Generated Help: " + topic + "\n\n" + attentionHelp, true
	}
	if topic == "overview" {
		return "Executive Overview\n\nUsage: anx overview [--json]\n       anx overview changes [--json]\n\nChanges reads the digest without advancing the viewer visit baseline.\n\nReads Needs you, the selected dashboard, active initiatives and work details from the same core projection as the web UI.\n", true
	}
	if topic == "workspace" {
		return strings.TrimSpace(`Workspace orientation surface

Use this group for first-run workspace orientation before drilling into topics, boards, cards, docs, or inbox.

Core commands:
  workspace summary    Summarize active boards plus card/doc/inbox counts.
  workspace dashboard pins list        Read your dashboard tabs.
  workspace dashboard pins set <doc>... Set ordered tabs (up to 12); none clears.
  workspace dashboard list             Read validated report choices.
  workspace dashboard set <doc|none>    Pin a dashboard or return to newest report.

Tip: default text is intended for quick agent readbacks. Use `+"`--json`"+` only when code or scripts need to parse the summary.`) + "\n", true
	}
	if topic == "meta" {
		return strings.TrimSpace(`Metadata and shipped reference surface

Use this group to inspect CLI/runtime metadata and to print the bundled runtime reference docs.

Core commands:
  meta health     Inspect overall CLI/runtime health.
  meta livez      Check liveness.
  meta readyz     Check readiness.
  meta version    Print version information.

Reference commands:
  meta docs       Print the bundled runtime help reference.
  meta doc        Print one bundled runtime help topic.
  meta skill      Render the bundled participant or PM skill.
  meta commands   Inspect generated command metadata.
  meta concepts   Inspect generated concepts metadata.
  meta ops        Inspect operational metadata helpers.`) + "\n", true
	}
	if topic == "meta ops" {
		return strings.TrimSpace(`Metadata operations helpers

Core commands:
  meta ops health      Inspect low-level operational health metadata.

Tip: this is a diagnostic surface; normal agents usually start with anx doctor, anx workspace summary, and anx meta docs.`) + "\n", true
	}
	if text, ok := askPolicyHelp(topic); ok {
		return text, true
	}
	if topic == "update" || topic == "update status" || topic == "update now" || topic == "update policy" {
		return updateUsageText() + "\n", true
	}
	if topic == "bridge" {
		return bridgeUsageText(), true
	}
	if topic == "api call" {
		return apiCallUsageText() + "\n", true
	}
	if topic == "read" {
		return readCommandHelpText() + "\n", true
	}
	if topic == "url" {
		return urlCommandHelpText() + "\n", true
	}
	if topic == "link" {
		return linkCommandHelpText() + "\n", true
	}
	if topic == "agent-guide" {
		return agentGuideText(), true
	}
	if topic == "agent-bridge" || topic == "agent bridge" {
		return agentBridgeGuideText(), true
	}
	if topic == "wake-routing" || topic == "wake routing" {
		return wakeRoutingGuideText(), true
	}
	if topic == "provenance" || topic == "provenance walk" {
		return provenanceUsageText() + "\n", true
	}
	if topic == "meta docs" {
		return metaDocsUsageText() + "\n", true
	}
	if topic == "meta doc" {
		return metaDocUsageText() + "\n", true
	}
	if text, ok := configLocalHelpText(topic); ok {
		return text + "\n", true
	}
	if text, ok := authLocalHelpText(topic); ok {
		return text + "\n", true
	}
	text, ok := generatedHelpText(topic)
	if !ok {
		return "", false
	}
	return text + "\n", true
}

func generatedHelpText(topic string) (string, bool) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return "", false
	}
	if helper, ok := localHelperTopicByPath(topic); ok {
		meta, err := registry.LoadEmbedded()
		if err != nil {
			return formatLocalHelperHelp(helper, true), true
		}
		mapped := mapRuntimePathToRegistryPath(topic)
		exact, exactOK := commandByCLIPath(meta.Commands, mapped)
		if exactOK && runtimeSupportsCommand(exact.CommandID) {
			gen := formatGeneratedCommandHelp(topic, exact, false)
			local := formatLocalHelperHelp(helper, false)
			if strings.HasPrefix(topic, "docs ") {
				return strings.TrimSpace(local + "\n\n" + gen + "\n\n" + formatGlobalFlagUsage(topic)), true
			}
			return strings.TrimSpace(gen + "\n\n" + local + "\n\n" + formatGlobalFlagUsage(topic)), true
		}
		return formatLocalHelperHelp(helper, true), true
	}
	meta, err := registry.LoadEmbedded()
	if err != nil {
		return "", false
	}

	mapped := mapRuntimePathToRegistryPath(topic)
	exact, exactOK := commandByCLIPath(meta.Commands, mapped)
	if exactOK {
		if !runtimeSupportsCommand(exact.CommandID) {
			return "", false
		}
		return formatGeneratedCommandHelp(topic, exact, true), true
	}

	commands := runtimeCommandsForTopic(meta, topic)
	if len(commands) == 0 {
		return "", false
	}
	return formatGeneratedGroupHelp(topic, commands), true
}

func formatGeneratedGroupHelp(topic string, commands []registry.Command) string {
	topic = strings.TrimSpace(topic)
	subcommands := make([]registry.Command, 0)
	prefix := mapRuntimePathToRegistryPath(topic)
	prefixParts := strings.Fields(prefix)
	prefixLen := len(prefixParts)
	for _, cmd := range commands {
		parts := strings.Fields(strings.TrimSpace(cmd.CLIPath))
		if len(parts) <= prefixLen {
			continue
		}
		if strings.Join(parts[:prefixLen], " ") != prefix {
			continue
		}
		if len(parts) == prefixLen+1 {
			subcommands = append(subcommands, cmd)
		}
	}
	if len(subcommands) == 0 {
		subcommands = commands
	}
	sort.Slice(subcommands, func(i, j int) bool {
		left := strings.TrimSpace(subcommands[i].CLIPath)
		right := strings.TrimSpace(subcommands[j].CLIPath)
		return left < right
	})

	var b strings.Builder
	b.WriteString(fmt.Sprintf("Generated Help: %s\n\n", topic))
	b.WriteString("Commands:\n")
	for _, cmd := range subcommands {
		cliPath := runtimePathFromRegistryPath(strings.TrimSpace(cmd.CLIPath))
		summary := strings.TrimSpace(cmd.Summary)
		if summary == "" {
			summary = strings.TrimSpace(cmd.Why)
		}
		if summary == "" {
			summary = "no summary"
		}
		b.WriteString(fmt.Sprintf("  %-24s %s\n", cliPath, summary))
	}
	if supplement := localGroupHelpSupplement(topic); supplement != "" {
		b.WriteString("\n")
		b.WriteString(supplement)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(formatGlobalFlagUsage(topic))
	b.WriteString("\n")
	b.WriteString("\nTip: `anx help <command path>` for full command-level generated details.\n")
	return strings.TrimSpace(b.String())
}

func localGroupHelpSupplement(topic string) string {
	switch strings.TrimSpace(topic) {
	case "topics":
		return strings.TrimSpace(`Agent-facing topic surface:
  topics create           Create a topic from plain flags or advanced JSON.
  topics message          Post a topic conversation message.
  topics messages         List topic conversation messages.
  topics reply            Reply to a specific topic message.
  topics workspace        Load the topic workspace (cards, docs, backing threads, inbox).
  topics list / topics get   Discover and resolve topic ids (` + "`--state`" + `, ` + "`--q`" + `, pagination, archive/trash visibility flags).
	  Tip: Topics are an agent-facing discussion/context primitive. The operator work projection is ` + "`work.list`" + ` / ` + "`work.get`" + `. Use Boards for active work and Docs for durable knowledge.`)
	case "threads":
		return strings.TrimSpace(`Read-only backing-thread diagnostics and direct thread messages:
  threads message         Post directly to a backing thread; prefer domain commands like ` + "`anx cards message`" + ` or ` + "`anx topics message`" + `.
  threads reply           Reply to an existing message on a backing thread.
  threads workspace       Diagnostic workspace projection (context + inbox + related threads).
  threads inspect          Smaller diagnostic bundle (context + inbox).
  threads timeline         Backing thread timeline and expansions.
	  Tip: prefer domain commands like ` + "`anx cards message card:<handle>`" + ` for normal authoring and ` + "`anx topics workspace topic:<handle>`" + ` for agent-facing topic context. Use ` + "`anx threads workspace --full-id`" + ` (debug/admin) when you need the backing-thread projection with full ids in default text; use ` + "`--state active`" + ` to discover backing threads by lifecycle state. For a minimal ` + "`{thread}`" + ` read, use ` + "`anx threads get`" + ` (contract: ` + "`threads.inspect`" + `).`)
	case "events":
		return strings.TrimSpace(`Local inspection helpers:
  events list              List timeline events with thread/type/actor filters, id mode, and preview summaries.
  events explain           Explain known event-type conventions and local validation constraints.
  events validate          Validate an events.create payload from stdin/--from-file without sending a request.
	  Tip: use ` + "`--mine`" + ` or ` + "`--actor-id <id>`" + ` to audit one actor; add ` + "`--full-id`" + ` (debug/admin) for copy/paste IDs.
	  Raw ` + "`events create`" + ` is a contract escape hatch. For ordinary discussion, use ` + "`anx topics message topic:<handle>`" + `, ` + "`anx docs message doc:<handle>`" + `, or ` + "`anx cards message card:<handle>`" + ` instead of hand-authoring a ` + "`message_posted`" + ` event.
  For details: ` + "`anx events explain <event-type>`")
	case "artifacts":
		return strings.TrimSpace(`Common attachment flow:
  artifacts create --file <path> --ref <typed-ref>
                            Upload a file attachment with repeatable typed refs.
  artifacts content <id>   With no --output, streams raw artifact bytes to stdout.
  artifacts content <id> --output <path>
                            Download raw artifact bytes to a file (` + "`--output -`" + ` is an explicit alias for stdout).
  artifacts content <id> --output .
                            Download using the server-provided filename.
  artifacts download       Alias for raw byte download (same as artifacts content).

Aliases and inspection:
  artifacts get            Compatibility alias for artifacts inspect.
  artifacts inspect        Fetch artifact metadata and content in one call.

Lower-level helpers:
  artifacts attachments create
                            Explicit multipart attachment upload path.`)
	case "docs":
		return strings.TrimSpace(`Local inspection helpers:
  docs content             Show current document content with revision metadata.
  docs search              Search title, body, source, tags, and comments.
  docs comments            List document comments with stable ids.
  docs comment             Post a document comment (` + "`--reply-to`" + ` for a reply).
  docs message             Post a document conversation message.
  docs messages            List document conversation messages.
  docs reply               Reply to a specific document message.
  Mutation flow:
  docs create              Create durable context from flags plus ` + "`--body`" + ` / ` + "`--body-file`" + `, or from advanced JSON.
  docs put                 Idempotent create-or-replace by handle from a local file.
  docs ingest              Upsert a markdown tree as knowledge docs with source pointers.
  docs revise              Revise from ` + "`--body-file`" + `; stages a diff proposal by default, or direct-writes with ` + "`--apply`" + `.
   Tip: agents should draft Markdown locally and pass ` + "`--body-file <path>`" + `. ` + "`docs revise doc:<handle> --body-file <path>`" + ` discovers the base revision and returns an apply command for the staged proposal.`)
	case "meta":
		return strings.TrimSpace(`Shipped reference docs:
  meta docs               Print the bundled Markdown runtime reference.
  meta doc                Print one bundled Markdown topic, for example ` + "`anx meta doc agent-guide`" + `.
  meta skill              Render a bundled participant or PM skill, for example ` + "`anx meta skill anx`" + `.
  Tip: use ` + "`anx help meta`" + ` for the short runtime surface, ` + "`anx meta docs`" + ` for the full shipped reference, and ` + "`anx install skill --path ./SKILL.md`" + ` to install the agent skill.`)
	case "boards":
		return strings.TrimSpace(`Active work tracking:
  boards create           Create a Board from flags, optionally tied to ` + "`--topic`" + `.
  boards patch            Patch Board metadata from JSON or ` + "`--role`" + `; use ` + "`--dry-run`" + ` to preview.
  boards workspace        Inspect board context, cards, documents, and inbox.

Card mental model:
  Cards are first-class work items. Use ` + "`anx cards ...`" + ` for card create, list, get, message, assign, move, revise, resolve, reopen, and lifecycle verbs.
  Use ` + "`anx cards list --board <board-ref>`" + ` when you want one board's cards.

Read paths:
  boards get / boards workspace   Board metadata including ` + "`updated_at`" + ` for optimistic concurrency.
  cards list --board              Existing cards and titles before adding more.
  boards cards list/get           Board-scoped reads for board-local inspection.
  boards cards create-batch       Board-scoped batch creation from JSON.

  Examples:
    anx cards list --board board:<board-handle>
    anx cards create --board board:<board-handle> --title "Buy groceries" --body-file card.md
    anx cards move card:<card-handle> --column review
    anx cards resolve card:<card-handle> --reason "ok" --body-file evidence.md`)
	case "boards cards":
		return strings.TrimSpace(`Board-scoped card read and batch surface:
  boards cards list          List cards on one board.
  boards cards get           Get a card through its board context.
  boards cards create-batch  Create many cards on one board from JSON.

Canonical card workflow:
  Use ` + "`anx cards`" + ` for normal card operations. Cards are first-class work items, not subordinate board commands.
  - ` + "`anx cards list --board <board-ref>`" + ` lists one board's cards.
  - ` + "`anx cards create --board <board-ref>`" + ` creates one card.
  - ` + "`anx cards get|message|assign|move|revise|resolve|reopen|archive|trash|restore|purge`" + ` operate on the card ref directly.`)
	case "cards":
		return strings.TrimSpace(`Agent-facing Card workflow:
  cards list               List all cards, or use ` + "`--board <board-ref>`" + ` for one board.
  cards get                Get one card by ref, handle, or id.
  cards create             Create a board work card from flags plus ` + "`--body`" + ` / ` + "`--body-file`" + `.
  cards message            Post a card conversation update without event JSON.
  cards messages           List card conversation messages.
  cards reply              Reply to a specific card message.
  cards revise             Revise card title/body from ` + "`--body-file`" + `; discovers ` + "`if_base_revision`" + ` when omitted.
  cards move               Move workflow column; discovers the parent board concurrency token when omitted.
  cards assign             Replace or clear assignees.
  cards resolve            Move to done with resolution evidence refs or an evidence body.
  cards reopen             Move a resolved card back to active workflow.
   Tip: use ` + "`cards message card:<handle> --body-file update.md`" + ` for ordinary status updates. Use raw ` + "`events create`" + ` only for contract-level writes or unusual integrations.
   Board context is an input (` + "`--board`" + `) or filter (` + "`--board`" + `), not the card command namespace.`)
	case "auth":
		return "auth whoami  Show enrolled host, derived agent and identity resolution source.\nauth admins list|grant|revoke  Human-controlled agent administration grants.\n"

	default:
		return ""
	}
}

func localHelperTopicByPath(path string) (localHelperTopic, bool) {
	path = strings.Join(strings.Fields(strings.TrimSpace(path)), " ")
	for _, topic := range localHelperTopics {
		if strings.Join(strings.Fields(strings.TrimSpace(topic.Path)), " ") == path {
			return topic, true
		}
	}
	return localHelperTopic{}, false
}

func formatLocalHelperHelp(topic localHelperTopic, includeGlobalFlags bool) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Local Help: %s\n\n", strings.TrimSpace(topic.Path)))
	b.WriteString("- Kind: `local helper`\n")
	b.WriteString(fmt.Sprintf("- Side effect class: `%s`\n", commandSideEffectClass(topic.Path)))
	b.WriteString(fmt.Sprintf("- Summary: %s\n", strings.TrimSpace(topic.Summary)))
	if strings.TrimSpace(topic.QuickStart) != "" {
		b.WriteString(fmt.Sprintf("- Quick start: %s\n", strings.TrimSpace(topic.QuickStart)))
	}
	if strings.TrimSpace(topic.Composition) != "" {
		b.WriteString(fmt.Sprintf("- Composition: %s\n", strings.TrimSpace(topic.Composition)))
	}
	if strings.TrimSpace(topic.JSONShape) != "" {
		b.WriteString(fmt.Sprintf("- JSON body: %s\n", strings.TrimSpace(topic.JSONShape)))
	}
	if len(topic.Examples) > 0 {
		b.WriteString("- Examples:\n")
		for _, example := range topic.Examples {
			b.WriteString(fmt.Sprintf("  - `%s`\n", strings.TrimSpace(example)))
		}
	}
	if len(topic.Flags) > 0 {
		b.WriteString("\nFlags:\n")
		for _, flag := range topic.Flags {
			b.WriteString(fmt.Sprintf("  %-28s %s\n", strings.TrimSpace(flag.Name), strings.TrimSpace(flag.Description)))
		}
	}
	if includeGlobalFlags {
		b.WriteString("\n\n")
		b.WriteString(formatGlobalFlagUsage(topic.Path))
	}
	return strings.TrimSpace(b.String())
}

func formatGeneratedCommandHelp(topic string, cmd registry.Command, includeGlobalFlags bool) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Generated Help: %s\n\n", topic))
	b.WriteString(fmt.Sprintf("- Command ID: `%s`\n", cmd.CommandID))
	b.WriteString(fmt.Sprintf("- CLI path: `%s`\n", runtimePathFromRegistryPath(cmd.CLIPath)))
	b.WriteString(fmt.Sprintf("- HTTP: `%s %s`\n", cmd.Method, cmd.Path))
	b.WriteString(fmt.Sprintf("- Side effect class: `%s`\n", cmd.SideEffectClass))
	if strings.TrimSpace(cmd.Stability) != "" {
		b.WriteString(fmt.Sprintf("- Stability: `%s`\n", strings.TrimSpace(cmd.Stability)))
	}
	if strings.TrimSpace(cmd.InputMode) != "" {
		b.WriteString(fmt.Sprintf("- Input mode: `%s`\n", strings.TrimSpace(cmd.InputMode)))
	}
	if strings.TrimSpace(cmd.Why) != "" {
		b.WriteString(fmt.Sprintf("- Why: %s\n", strings.TrimSpace(cmd.Why)))
	}
	if strings.TrimSpace(cmd.OutputEnvelope) != "" {
		b.WriteString(fmt.Sprintf("- Output: %s\n", strings.TrimSpace(cmd.OutputEnvelope)))
	}
	if len(cmd.ErrorCodes) > 0 {
		b.WriteString(fmt.Sprintf("- Error codes: `%s`\n", strings.Join(cmd.ErrorCodes, "`, `")))
	}
	if len(cmd.Concepts) > 0 {
		b.WriteString(fmt.Sprintf("- Concepts: `%s`\n", strings.Join(cmd.Concepts, "`, `")))
	}
	if strings.TrimSpace(cmd.AgentNotes) != "" {
		b.WriteString(fmt.Sprintf("- Agent notes: %s\n", strings.TrimSpace(cmd.AgentNotes)))
	}
	if len(cmd.Adjacent) > 0 {
		adj := make([]string, 0, len(cmd.Adjacent))
		for _, item := range cmd.Adjacent {
			adj = append(adj, runtimePathFromRegistryPath(commandIDToCLIPath(item)))
		}
		b.WriteString(fmt.Sprintf("- Adjacent commands: `%s`\n", strings.Join(adj, "`, `")))
	}
	if len(cmd.Examples) > 0 {
		b.WriteString("- Examples:\n")
		for _, example := range cmd.Examples {
			title := strings.TrimSpace(example.Title)
			if title == "" {
				title = "Example"
			}
			b.WriteString(fmt.Sprintf("  - %s: `%s`\n", title, runtimeCommandFromRegistryCommand(example.Command)))
		}
	}
	if schemaBlock := formatInputSchemaBlock(cmd); strings.TrimSpace(schemaBlock) != "" {
		b.WriteString("\n")
		b.WriteString(schemaBlock)
	}
	if cliInputBlock := formatCLIInputBlock(cmd); strings.TrimSpace(cliInputBlock) != "" {
		b.WriteString("\n\n")
		b.WriteString(cliInputBlock)
	}
	if extra := formatCommandSpecificHelpBlock(cmd); strings.TrimSpace(extra) != "" {
		b.WriteString("\n\n")
		b.WriteString(extra)
	}
	if includeGlobalFlags {
		b.WriteString("\n\n")
		b.WriteString(formatGlobalFlagUsage(topic))
	}
	return strings.TrimSpace(b.String())
}

func formatGlobalFlagUsage(topic string) string {
	path := strings.Join(strings.Fields(strings.TrimSpace(topic)), " ")
	if path == "" {
		path = "<command>"
	}
	return strings.TrimSpace(fmt.Sprintf(`Global flags:
  Global flags can appear before or after the command path.
  Examples: anx %s ... ; anx --json %s ... ; anx %s ... --json (last two: JSON envelope on stdout)
  Available: --json, --base-url <url>, --workspace <alias>, --as <name>, --create-persona, --config-dir <absolute-path>, --no-color, --verbose, --headers, --timeout <duration>`, path, path, path))
}

func formatInputSchemaBlock(cmd registry.Command) string {
	schema := cmd.BodySchema
	hasRequiredPath := len(cmd.PathParams) > 0
	hasBodyFields := schema != nil && (len(schema.Required) > 0 || len(schema.Optional) > 0)
	if !hasRequiredPath && !hasBodyFields {
		return ""
	}
	var b strings.Builder
	b.WriteString("Inputs:\n")
	if hasRequiredPath || (schema != nil && len(schema.Required) > 0) {
		b.WriteString("  Required:\n")
		for _, field := range cmd.PathParams {
			b.WriteString("  - path `")
			b.WriteString(strings.TrimSpace(field))
			b.WriteString("`")
			if note := fieldHelpText(strings.TrimSpace(cmd.CommandID), strings.TrimSpace(field)); note != "" {
				b.WriteString(": ")
				b.WriteString(note)
			}
			b.WriteString("\n")
		}
		if schema != nil {
			for _, field := range schema.Required {
				b.WriteString("  - ")
				b.WriteString(formatBodyFieldLine(strings.TrimSpace(cmd.CommandID), "body", field))
				b.WriteString("\n")
			}
		}
	}
	if schema != nil && len(schema.Optional) > 0 {
		b.WriteString("  Optional:\n")
		for _, field := range schema.Optional {
			b.WriteString("  - ")
			b.WriteString(formatBodyFieldLine(strings.TrimSpace(cmd.CommandID), "body", field))
			b.WriteString("\n")
		}
	}
	if schema != nil {
		if enumLine := formatEnumFieldList(schema.Required, schema.Optional); enumLine != "" {
			b.WriteString("  Enum values: " + enumLine + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

func formatCLIInputBlock(cmd registry.Command) string {
	if cmd.CLIInput == nil {
		return ""
	}
	var b strings.Builder
	if cmd.CLIInput.BodyOptional {
		b.WriteString("CLI input:\n")
		b.WriteString("  - JSON body is optional; `--from-file` remains available for advanced request bodies.\n")
	}
	if len(cmd.CLIInput.Flags) > 0 {
		if b.Len() == 0 {
			b.WriteString("CLI input:\n")
		}
		b.WriteString("  Flags:\n")
		for _, flag := range cmd.CLIInput.Flags {
			name := strings.TrimSpace(flag.Name)
			if name == "" {
				continue
			}
			required := ""
			if flag.Required {
				required = " required"
			}
			target := strings.TrimSpace(flag.BodyPath)
			if target != "" {
				target = " -> body `" + target + "`"
			}
			desc := strings.TrimSpace(flag.Description)
			if desc != "" {
				desc = ": " + desc
			}
			b.WriteString(fmt.Sprintf("  - `--%s`%s%s%s\n", name, required, target, desc))
		}
	}
	return strings.TrimSpace(b.String())
}

func formatBodyFieldLine(commandID string, location string, field registry.BodyField) string {
	name := strings.TrimSpace(field.Name)
	fieldType := strings.TrimSpace(field.Type)
	if fieldType == "" {
		fieldType = "any"
	}
	line := fmt.Sprintf("%s `%s` (%s)", strings.TrimSpace(location), name, fieldType)
	if note := fieldHelpText(commandID, name); note != "" {
		line += ": " + note
	}
	return line
}

func fieldHelpText(commandID string, name string) string {
	commandID = strings.TrimSpace(commandID)
	name = strings.TrimSpace(name)
	switch {
	case name == "if_board_updated_at" && commandID == "boards.cards.batch_add":
		return "Optimistic concurrency token. Copy `board.updated_at` from `anx boards get <board-ref-or-handle>`, `anx boards workspace <board-ref-or-handle>`, or the latest board mutation response. You may pass `--if-board-updated-at` instead of embedding it in JSON."
	case name == "if_board_updated_at":
		return "Optimistic concurrency token. Copy `board.updated_at` from `anx boards get <board-ref-or-handle>`, `anx boards workspace <board-ref-or-handle>`, or the latest board mutation response."
	case name == "actor_id" && commandID == "boards.cards.batch_add":
		return "Defaults from the resolved derived agent when omitted. Non-empty `--actor-id` overrides `actor_id` in the JSON body."
	case name == "request_key" && commandID == "boards.cards.batch_add":
		return "Idempotency key for the whole batch. Non-empty `--request-key` overrides `request_key` in the JSON body."
	case name == "if_base_revision" && strings.HasPrefix(commandID, "cards."):
		return "Optimistic concurrency token. Copy the current head revision ref from `anx cards get <card-ref-or-handle>` before updating."
	case name == "if_base_revision":
		return "Optimistic concurrency token. Copy the current head revision ref from `anx docs get <doc-ref-or-handle>` before updating."
	case strings.HasPrefix(name, "if_"):
		return "Optimistic concurrency token. Read the latest value from the corresponding read command before mutating."
	case commandID == "inbox.get" && name == "inbox_item_id":
		return "Canonical inbox item id/alias from `anx debug inbox list`, or an ask event ref returned by `anx ask`."
	default:
		return ""
	}
}

func formatBodyFieldList(fields []registry.BodyField) string {
	if len(fields) == 0 {
		return ""
	}
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		name := strings.TrimSpace(field.Name)
		fieldType := strings.TrimSpace(field.Type)
		if name == "" {
			continue
		}
		if fieldType == "" {
			fieldType = "any"
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", name, fieldType))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ")
}

func formatEnumFieldList(required []registry.BodyField, optional []registry.BodyField) string {
	joined := append([]registry.BodyField{}, required...)
	joined = append(joined, optional...)
	parts := make([]string, 0, len(joined))
	seen := map[string]struct{}{}
	for _, field := range joined {
		name := strings.TrimSpace(field.Name)
		if name == "" || len(field.EnumValues) == 0 {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		enumValues := strings.Join(field.EnumValues, ", ")
		policy := strings.TrimSpace(field.EnumPolicy)
		if policy != "" {
			parts = append(parts, fmt.Sprintf("%s (%s): %s", name, policy, enumValues))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s: %s", name, enumValues))
	}
	if len(parts) == 0 {
		return ""
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}

func formatCommandSpecificHelpBlock(cmd registry.Command) string {
	switch strings.TrimSpace(cmd.CommandID) {
	case "events.create":
		return strings.TrimSpace(`Common authoring types:
  Communication: direct communication or important non-structured information
  - ` + "`message_posted`" + `
  Human attention: request, answer, or withdraw operator attention
  - ` + "`human_attention_requested`" + `
  - ` + "`human_attention_responded`" + `
  - ` + "`human_attention_withdrawn`" + `
  Topics and documents: durable subject and document lifecycle signals
  - ` + "`topic_created`" + `, ` + "`topic_updated`" + `, ` + "`topic_archived`" + `, ` + "`topic_trashed`" + `
  - ` + "`document_created`" + `, ` + "`document_revised`" + `, ` + "`document_trashed`" + `
  Boards and cards: workflow placement and movement
  - ` + "`board_created`" + `, ` + "`board_updated`" + `
  - ` + "`card_created`" + `, ` + "`card_updated`" + `, ` + "`card_moved`" + `, ` + "`card_resolved`" + `
  Exceptions: surface problems, risks, or escalations
  - ` + "`exception_raised`" + `

Usually emitted by higher-level commands:
  - ` + "`human_attention_requested`" + `: prefer ` + "`anx ask|review|escalate`" + `
  - ` + "`human_attention_withdrawn`" + `: prefer ` + "`anx ask withdraw`" + `

Local CLI notes:
  - Prefer higher-level commands for topic, board, card, doc, and human-attention lifecycle writes.
  - Use ` + "`--dry-run`" + ` with ` + "`--from-file`" + ` to validate and preview the request without sending the mutation.`)
	case "threads.timeline":
		return strings.TrimSpace(`Local CLI flags:
  --include-archived        Include archived events in the timeline.
  --archived-only           Show only archived events.
  --include-trashed      Include trashed events in the timeline.
  --trashed-only         Show only trashed events in the timeline.

Note: by default, archived and trashed events are excluded from the timeline output.`)
	case "inbox.list":
		return strings.TrimSpace(`View scoping:
  - ` + "`anx inbox list`" + ` lists your own open asks. Use ` + "`--status answered`" + ` to read replies, or ` + "`--status all`" + ` for both.
  - Add ` + "`--unread`" + ` to show answers not yet individually marked read; it implies answered unless ` + "`--status`" + ` is explicit.
  - ` + "`anx inbox read event:<ask-id>`" + ` marks only that answer read, even during the quiet window. Read state is shared by every session of this agent, so it refuses an ask another session filed unless ` + "`--force`" + `.
  - ` + "`anx notifications read --wakeup-id <id>`" + ` marks a wake notification read separately.
  - Human attention triage remains available as ` + "`anx debug inbox list`" + `; use ` + "`anx inbox respond`" + ` to answer an inbox item.
  - Select an agent with ` + "`--as <name>`" + ` or ` + "`ANX_AS`" + `.

Inbox kinds:
  - ` + "`ask`" + `: A requesting agent needs an answer, judgment, or missing context.
  - ` + "`review`" + `: A requesting agent wants review of generated work or a proposed action.
  - ` + "`escalate`" + `: A requesting agent surfaced a risk or abnormal condition.`)
	case "inbox.respond":
		return strings.TrimSpace(`CLI flags (` + "`inbox respond`" + `):
  --inbox-item-id <id>    Inbox item id or list alias (see ` + "`debug inbox list`" + `).
  --response-text <text>  Freeform response text.
  --outcome <value>       answered, approved, rejected, acknowledged, needs_context, resolved, or skipped (required).
  --notify-mode <mode>    original, target, or none.
  --actor-id <id>         Actor id (` + "`me`" + ` uses the resolved agent's actor when configured).
  --from-file <path>      JSON body file (API request shape).
  Positional: inbox item id when not given via ` + "`--inbox-item-id`" + `.
  Otherwise: JSON object on stdin (` + "`inbox_item_id`" + `, ` + "`response_text`" + `, ` + "`outcome`" + `, optional fields).`)
	case "boards.cards.batch_add":
		return strings.TrimSpace(`CLI input:
  - Provide a JSON object on stdin or via ` + "`--from-file`" + `; it must include ` + "`items`" + ` (array of card create payloads).
  - Board target: a single positional ` + "`<board-ref-or-handle>`" + ` before flags (preferred), or ` + "`--board-id <board-ref-or-handle>`" + ` for compatibility.
  - ` + "`actor_id`" + ` defaults from the resolved agent when omitted from JSON; ` + "`--actor-id`" + ` sets or overrides it.
  - ` + "`--request-key`" + ` and ` + "`--if-board-updated-at`" + `, when non-empty, override the same keys in the JSON body.

Agent tip: run ` + "`anx boards get <board-ref-or-handle> --json`" + ` (or ` + "`boards workspace`" + `) first, copy ` + "`board.updated_at`" + ` into ` + "`if_board_updated_at`" + `, or pass ` + "`--if-board-updated-at`" + ` from that value. Each item's ` + "`related_refs`" + ` must reference source threads not already backing another card on this board, or the server returns ` + "`conflict`" + `.`)
	default:
		return ""
	}
}

func commandByCLIPath(commands []registry.Command, path string) (registry.Command, bool) {
	path = strings.TrimSpace(path)
	for _, cmd := range commands {
		if strings.TrimSpace(cmd.CLIPath) == path {
			return cmd, true
		}
	}
	return registry.Command{}, false
}

func runtimeCommandsForTopic(meta registry.MetaRegistry, topic string) []registry.Command {
	mapped := mapRuntimePathToRegistryPath(topic)
	commands := meta.CommandsByCLIPathPrefix(mapped)
	filtered := make([]registry.Command, 0, len(commands))
	for _, cmd := range commands {
		if !runtimeSupportsCommand(cmd.CommandID) {
			continue
		}
		filtered = append(filtered, cmd)
	}
	return filtered
}

func runtimeSupportsCommand(commandID string) bool {
	_, ok := runtimeSupportedCommandIDs()[strings.TrimSpace(commandID)]
	return ok
}

func runtimeSupportedCommandIDs() map[string]struct{} {
	return runtimeHelpCatalogSnapshot().SupportedCommandIDs
}

func runtimeGeneratedHelpSpecs() []subcommandSpec {
	specs := []subcommandSpec{
		{command: "attention", valid: []string{"visits", "changes"}},
		integrationsSpec,
		{command: "series", valid: []string{"list", "show", "query", "push"}},
		{command: "adapters", valid: []string{"declare", "list", "revoke", "delete", "token"}},
		{command: "deliveries", valid: []string{"list", "claim", "receipt"}},
		{command: "lease", valid: []string{"show", "acquire", "renew", "release"}},
		{command: "wake", valid: []string{"webhook"}, examples: []string{"anx wake webhook set https://hooks.example.com/anx"}},
		{command: "wake webhook", valid: []string{"set", "list", "remove"}, examples: []string{"anx wake webhook set https://hooks.example.com/anx", "anx wake webhook list", "anx wake webhook remove <id>"}},
		{command: "runs", valid: []string{"list", "get", "ingest"}},
		{command: "host", valid: []string{"list", "rename", "revoke", "bridge-status"}},
		authAdminsSubcommandSpec, hostEnrollmentsSubcommandSpec, hostTokensSubcommandSpec,
		accessSubcommands, accessIndexSubcommands,
		authInvitesSubcommandSpec,
		authBootstrapSubcommandSpec,
		authPrincipalsSubcommandSpec,
		authAuditSubcommandSpec,
		notificationsSubcommandSpec,
		actorsSubcommandSpec,
		topicsSubcommandSpec,
		boardsSubcommandSpec,
		boardsCardsSubcommandSpec,
		docsSubcommandSpec,
		docsRevisionSubcommandSpec,
		docsCommentsSubcommandSpec,
		cardsSubcommandSpec,
		threadsSubcommandSpec,
		eventsSubcommandSpec,
		inboxSubcommandSpec,
		artifactsSubcommandSpec,
		refEdgesSubcommandSpec,
		derivedSubcommandSpec,
		{
			command:  "meta",
			valid:    []string{"commands", "command", "concepts", "concept"},
			examples: metaSubcommandSpec.examples,
			aliases:  metaSubcommandSpec.aliases,
		},
		metaOpsSubcommandSpec,
	}
	groups := map[string][]string{}
	for name := range workCommands {
		parts := strings.Fields(name)
		group := strings.Join(parts[:len(parts)-1], " ")
		groups[group] = append(groups[group], parts[len(parts)-1])
	}
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sort.Strings(groups[name])
		specs = append(specs, subcommandSpec{command: name, valid: groups[name]})
	}
	return specs

}

func runtimeGeneratedRegistryPaths() []string {
	paths := make([]string, 0, 40)
	for _, spec := range runtimeGeneratedHelpSpecs() {
		command := strings.TrimSpace(spec.command)
		if command == "" {
			continue
		}
		for _, subcommand := range spec.valid {
			path := strings.Join(strings.Fields(command+" "+strings.TrimSpace(subcommand)), " ")
			if path == "" {
				continue
			}
			paths = append(paths, path)
		}
	}
	for _, resource := range runtimeGeneratedPacketResources {
		path := strings.Join(strings.Fields(strings.TrimSpace(resource)+" create"), " ")
		if path == "" {
			continue
		}
		paths = append(paths, path)
	}
	for _, path := range runtimeRegistrySecretHelpPaths {
		path = strings.Join(strings.Fields(strings.TrimSpace(path)), " ")
		if path == "" {
			continue
		}
		paths = append(paths, path)
	}
	paths = append(paths, "work move", "work tree", "where")
	return paths
}

// runtimeRegistrySecretHelpPaths are contract x-anx-cli-path values for secret commands (registry 1:1).
var runtimeRegistrySecretHelpPaths = []string{
	"secret list",
	"secret create",
	"secret delete",
	"secret get --reveal",
	"secret exec",
	"secret update",
}

func onboardingHelpText() string {
	return strings.TrimSpace(`Onboarding: daily loop

Every ANX reader is a CEO by default: group execution detail into a small set of outcome cards, with status in a summary, checklist or visual report.

1. Enroll this machine once per workspace with anx host enroll; a human or granted auth-admin agent approves it.
2. Run anx config workspaces when unsure; set a default with anx config use <alias>. Do not hardcode --base-url in agent prompts. Let agentctl supply adapter context, or select ANX_AS / --as.
3. Run anx orient. Confirm your handle, host, answers, initiatives and the next command.
4. Run anx context card:<slug>, then anx note card:<slug> "Progress" --next <when> "<what>" as you go.
5. Every decision a human must make goes through anx ask: run anx ask --template decision > ask.md, edit it, then anx ask --from-file ask.md --by <when> and anx await <ask-id>. If a human decided in chat, record it: anx note card:<slug> "<decision>" --decided-by <who>. After anx auth access-requests request, run anx await access-request:<id> (exit 0 approved, exit 9 denied).
6. Run anx done card:<slug> --evidence <url|ref> when the card is complete.
7. Label agentctl runs anx.card.<card-slug> to link execution with the card.

Install the bundled skill: anx install skill --path ./SKILL.md
Read the guide: anx debug meta doc agent-guide`) + "\n"
}

func mapRuntimePathToRegistryPath(path string) string {
	parts := strings.Fields(strings.TrimSpace(path))
	if len(parts) == 0 {
		return ""
	}
	if len(parts) > 1 && parts[0] == "debug" && isDebugGroup(parts[1]) {
		parts = parts[1:]
	}
	path = strings.Join(parts, " ")
	// Live CLI paths that differ from OpenAPI x-anx-cli-path. This is not a
	// compatibility table for deleted commands.
	rewrites := map[string]string{
		"mv":                 "work move",
		"tree":               "work tree",
		"events tail":        "events stream",
		"inbox tail":         "inbox stream",
		"threads get":        "threads inspect",
		"artifacts get":      "artifacts inspect",
		"artifacts download": "artifacts content",
		"secret get":         "secret get --reveal",
		"meta commands":      "meta commands list",
		"meta command":       "meta commands get",
		"meta concepts":      "meta concepts list",
		"meta concept":       "meta concepts get",
	}
	if rewritten, ok := rewrites[path]; ok {
		return rewritten
	}
	return path
}

func runtimePathFromRegistryPath(path string) string {
	path = strings.TrimSpace(path)
	parts := strings.Fields(path)
	if len(parts) == 0 {
		return ""
	}
	path = strings.Join(parts, " ")
	rewrites := map[string]string{
		"meta commands list": "meta commands",
		"meta commands get":  "meta command",
		"meta concepts list": "meta concepts",
		"meta concepts get":  "meta concept",
	}
	if rewritten, ok := rewrites[path]; ok {
		path = rewritten
	}
	if len(strings.Fields(path)) > 0 && isDiagnosticGroup(strings.Fields(path)[0]) {
		return "debug " + path
	}
	return path
}

func commandIDToCLIPath(commandID string) string {
	cmd, ok := generatedCommandByID(commandID)
	if !ok {
		return strings.TrimSpace(commandID)
	}
	return strings.TrimSpace(cmd.CLIPath)
}

func generatedCommandByID(commandID string) (registry.Command, bool) {
	meta, err := runtimeHelpRegistry()
	if err != nil {
		return registry.Command{}, false
	}
	return meta.CommandByID(commandID)
}

func runtimeCommandFromRegistryCommand(command string) string {
	command = strings.TrimSpace(command)
	command = strings.ReplaceAll(command, "anx events stream", "anx events tail")
	command = strings.ReplaceAll(command, "anx inbox stream", "anx inbox tail")
	command = strings.ReplaceAll(command, "anx meta commands get", "anx meta command")
	command = strings.ReplaceAll(command, "anx meta commands list", "anx meta commands")
	command = strings.ReplaceAll(command, "anx meta concepts get", "anx meta concept")
	command = strings.ReplaceAll(command, "anx meta concepts list", "anx meta concepts")
	return qualifyDiagnosticExamples(command)
}

func configLocalHelpText(topic string) (string, bool) {
	type configTopic struct {
		summary  string
		usage    string
		examples []string
	}
	topics := map[string]configTopic{

		"config workspaces": {
			summary:  "List enrolled workspaces, aliases, the configured default and the rule applying to cwd. Works even when selection is ambiguous.",
			usage:    "anx config workspaces",
			examples: []string{"anx config workspaces", "anx config workspaces --json"},
		},
		"config use": {
			summary:  "Set the user-global default workspace by alias or absolute http(s) base URL. Directory rules still take precedence.",
			usage:    "anx config use <alias|url>",
			examples: []string{`anx config use "${ANX_WORKSPACE_ALIAS:?set this to an enrolled workspace alias}"`},
		},
		"config map": {
			summary:  "Map an absolute or ~/ directory glob to a workspace. Quote globs. ** matches zero or more path components; longest literal prefix wins, then most literal characters, then lexical order.",
			usage:    "anx config map <path-glob> <alias|url>",
			examples: []string{`anx config map "${ANX_PROJECT_GLOB:?set this to an absolute project glob}" "${ANX_WORKSPACE_ALIAS:?set this to an enrolled workspace alias}"`},
		},
		"config unmap": {
			summary:  "Remove a directory rule by its path glob (idempotent).",
			usage:    "anx config unmap <path-glob>",
			examples: []string{`anx config unmap "${ANX_PROJECT_GLOB:?set this to the existing directory glob}"`},
		},
		"config forge": {
			summary:  "Register non-GitHub code forge hosts per workspace so their pull-request URLs satisfy ask evidence linting. github.com is built in.",
			usage:    "anx config forge add <alias|url> <host> <kind> | anx config forge remove <alias|url> <host> | anx config forge list [<alias|url>]",
			examples: []string{"anx config forge add my-workspace forge.example.test forgejo", "anx config forge list"},
		},
		"config forge add": {
			summary:  "Register one forge host for a workspace (idempotent per host). Kind selects the accepted URL dialect: github, forgejo, gitea, gitlab or bitbucket.",
			usage:    "anx config forge add <alias|url> <host> <github|forgejo|gitea|gitlab|bitbucket>",
			examples: []string{"anx config forge add my-workspace forge.example.test forgejo"},
		},
		"config forge remove": {
			summary:  "Drop one forge host from a workspace's registry. Unknown hosts report not_found.",
			usage:    "anx config forge remove <alias|url> <host>",
			examples: []string{"anx config forge remove my-workspace forge.example.test"},
		},
		"config forge list": {
			summary:  "Show registered forge hosts for one workspace, or every workspace with entries when no argument is given.",
			usage:    "anx config forge list [<alias|url>]",
			examples: []string{"anx config forge list", "anx config forge list my-workspace"},
		},
		"config show": {
			summary:  "Print effective CLI settings and the source of each field (access tokens are redacted).",
			usage:    "anx config show",
			examples: []string{"anx config show", "anx --json config show"},
		},
	}
	entry, ok := topics[strings.Join(strings.Fields(strings.TrimSpace(topic)), " ")]
	if !ok {
		return "", false
	}
	var b strings.Builder
	b.WriteString("Local Help: " + strings.TrimSpace(topic) + "\n\n")
	b.WriteString(strings.TrimSpace(entry.summary) + "\n\n")
	b.WriteString("Usage:\n")
	b.WriteString("  " + strings.TrimSpace(entry.usage) + "\n")
	if len(entry.examples) > 0 {
		b.WriteString("\nExamples:\n")
		for _, example := range entry.examples {
			b.WriteString("  " + strings.TrimSpace(example) + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(formatGlobalFlagUsage(topic))
	return strings.TrimSpace(b.String()), true
}

func authLocalHelpText(topic string) (string, bool) {
	type authTopic struct {
		summary  string
		usage    string
		examples []string
	}
	topics := map[string]authTopic{
		"auth whoami": {
			summary:  "Show the enrolled host, derived agent and identity resolution source.",
			usage:    "anx auth whoami",
			examples: []string{"anx auth whoami", "anx --json auth whoami"},
		},

		"auth invites": {
			summary:  "Manage invite tokens and invite-backed registration for later principals.",
			usage:    "anx auth invites",
			examples: []string{"anx auth invites create --kind human", "anx auth invites revoke --invite-id <id>"},
		},
		"auth bootstrap": {
			summary:  "Inspect whether bootstrap registration is still available for the first principal.",
			usage:    "anx auth bootstrap status",
			examples: []string{"anx auth bootstrap status", "anx --json auth bootstrap status"},
		},
	}
	entry, ok := topics[strings.Join(strings.Fields(strings.TrimSpace(topic)), " ")]
	if !ok {
		return "", false
	}
	var b strings.Builder
	b.WriteString("Local Help: " + strings.TrimSpace(topic) + "\n\n")
	b.WriteString(strings.TrimSpace(entry.summary) + "\n\n")
	b.WriteString("Usage:\n")
	b.WriteString("  " + strings.TrimSpace(entry.usage) + "\n")
	if len(entry.examples) > 0 {
		b.WriteString("\nExamples:\n")
		for _, example := range entry.examples {
			b.WriteString("  " + strings.TrimSpace(example) + "\n")
		}
	}
	if strings.Join(strings.Fields(strings.TrimSpace(topic)), " ") == "auth whoami" {
		b.WriteString("\nNext steps:\n")
		b.WriteString("  If this agent should be wakeable by `@handle`, read `anx meta doc wake-routing`.\n")
	}
	b.WriteString("\n")
	b.WriteString(formatGlobalFlagUsage(topic))
	return strings.TrimSpace(b.String()), true
}
