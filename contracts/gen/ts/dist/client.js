export const commandRegistry = [
    {
        "command_id": "access.index.status",
        "cli_path": "access index status",
        "group": "access",
        "method": "GET",
        "path": "/auth/access/index",
        "operation_id": "getPrivateAccessIndexStatus",
        "summary": "Read the private access index status",
        "description": "Requires a human session with access.admin. Returns the workspace mode, readiness by phase, pending scan progress, and comparison counters since core started.",
        "why": "Check scan readiness and reader parity for a workspace.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `PrivateAccessIndexStatus`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "human_required"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Use a human bearer session. Compare counters reset when core restarts.",
        "go_method": "AccessIndexStatus",
        "ts_method": "accessIndexStatus"
    },
    {
        "command_id": "actors.create",
        "cli_path": "actors create",
        "group": "actors",
        "method": "POST",
        "path": "/actors",
        "operation_id": "createActor",
        "summary": "Create actor (dev fixture)",
        "why": "Dev-only actor registration when dev_actor_mode is enabled.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ actor }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "dev_actor_mode_disabled"
        ],
        "concepts": [
            "actors",
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "actors.list"
        ],
        "go_method": "ActorsCreate",
        "ts_method": "actorsCreate"
    },
    {
        "command_id": "actors.list",
        "cli_path": "actors list",
        "group": "actors",
        "method": "GET",
        "path": "/actors",
        "operation_id": "listActors",
        "summary": "List actors",
        "why": "Enumerate durable actor records for operator UI and dev fixtures.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ actors, next_cursor? }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "actors",
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "actors.create"
        ],
        "go_method": "ActorsList",
        "ts_method": "actorsList"
    },
    {
        "command_id": "adapters.declare",
        "cli_path": "adapters declare",
        "group": "adapters",
        "method": "POST",
        "path": "/adapters",
        "operation_id": "adapters_declare",
        "summary": "Declare an adapter and its series",
        "why": "Declare an adapter and its series.",
        "input_mode": "file-and-body",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "file-and-body",
            "flags": [
                {
                    "name": "body-file",
                    "required": true,
                    "description": "UTF-8 adapter declaration JSON file or stdin (-)."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "examples": [
            {
                "title": "Declare before pushing",
                "command": "anx adapters declare --body-file adapter.json"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "agent_id",
                    "type": "string"
                },
                {
                    "name": "description",
                    "type": "string"
                },
                {
                    "name": "expected_interval",
                    "type": "string"
                },
                {
                    "name": "name",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "delivers",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "kinds",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "label",
                    "type": "string"
                },
                {
                    "name": "series",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "adapters.delete",
            "adapters.list",
            "adapters.revoke",
            "adapters.token"
        ],
        "go_method": "AdaptersDeclare",
        "ts_method": "adaptersDeclare"
    },
    {
        "command_id": "adapters.delete",
        "cli_path": "adapters delete",
        "group": "adapters",
        "method": "DELETE",
        "path": "/adapters/{name}",
        "operation_id": "adapters_delete",
        "summary": "Delete an adapter and its series",
        "why": "Delete an adapter and its series.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "path_params": [
            "name"
        ],
        "adjacent_commands": [
            "adapters.declare",
            "adapters.list",
            "adapters.revoke",
            "adapters.token"
        ],
        "go_method": "AdaptersDelete",
        "ts_method": "adaptersDelete"
    },
    {
        "command_id": "adapters.list",
        "cli_path": "adapters list",
        "group": "adapters",
        "method": "GET",
        "path": "/adapters",
        "operation_id": "adapters_list",
        "summary": "List declared adapters",
        "why": "List declared adapters.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "adjacent_commands": [
            "adapters.declare",
            "adapters.delete",
            "adapters.revoke",
            "adapters.token"
        ],
        "go_method": "AdaptersList",
        "ts_method": "adaptersList"
    },
    {
        "command_id": "adapters.revoke",
        "cli_path": "adapters revoke",
        "group": "adapters",
        "method": "POST",
        "path": "/adapters/{name}/revoke",
        "operation_id": "adapters_revoke",
        "summary": "Revoke an adapter grant",
        "why": "Revoke an adapter grant.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "path_params": [
            "name"
        ],
        "adjacent_commands": [
            "adapters.declare",
            "adapters.delete",
            "adapters.list",
            "adapters.token"
        ],
        "go_method": "AdaptersRevoke",
        "ts_method": "adaptersRevoke"
    },
    {
        "command_id": "adapters.token",
        "cli_path": "adapters token",
        "group": "adapters",
        "method": "POST",
        "path": "/adapters/{name}/token",
        "operation_id": "adapters_token",
        "summary": "Exchange owner identity for a scoped series-write token",
        "why": "Exchange owner identity for a scoped series-write token.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "path_params": [
            "name"
        ],
        "adjacent_commands": [
            "adapters.declare",
            "adapters.delete",
            "adapters.list",
            "adapters.revoke"
        ],
        "go_method": "AdaptersToken",
        "ts_method": "adaptersToken"
    },
    {
        "command_id": "agent.handoffs.ack",
        "cli_path": "agent handoffs ack",
        "group": "agent",
        "method": "POST",
        "path": "/agent-handoffs/{handoff_id}/ack",
        "operation_id": "acknowledgeAgentHandoff",
        "summary": "Record recipient pickup",
        "why": "Attest that the recipient checked every reference, or record the first inaccessible reference.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the current handoff receipt.",
        "error_codes": [
            "agent_required",
            "invalid_request",
            "not_found",
            "conflict",
            "ref_unavailable"
        ],
        "concepts": [
            "agents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Use the authorized source tooling for each ref. Only the intended recipient can acknowledge pickup.",
        "body_schema": {
            "required": [
                {
                    "name": "outcome",
                    "type": "string",
                    "enum_values": [
                        "ref_blocked",
                        "refs_verified"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "blocked_ref",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "handoff_id"
        ],
        "adjacent_commands": [
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentHandoffsAck",
        "ts_method": "agentHandoffsAck"
    },
    {
        "command_id": "agent.handoffs.get",
        "cli_path": "agent handoffs get",
        "group": "agent",
        "method": "GET",
        "path": "/agent-handoffs/{handoff_id}",
        "operation_id": "getAgentHandoff",
        "summary": "Read a handoff receipt",
        "why": "Read transport delivery and recipient pickup independently.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the current handoff receipt.",
        "error_codes": [
            "agent_required",
            "not_found"
        ],
        "concepts": [
            "agents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Only the sender and recipient can read a receipt. Delivery and pickup do not change task state.",
        "path_params": [
            "handoff_id"
        ],
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentHandoffsGet",
        "ts_method": "agentHandoffsGet"
    },
    {
        "command_id": "agent.handoffs.send",
        "cli_path": "agent handoffs send",
        "group": "agent",
        "method": "POST",
        "path": "/agent-handoffs",
        "operation_id": "queueAgentHandoff",
        "summary": "Queue a handoff for a registered agent",
        "why": "Address a workspace agent by actor identity with portable references.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the current handoff receipt.",
        "error_codes": [
            "agent_required",
            "invalid_request",
            "not_found",
            "ref_unavailable"
        ],
        "concepts": [
            "agents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Use a registered workspace actor ID and an explicit deadline within seven days. Canonical refs are event:\u003cid\u003e, multica:issue:\u003cuuid\u003e, and GitHub issue, pull request or full commit URLs. Replay the same refs, recipient and deadline for the original record.",
        "body_schema": {
            "required": [
                {
                    "name": "expires_at",
                    "type": "datetime"
                },
                {
                    "name": "recipient_actor_id",
                    "type": "string"
                },
                {
                    "name": "refs",
                    "type": "list\u003cstring\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentHandoffsSend",
        "ts_method": "agentHandoffsSend"
    },
    {
        "command_id": "agent.inbox.answers.read",
        "cli_path": "agent inbox answers read",
        "group": "agent",
        "method": "POST",
        "path": "/agent-inbox/answers/read",
        "operation_id": "markAgentInboxAnswerRead",
        "summary": "Mark one of the authenticated agent's answers read",
        "why": "Persist answer-level read state independently from a wake notification batch.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ answer }` with the per-answer read state.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "agents",
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Only the requesting agent can mark one of its own response events read. This state is independent from wake notification read state.",
        "body_schema": {
            "required": [
                {
                    "name": "answer_event_id",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentInboxAnswersRead",
        "ts_method": "agentInboxAnswersRead"
    },
    {
        "command_id": "agent.inbox.asks.list",
        "cli_path": "agent inbox asks list",
        "group": "agent",
        "method": "GET",
        "path": "/agent-inbox/asks",
        "operation_id": "listAgentInboxAsks",
        "summary": "List authenticated agent's human attention asks",
        "why": "Requester-scoped projection of open and answered asks, including per-answer read state.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ items, page_info }` with keyset pagination.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "agents",
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Results are scoped to the authenticated requester and keyset-paginated; do not infer open state from a partial event timeline. Open asks carry human_replies and latest_human_reply when a human replied on the thread after filing; use anx reply on inbox_thread_ref with exactly one of --ask, --update or --resolve.",
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentInboxAsksList",
        "ts_method": "agentInboxAsksList"
    },
    {
        "command_id": "agent.inbox.subscribe",
        "cli_path": "agent inbox subscribe",
        "group": "agent",
        "method": "POST",
        "path": "/agent-inbox/subscriptions",
        "operation_id": "subscribeAgentAsks",
        "summary": "Subscribe to future asks by the authenticated agent",
        "why": "Subscribe to future asks by the authenticated agent.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns subscription or receipt.",
        "error_codes": [
            "not_found",
            "auth_required",
            "invalid_request",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Requester-only subscription; webhook secrets are returned once and encrypted at rest. Labels must not contain secrets.",
        "body_schema": {
            "required": [
                {
                    "name": "kind",
                    "type": "string",
                    "enum_values": [
                        "await",
                        "bridge",
                        "webhook"
                    ]
                },
                {
                    "name": "label",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "url",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentInboxSubscribe",
        "ts_method": "agentInboxSubscribe"
    },
    {
        "command_id": "agent.notification-receipts.stream",
        "cli_path": "",
        "method": "GET",
        "path": "/stream/agent-notification-receipts",
        "operation_id": "streamAgentNotificationReceipts",
        "summary": "Stream agent notification receipts (SSE)",
        "why": "Server-sent events feed of sender/operator-visible agent wake receipt updates for a backing thread.",
        "input_mode": "query",
        "streaming": {
            "mode": "sse"
        },
        "output_envelope": "SSE `notification_receipt` events with JSON payloads `{ \"receipt\": \u003cAgentNotificationReceipt\u003e }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "agents",
            "notifications"
        ],
        "stability": "beta",
        "surface": "projection",
        "go_method": "AgentNotificationReceiptsStream",
        "ts_method": "agentNotificationReceiptsStream"
    },
    {
        "command_id": "agent.notifications.dismiss",
        "cli_path": "agent notifications dismiss",
        "group": "agent",
        "method": "POST",
        "path": "/agent-notifications/dismiss",
        "operation_id": "dismissAgentNotification",
        "summary": "Dismiss agent notification",
        "why": "Dismiss a wake notification for the authenticated agent.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event, notification }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "agents",
            "notifications",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.list",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentNotificationsDismiss",
        "ts_method": "agentNotificationsDismiss"
    },
    {
        "command_id": "agent.notifications.list",
        "cli_path": "agent notifications list",
        "group": "agent",
        "method": "GET",
        "path": "/agent-notifications",
        "operation_id": "listAgentNotifications",
        "summary": "List agent wake notifications",
        "why": "Derived read of notifications for the authenticated agent.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ items, generated_at }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "agents",
            "notifications"
        ],
        "stability": "beta",
        "surface": "projection",
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.read",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentNotificationsList",
        "ts_method": "agentNotificationsList"
    },
    {
        "command_id": "agent.notifications.read",
        "cli_path": "agent notifications read",
        "group": "agent",
        "method": "POST",
        "path": "/agent-notifications/read",
        "operation_id": "markAgentNotificationRead",
        "summary": "Mark agent notification read",
        "why": "Record read state for a wake notification.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event, notification }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "agents",
            "notifications",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.wakeups.stream"
        ],
        "go_method": "AgentNotificationsRead",
        "ts_method": "agentNotificationsRead"
    },
    {
        "command_id": "agent.wakeups.stream",
        "cli_path": "agent wakeups stream",
        "group": "agent",
        "method": "GET",
        "path": "/stream/agent-wakeups",
        "operation_id": "streamAgentAnswerWakes",
        "summary": "Stream durable agent wakes",
        "why": "Consume bounded positions from the existing wake update log for the authenticated agent.",
        "input_mode": "none",
        "streaming": {
            "mode": "sse"
        },
        "output_envelope": "SSE notification_receipt contains the authorized wake.",
        "error_codes": [
            "not_found",
            "auth_required"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Current resource access applies on every poll.",
        "adjacent_commands": [
            "agent.handoffs.ack",
            "agent.handoffs.get",
            "agent.handoffs.send",
            "agent.inbox.answers.read",
            "agent.inbox.asks.list",
            "agent.inbox.subscribe",
            "agent.notifications.dismiss",
            "agent.notifications.list",
            "agent.notifications.read"
        ],
        "go_method": "AgentWakeupsStream",
        "ts_method": "agentWakeupsStream"
    },
    {
        "command_id": "agents.get",
        "cli_path": "agents get",
        "group": "agents",
        "method": "GET",
        "path": "/agents/{agent_id}",
        "operation_id": "getAgent",
        "summary": "Get agent state and recent work",
        "description": "Any authenticated workspace principal. Agent ID or handle; includes current/recent cards, recent runs, open asks and progress notes.",
        "why": "Inspect one agent's state and recent activity.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ agent, recent_cards, recent_runs, open_asks, recent_notes }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "agents",
            "runs",
            "cards",
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "agent_id"
        ],
        "adjacent_commands": [
            "agents.list",
            "agents.me.get",
            "agents.stream"
        ],
        "go_method": "AgentsGet",
        "ts_method": "agentsGet"
    },
    {
        "command_id": "agents.list",
        "cli_path": "agents list",
        "group": "agents",
        "method": "GET",
        "path": "/agents",
        "operation_id": "listAgents",
        "summary": "List agent roster",
        "description": "Any authenticated workspace principal. Includes derived and adopted agents; a legacy excluded standalone principal is marked standalone until revoked. State precedence is waiting_on_human, working, idle, stale. Waiting means an open ask/review/escalation requested by this agent. Working means an alive nonterminal run or presence refreshed within 30 minutes. Stale means no run, presence, write, or bridge signal within 24 hours. Bridge online is separate from state.",
        "why": "See who is working or waiting.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ agents }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "agents",
            "runs",
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "adjacent_commands": [
            "agents.get",
            "agents.me.get",
            "agents.stream"
        ],
        "go_method": "AgentsList",
        "ts_method": "agentsList"
    },
    {
        "command_id": "agents.me.get",
        "cli_path": "agents me",
        "group": "agents",
        "method": "GET",
        "path": "/agents/me",
        "operation_id": "getCurrentAgent",
        "summary": "Get current authenticated principal",
        "why": "Resolve any workspace bearer to its principal and durable actor identity, including host-derived agent details when present.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ agent: PrincipalSelf }` for a human, derived/adopted agent, or standalone agent.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "auth",
            "agents"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "agents.get",
            "agents.list",
            "agents.stream"
        ],
        "go_method": "AgentsMeGet",
        "ts_method": "agentsMeGet"
    },
    {
        "command_id": "agents.me.presence",
        "cli_path": "work presence",
        "group": "work",
        "method": "PATCH",
        "path": "/agents/me/presence",
        "operation_id": "patchAgentPresence",
        "summary": "Set current agent presence",
        "description": "Derived-agent bearer only. Each write refreshes presence time. Explicit null current_card_ref clears the card; omitted field preserves it. Note is an optional short progress line; explicit null clears it. Presence expires from working after 30 minutes but remains last note for roster display.",
        "why": "Report current card and progress.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ presence }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "run_attribution_invalid"
        ],
        "concepts": [
            "agents",
            "cards",
            "runs"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "body_schema": {
            "optional": [
                {
                    "name": "current_card_ref",
                    "type": "string"
                },
                {
                    "name": "note",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "AgentsMePresence",
        "ts_method": "agentsMePresence"
    },
    {
        "command_id": "agents.stream",
        "cli_path": "agents stream",
        "group": "agents",
        "method": "GET",
        "path": "/stream/agents",
        "operation_id": "streamAgentChanges",
        "summary": "Stream ephemeral agent roster changes (SSE)",
        "description": "Authenticated workspace principals receive an initial `agents_changed` notification and subsequent notifications after run upserts, presence writes, and host identity or bridge changes. The signal is process-local and not a canonical workspace event: it is not written to the event log, has no replay cursor, and may be coalesced. Reconnect and refetch `GET /agents` after every notification. Keep the existing visibility/focus refresh as a fallback across reconnects or server restarts.",
        "why": "Prompt clients to refresh the agent roster without writing presence telemetry to workspace events.",
        "input_mode": "none",
        "streaming": {
            "mode": "sse"
        },
        "output_envelope": "SSE `agents_changed` messages with JSON `{ \"revision\": \u003cinteger\u003e }`; no agent data or event-log cursor.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "agents"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "This is an ephemeral invalidation stream. Refetch the roster on connect, notification, and reconnect; do not treat revisions as durable event IDs.",
        "adjacent_commands": [
            "agents.get",
            "agents.list",
            "agents.me.get"
        ],
        "go_method": "AgentsStream",
        "ts_method": "agentsStream"
    },
    {
        "command_id": "artifacts.archive",
        "cli_path": "artifacts archive",
        "group": "artifacts",
        "method": "POST",
        "path": "/artifacts/{artifact_id}/archive",
        "operation_id": "archiveArtifact",
        "summary": "Archive artifact",
        "why": "Set archived_at on artifact metadata (orthogonal to trash lifecycle).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifact }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "artifacts",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "artifact_id"
        ],
        "adjacent_commands": [
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.create",
            "artifacts.get",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsArchive",
        "ts_method": "artifactsArchive"
    },
    {
        "command_id": "artifacts.attachments.create",
        "cli_path": "artifacts attachments create",
        "group": "artifacts",
        "method": "POST",
        "path": "/artifacts/attachments",
        "operation_id": "createArtifactAttachment",
        "summary": "Upload a file attachment",
        "why": "Create kind=attachment via multipart form (efficient binary upload; previews use GET /artifacts/{artifact_id}/content, where the path segment accepts artifact ref or handle).",
        "input_mode": "multipart-form",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifact }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "conflict",
            "unsupported_mime",
            "payload_too_large",
            "quota_exceeded"
        ],
        "concepts": [
            "artifacts",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Optional request_key atomically binds metadata, original filename, MIME and file bytes to an actor-scoped original-result replay. Changed key reuse returns 409; fresh authorization applies. Multipart/form-data upload; generated HTTP Invoke helpers JSON-encode bodies and are not suitable—use UI, curl -F, or a multipart-aware client.",
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.content",
            "artifacts.create",
            "artifacts.get",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsAttachmentsCreate",
        "ts_method": "artifactsAttachmentsCreate"
    },
    {
        "command_id": "artifacts.content",
        "cli_path": "artifacts content",
        "group": "artifacts",
        "method": "GET",
        "path": "/artifacts/{artifact_id}/content",
        "operation_id": "getArtifactContent",
        "summary": "Download artifact bytes",
        "why": "Return raw artifact bytes with accurate Content-Type, Content-Disposition, ETag, and Last-Modified for attachments.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Raw bytes or JSON/text depending on artifact.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "artifacts"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "artifact_id"
        ],
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.create",
            "artifacts.get",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsContent",
        "ts_method": "artifactsContent"
    },
    {
        "command_id": "artifacts.create",
        "cli_path": "artifacts create",
        "group": "artifacts",
        "method": "POST",
        "path": "/artifacts",
        "operation_id": "createArtifact",
        "summary": "Create artifact",
        "why": "Store content-addressed artifact metadata and payload (bytes, text, or structured JSON).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifact }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "artifacts",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "artifact",
                    "type": "object"
                },
                {
                    "name": "content_type",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "content",
                    "type": "any"
                }
            ]
        },
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.get",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsCreate",
        "ts_method": "artifactsCreate"
    },
    {
        "command_id": "artifacts.get",
        "cli_path": "artifacts get",
        "group": "artifacts",
        "method": "GET",
        "path": "/artifacts/{artifact_id}",
        "operation_id": "getArtifact",
        "summary": "Get artifact metadata",
        "why": "Resolve immutable artifact metadata referenced from timelines and resources.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifact }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "artifacts"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "artifact_id"
        ],
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.create",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsGet",
        "ts_method": "artifactsGet"
    },
    {
        "command_id": "artifacts.list",
        "cli_path": "artifacts list",
        "group": "artifacts",
        "method": "GET",
        "path": "/artifacts",
        "operation_id": "listArtifacts",
        "summary": "List artifacts",
        "why": "Search and filter immutable artifacts across the workspace.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifacts }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "artifacts"
        ],
        "stability": "beta",
        "surface": "canonical",
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.create",
            "artifacts.get",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsList",
        "ts_method": "artifactsList"
    },
    {
        "command_id": "artifacts.purge",
        "cli_path": "artifacts purge",
        "group": "artifacts",
        "method": "POST",
        "path": "/artifacts/{artifact_id}/purge",
        "operation_id": "purgeArtifact",
        "summary": "Permanently delete trashed artifact",
        "why": "Permanently delete a trashed artifact (human-gated).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ purged, artifact_ref, artifact_handle }`; internal artifact_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "human_only",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "artifacts",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "artifact_id"
        ],
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.create",
            "artifacts.get",
            "artifacts.list",
            "artifacts.restore",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsPurge",
        "ts_method": "artifactsPurge"
    },
    {
        "command_id": "artifacts.restore",
        "cli_path": "artifacts restore",
        "group": "artifacts",
        "method": "POST",
        "path": "/artifacts/{artifact_id}/restore",
        "operation_id": "restoreArtifact",
        "summary": "Restore artifact from trash",
        "why": "Clear trash lifecycle fields on an artifact after an explicit restore action.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifact }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "artifacts",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "artifact_id"
        ],
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.create",
            "artifacts.get",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.trash",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsRestore",
        "ts_method": "artifactsRestore"
    },
    {
        "command_id": "artifacts.trash",
        "cli_path": "artifacts trash",
        "group": "artifacts",
        "method": "POST",
        "path": "/artifacts/{artifact_id}/trash",
        "operation_id": "trashArtifact",
        "summary": "Move artifact to trash",
        "why": "Move artifact metadata to trash with an explicit operator reason.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifact }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "quota_exceeded"
        ],
        "concepts": [
            "artifacts",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "artifact_id"
        ],
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.create",
            "artifacts.get",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.unarchive"
        ],
        "go_method": "ArtifactsTrash",
        "ts_method": "artifactsTrash"
    },
    {
        "command_id": "artifacts.unarchive",
        "cli_path": "artifacts unarchive",
        "group": "artifacts",
        "method": "POST",
        "path": "/artifacts/{artifact_id}/unarchive",
        "operation_id": "unarchiveArtifact",
        "summary": "Unarchive artifact",
        "why": "Clear archived_at on artifact metadata.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ artifact }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "artifacts",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "artifact_id"
        ],
        "adjacent_commands": [
            "artifacts.archive",
            "artifacts.attachments.create",
            "artifacts.content",
            "artifacts.create",
            "artifacts.get",
            "artifacts.list",
            "artifacts.purge",
            "artifacts.restore",
            "artifacts.trash"
        ],
        "go_method": "ArtifactsUnarchive",
        "ts_method": "artifactsUnarchive"
    },
    {
        "command_id": "asks.batch.create",
        "cli_path": "ask batch",
        "group": "ask",
        "method": "POST",
        "path": "/asks/batch",
        "operation_id": "createAskBatch",
        "summary": "File related asks as one batch",
        "description": "Files 2 to 10 human_attention_requested events as one atomic batch. Every ask must be addressed to the same backing thread; the server assigns the shared batch id and rejects client-supplied batch ids. Either every ask commits or none does. The human inbox derives one batch item for the group, and one response answers all of its members atomically.",
        "why": "Let an agent file N related asks that a human answers in one pass.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ batch_id, events, ask_lint }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "conflict",
            "quota_exceeded",
            "review_link_required",
            "ask_lint_failed"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Cost is bounded by the batch size (hard cap 10). Each ask passes the same validation as POST /events for human_attention_requested, including requester identity, title rules, markdown hygiene and reference conventions. A review link in shared context covers all members.",
        "body_schema": {
            "required": [
                {
                    "name": "asks",
                    "type": "list\u003cany\u003e"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "context.details",
                    "type": "string"
                },
                {
                    "name": "context.evidence",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "context.impact",
                    "type": "string"
                },
                {
                    "name": "context.review_links",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "context.situation",
                    "type": "string"
                },
                {
                    "name": "context.title",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "asks.lint",
            "asks.presentation.get",
            "asks.resolve",
            "asks.retire",
            "asks.revise",
            "asks.triage"
        ],
        "go_method": "AsksBatchCreate",
        "ts_method": "asksBatchCreate"
    },
    {
        "command_id": "asks.delivery",
        "cli_path": "asks delivery",
        "group": "asks",
        "method": "POST",
        "path": "/asks/{ask_id}/delivery",
        "operation_id": "recordAskDelivery",
        "summary": "Record a local delivery receipt",
        "why": "Record a local delivery receipt.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns subscription or receipt.",
        "error_codes": [
            "not_found",
            "auth_required",
            "invalid_request",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Requester-only subscription; webhook secrets are returned once and encrypted at rest. Labels must not contain secrets.",
        "body_schema": {
            "required": [
                {
                    "name": "attempts",
                    "type": "integer"
                },
                {
                    "name": "state",
                    "type": "string",
                    "enum_values": [
                        "delivered",
                        "failed",
                        "pending"
                    ]
                },
                {
                    "name": "subscription_id",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.get",
            "asks.stream",
            "asks.subscribe"
        ],
        "go_method": "AsksDelivery",
        "ts_method": "asksDelivery"
    },
    {
        "command_id": "asks.get",
        "cli_path": "asks get",
        "group": "asks",
        "method": "GET",
        "path": "/asks/{ask_id}",
        "operation_id": "getAskOutcome",
        "summary": "Read one durable ask outcome",
        "why": "Read one ask and its task outcome without recomputing Inbox projections.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskOutcome.",
        "error_codes": [
            "not_found",
            "auth_required"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Current resource access applies on every read.",
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.delivery",
            "asks.stream",
            "asks.subscribe"
        ],
        "go_method": "AsksGet",
        "ts_method": "asksGet"
    },
    {
        "command_id": "asks.lint",
        "cli_path": "ask lint",
        "group": "ask",
        "method": "POST",
        "path": "/ask-lint",
        "operation_id": "lintAsk",
        "summary": "Check an ask without filing it",
        "why": "Check an ask without filing it.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskLintEnvelope.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Returns findings without filing or recording a match.",
        "body_schema": {
            "required": [
                {
                    "name": "event.actor_id",
                    "type": "string"
                },
                {
                    "name": "event.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "event.refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "event.summary",
                    "type": "string"
                },
                {
                    "name": "event.type",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "event.payload",
                    "type": "object"
                },
                {
                    "name": "event.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "event.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "event.thread_ref",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "asks.batch.create",
            "asks.presentation.get",
            "asks.resolve",
            "asks.retire",
            "asks.revise",
            "asks.triage"
        ],
        "go_method": "AsksLint",
        "ts_method": "asksLint"
    },
    {
        "command_id": "asks.policy.confirm",
        "cli_path": "policy confirm",
        "group": "policy",
        "method": "POST",
        "path": "/ask-policy/{version}/confirm",
        "operation_id": "confirmAskPolicy",
        "summary": "Confirm a proposed ask policy",
        "why": "Confirm a proposed ask policy.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPolicyVersion.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Relaxing proposals require direct human confirmation.",
        "body_schema": {
            "optional": [
                {
                    "name": "decision_ref",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "version"
        ],
        "adjacent_commands": [
            "asks.policy.edit",
            "asks.policy.history",
            "asks.policy.propose",
            "asks.policy.reject",
            "asks.policy.show"
        ],
        "go_method": "AsksPolicyConfirm",
        "ts_method": "asksPolicyConfirm"
    },
    {
        "command_id": "asks.policy.edit",
        "cli_path": "policy edit",
        "group": "policy",
        "method": "PUT",
        "path": "/ask-policy",
        "operation_id": "putAskPolicy",
        "summary": "Replace the workspace ask policy as a human",
        "why": "Replace the workspace ask policy as a human.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPolicyVersion.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Use the current active version as base_version.",
        "body_schema": {
            "required": [
                {
                    "name": "base_version",
                    "type": "integer"
                },
                {
                    "name": "rules.schema",
                    "type": "integer",
                    "enum_values": [
                        "1"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "change_note",
                    "type": "string"
                },
                {
                    "name": "notes_md",
                    "type": "string"
                },
                {
                    "name": "rules.ask.approval_topics",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "rules.ask.batching.group_by",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "rules.ask.batching.level",
                    "type": "string",
                    "enum_values": [
                        "enforce",
                        "off",
                        "warn"
                    ]
                },
                {
                    "name": "rules.ask.batching.min_group",
                    "type": "integer"
                },
                {
                    "name": "rules.ask.default_after",
                    "type": "string"
                },
                {
                    "name": "rules.ask.max_alternatives",
                    "type": "integer"
                },
                {
                    "name": "rules.ask.max_by",
                    "type": "string"
                },
                {
                    "name": "rules.ask.max_title_chars",
                    "type": "integer"
                },
                {
                    "name": "rules.ask.max_words",
                    "type": "integer"
                },
                {
                    "name": "rules.ask.provenance",
                    "type": "string",
                    "enum_values": [
                        "off",
                        "require"
                    ]
                },
                {
                    "name": "rules.ask.require",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "rules.ask.review_link.accept_kinds",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "rules.ask.review_link.required_for",
                    "type": "string",
                    "enum_values": [
                        "all",
                        "approval",
                        "none"
                    ]
                },
                {
                    "name": "rules.ask.tone",
                    "type": "string",
                    "enum_values": [
                        "detailed",
                        "plain",
                        "terse"
                    ]
                },
                {
                    "name": "rules.learning.agents_may_propose",
                    "type": "boolean"
                },
                {
                    "name": "rules.lint.enforce_after",
                    "type": "string"
                },
                {
                    "name": "rules.lint.exempt_requesters",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "rules.lint.mode",
                    "type": "string",
                    "enum_values": [
                        "enforce",
                        "off",
                        "warn"
                    ]
                },
                {
                    "name": "rules.lint.quality",
                    "type": "string",
                    "enum_values": [
                        "enforce",
                        "off",
                        "warn"
                    ]
                },
                {
                    "name": "rules.lint.rules",
                    "type": "object"
                },
                {
                    "name": "rules.lint.waivable",
                    "type": "object"
                },
                {
                    "name": "rules.routing.ops_agent",
                    "type": "string"
                },
                {
                    "name": "rules.rulings.auto_resolve",
                    "type": "string",
                    "enum_values": [
                        "answer_reversible",
                        "off",
                        "tell"
                    ]
                },
                {
                    "name": "rules.rulings.max_active_matchers",
                    "type": "integer"
                },
                {
                    "name": "rules.rulings.max_history_share",
                    "type": "number"
                },
                {
                    "name": "rules.rulings.min_agreement",
                    "type": "number"
                }
            ]
        },
        "adjacent_commands": [
            "asks.policy.confirm",
            "asks.policy.history",
            "asks.policy.propose",
            "asks.policy.reject",
            "asks.policy.show"
        ],
        "go_method": "AsksPolicyEdit",
        "ts_method": "asksPolicyEdit"
    },
    {
        "command_id": "asks.policy.history",
        "cli_path": "policy history",
        "group": "policy",
        "method": "GET",
        "path": "/ask-policy/versions",
        "operation_id": "listAskPolicyVersions",
        "summary": "Read ask policy version history",
        "why": "Read ask policy version history.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPolicyHistory.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Pass next_before to continue paging.",
        "adjacent_commands": [
            "asks.policy.confirm",
            "asks.policy.edit",
            "asks.policy.propose",
            "asks.policy.reject",
            "asks.policy.show"
        ],
        "go_method": "AsksPolicyHistory",
        "ts_method": "asksPolicyHistory"
    },
    {
        "command_id": "asks.policy.propose",
        "cli_path": "policy propose",
        "group": "policy",
        "method": "POST",
        "path": "/ask-policy/propose",
        "operation_id": "proposeAskPolicy",
        "summary": "Propose a policy merge patch for human review",
        "why": "Propose a policy merge patch for human review.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPolicyVersion.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Include readable event evidence and reuse the key on retry.",
        "body_schema": {
            "required": [
                {
                    "name": "base_version",
                    "type": "integer"
                },
                {
                    "name": "evidence",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "idempotency_key",
                    "type": "string"
                },
                {
                    "name": "patch",
                    "type": "object"
                },
                {
                    "name": "rationale",
                    "type": "string"
                },
                {
                    "name": "source_quote",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "notes_md",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "asks.policy.confirm",
            "asks.policy.edit",
            "asks.policy.history",
            "asks.policy.reject",
            "asks.policy.show"
        ],
        "go_method": "AsksPolicyPropose",
        "ts_method": "asksPolicyPropose"
    },
    {
        "command_id": "asks.policy.reject",
        "cli_path": "policy reject",
        "group": "policy",
        "method": "POST",
        "path": "/ask-policy/{version}/reject",
        "operation_id": "rejectAskPolicy",
        "summary": "Reject a proposed ask policy",
        "why": "Reject a proposed ask policy.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPolicyVersion.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "A human can reject a pending proposal.",
        "body_schema": {
            "optional": [
                {
                    "name": "decision_ref",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "version"
        ],
        "adjacent_commands": [
            "asks.policy.confirm",
            "asks.policy.edit",
            "asks.policy.history",
            "asks.policy.propose",
            "asks.policy.show"
        ],
        "go_method": "AsksPolicyReject",
        "ts_method": "asksPolicyReject"
    },
    {
        "command_id": "asks.policy.show",
        "cli_path": "policy show",
        "group": "policy",
        "method": "GET",
        "path": "/ask-policy",
        "operation_id": "getAskPolicy",
        "summary": "Read the workspace ask policy",
        "why": "Read the workspace ask policy.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPolicyResponse.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Version zero uses the built-in policy.",
        "adjacent_commands": [
            "asks.policy.confirm",
            "asks.policy.edit",
            "asks.policy.history",
            "asks.policy.propose",
            "asks.policy.reject"
        ],
        "go_method": "AsksPolicyShow",
        "ts_method": "asksPolicyShow"
    },
    {
        "command_id": "asks.presentation.get",
        "cli_path": "ask presentation",
        "group": "ask",
        "method": "GET",
        "path": "/asks/{ask_id}/presentation",
        "operation_id": "getAskPresentation",
        "summary": "Read an ask's current presentation and concurrency token",
        "why": "Improve clarity while preserving answer integrity.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPresentationState.",
        "error_codes": [
            "auth_required",
            "not_found"
        ],
        "concepts": [
            "inbox",
            "read"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Read presentation_revision before revising. Preserve request_key across retries.",
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.batch.create",
            "asks.lint",
            "asks.resolve",
            "asks.retire",
            "asks.revise",
            "asks.triage"
        ],
        "go_method": "AsksPresentationGet",
        "ts_method": "asksPresentationGet"
    },
    {
        "command_id": "asks.resolve",
        "cli_path": "ask resolve",
        "group": "ask",
        "method": "POST",
        "path": "/asks/{ask_id}/resolve",
        "operation_id": "resolveAsk",
        "summary": "Answer an ask under a ruling",
        "description": "A live asks.answer_under_ruling grant permits a verbatim proposed answer on a reversible ask, citing a readable active ruling.",
        "why": "Answer an ask under a ruling.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the updated ask metadata or the answer event.",
        "error_codes": [
            "auth_required",
            "grant_required",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "asks"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Core checks the grant and current ask in the write transaction.",
        "body_schema": {
            "optional": [
                {
                    "name": "answer",
                    "type": "string"
                },
                {
                    "name": "under",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.batch.create",
            "asks.lint",
            "asks.presentation.get",
            "asks.retire",
            "asks.revise",
            "asks.triage"
        ],
        "go_method": "AsksResolve",
        "ts_method": "asksResolve"
    },
    {
        "command_id": "asks.retire",
        "cli_path": "ask retire",
        "group": "ask",
        "method": "POST",
        "path": "/asks/{ask_id}/retire",
        "operation_id": "retireAsk",
        "summary": "Retire a stale open ask, or undo its retirement",
        "description": "Same authorization and visibility as ask revise. Retiring atomically closes an open ask as withdrawn_as_stale, records who, why and evidence, and posts a card-thread notification message addressed to its original requester. The resolution points to an ask-visible status record containing no evidence or curator audit refs, with run attribution stripped. A separate curator audit retains evidence, unredacted reason and run attribution and may be private. Status, await and notice use only the ask-visible record. Persisted public records are checked for requester visibility inside the write transaction. Undo links the original pair by retirement_event_ref and audit_key, without requiring the requester to read private evidence or attribution. Retirement and undo never enqueue answer deliveries, bridge/runtime wakes, webhooks or continuation callbacks. Registrations remain armed for a real answer after reopening. It is never a human answer. Options, requester, presentation, routing and deadlines remain intact. Undo requires if_retirement from the retirement result or ask outcome; only that still-current retirement may be reopened. Expired asks and asks whose subject is closed cannot be reopened. request_key replays atomically. Retired inbox links and answer buttons fail closed as no longer open.",
        "why": "Remove stale asks reversibly without fabricating a human decision.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskRetirementResult.",
        "error_codes": [
            "auth_required",
            "forbidden",
            "not_found",
            "invalid_request",
            "conflict"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Supply reason and evidence to retire. Undo uses if_retirement from anx await or the retirement result. Preserve request_key after an uncertain result.",
        "body_schema": {
            "required": [
                {
                    "name": "request_key",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "evidence",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "if_retirement",
                    "type": "string"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "undo",
                    "type": "boolean"
                }
            ]
        },
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.batch.create",
            "asks.lint",
            "asks.presentation.get",
            "asks.resolve",
            "asks.revise",
            "asks.triage"
        ],
        "go_method": "AsksRetire",
        "ts_method": "asksRetire"
    },
    {
        "command_id": "asks.retire_by_subject_key",
        "cli_path": "",
        "method": "POST",
        "path": "/asks/retire",
        "operation_id": "retireAsksBySubjectKey",
        "summary": "Retire every open ask about one subject_key",
        "description": "Closes each open ask the caller can see whose payload.subject_key equals subject_key, exactly as POST /asks/{ask_id}/retire does for one ask: withdrawn_as_stale with reason and evidence, audited, and never a human answer. For external systems that settled the thing being decided (a merged pull request, a closed issue) and do not track ask ids. A key with more than 500 open asks is refused (400) before any change, so success always means none is left open. No open ask is a success with an empty retired list, so retries and a second adapter are idempotent. Each retirement replays under a key derived from request_key and the ask id. Asks that closed meanwhile, and access-request asks, are listed in skipped.",
        "why": "Close stale asks about an externally settled subject in one idempotent call.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskSubjectKeyRetirementResult.",
        "error_codes": [
            "auth_required",
            "forbidden",
            "invalid_request",
            "conflict"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "CLI is anx ask retire --subject-key KEY --reason TEXT --evidence REF. Preserve request_key after an uncertain result.",
        "body_schema": {
            "required": [
                {
                    "name": "evidence",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "subject_key",
                    "type": "string"
                }
            ]
        },
        "go_method": "AsksRetireBySubjectKey",
        "ts_method": "asksRetireBySubjectKey"
    },
    {
        "command_id": "asks.revise",
        "cli_path": "ask revise",
        "group": "ask",
        "method": "POST",
        "path": "/asks/{ask_id}/revise",
        "operation_id": "reviseAskPresentation",
        "summary": "Rewrite only the presentation of an open ask, or undo its last rewrite",
        "description": "The requester, a human member, or an explicitly granted auth-admin agent may revise a visible ask. The ask and subject card visibility rules still apply. if_revision is the separate presentation_revision (initially zero), never a card decision revision. request_key atomically replays the original result; changing its body conflicts. Only title, situation, impact, recommendation, alternatives, if_no_answer and details may be patched. Null clears an optional field. Unknown fields at every level are rejected. All answer options, proposals, recommended index, requester, subject, kind, routing, deadlines and revision-guarded semantics remain unchanged. Undo appends a revision restoring the previous presentation; it never erases audit history. Original always means the requester's immutable first presentation, supplied separately from previous. Closed asks conflict.",
        "why": "Improve clarity while preserving answer integrity.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns AskPresentationState.",
        "error_codes": [
            "auth_required",
            "forbidden",
            "not_found",
            "invalid_request",
            "conflict"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Read presentation_revision before revising. Preserve request_key across retries.",
        "body_schema": {
            "required": [
                {
                    "name": "if_revision",
                    "type": "integer"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "presentation.alternatives",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "presentation.details",
                    "type": "string"
                },
                {
                    "name": "presentation.if_no_answer",
                    "type": "string"
                },
                {
                    "name": "presentation.impact",
                    "type": "string"
                },
                {
                    "name": "presentation.recommendation.action",
                    "type": "string"
                },
                {
                    "name": "presentation.recommendation.why",
                    "type": "string"
                },
                {
                    "name": "presentation.situation",
                    "type": "string"
                },
                {
                    "name": "presentation.title",
                    "type": "string"
                },
                {
                    "name": "undo",
                    "type": "boolean"
                }
            ]
        },
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.batch.create",
            "asks.lint",
            "asks.presentation.get",
            "asks.resolve",
            "asks.retire",
            "asks.triage"
        ],
        "go_method": "AsksRevise",
        "ts_method": "asksRevise"
    },
    {
        "command_id": "asks.stream",
        "cli_path": "asks stream",
        "group": "asks",
        "method": "GET",
        "path": "/stream/asks/{ask_id}",
        "operation_id": "streamAskOutcome",
        "summary": "Await one durable ask outcome",
        "why": "Await one ask with indexed point reads and no projection recomputation.",
        "input_mode": "none",
        "streaming": {
            "mode": "sse"
        },
        "output_envelope": "SSE outcome contains AskOutcome; stream ends on terminal state. While the ask is open, each new human reply on its inbox thread is also sent as a followup event carrying AskHumanReply plus ask_id and inbox_thread_ref; replies already in the first outcome are not repeated.",
        "error_codes": [
            "not_found",
            "auth_required"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Current resource access applies on every poll.",
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.delivery",
            "asks.get",
            "asks.subscribe"
        ],
        "go_method": "AsksStream",
        "ts_method": "asksStream"
    },
    {
        "command_id": "asks.subscribe",
        "cli_path": "asks subscribe",
        "group": "asks",
        "method": "POST",
        "path": "/asks/{ask_id}/subscriptions",
        "operation_id": "subscribeAsk",
        "summary": "Subscribe to one ask",
        "why": "Subscribe to one ask.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns subscription or receipt.",
        "error_codes": [
            "not_found",
            "auth_required",
            "invalid_request",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Requester-only subscription; webhook secrets are returned once and encrypted at rest. Labels must not contain secrets.",
        "body_schema": {
            "required": [
                {
                    "name": "kind",
                    "type": "string",
                    "enum_values": [
                        "await",
                        "bridge",
                        "webhook"
                    ]
                },
                {
                    "name": "label",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "url",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.delivery",
            "asks.get",
            "asks.stream"
        ],
        "go_method": "AsksSubscribe",
        "ts_method": "asksSubscribe"
    },
    {
        "command_id": "asks.triage",
        "cli_path": "ask triage",
        "group": "ask",
        "method": "POST",
        "path": "/asks/{ask_id}/triage",
        "operation_id": "triageAsk",
        "summary": "Triage an ask",
        "description": "A live asks.triage grant permits changes to the topic, priority or a note.",
        "why": "Triage an ask.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the updated ask metadata or the answer event.",
        "error_codes": [
            "auth_required",
            "grant_required",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "asks"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Core checks the grant and current ask in the write transaction.",
        "body_schema": {
            "optional": [
                {
                    "name": "note",
                    "type": "string"
                },
                {
                    "name": "priority",
                    "type": "string",
                    "enum_values": [
                        "p0",
                        "p1",
                        "p2",
                        "p3"
                    ]
                },
                {
                    "name": "topic",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "ask_id"
        ],
        "adjacent_commands": [
            "asks.batch.create",
            "asks.lint",
            "asks.presentation.get",
            "asks.resolve",
            "asks.retire",
            "asks.revise"
        ],
        "go_method": "AsksTriage",
        "ts_method": "asksTriage"
    },
    {
        "command_id": "attention.changes",
        "cli_path": "attention changes",
        "group": "attention",
        "method": "GET",
        "path": "/attention/changes",
        "operation_id": "getAttentionChanges",
        "summary": "Read dashboard changes without moving its visit marker",
        "why": "Read dashboard changes without moving its visit marker",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns workspace-local attention records.",
        "error_codes": [
            "auth_required",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "attention",
            "cards"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Pure records and deterministic rules. Reads never advance human visits.",
        "adjacent_commands": [
            "attention.visits"
        ],
        "go_method": "AttentionChanges",
        "ts_method": "attentionChanges"
    },
    {
        "command_id": "attention.visits",
        "cli_path": "attention visits",
        "group": "attention",
        "method": "POST",
        "path": "/attention/visits",
        "operation_id": "recordAttentionVisit",
        "summary": "Record the authenticated principal dashboard visit",
        "why": "Record the authenticated principal dashboard visit",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns workspace-local attention records.",
        "error_codes": [
            "auth_required",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "attention",
            "cards"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Pure records and deterministic rules. Reads never advance human visits.",
        "body_schema": {
            "required": [
                {
                    "name": "scope_ref",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "attention.changes"
        ],
        "go_method": "AttentionVisits",
        "ts_method": "attentionVisits"
    },
    {
        "command_id": "auth.access-requests.approve",
        "cli_path": "auth access-requests approve",
        "group": "auth",
        "method": "POST",
        "path": "/auth/access-requests/{request_id}/approve",
        "operation_id": "approveAccessRequest",
        "summary": "Approve an access request",
        "description": "Human only. Atomically adds the requested grants to the agent's current grants (never removes one) through the same validation and agent_grants_changed audit as auth.grants.set, records access_request_approved, and records an approved Inbox response. Same decision retries are idempotent and never reapply a grant revoked since; opposite decisions conflict. Revoked or archived requesters cannot be approved, and an expired request returns 409 access_request_expired.",
        "why": "Request and review explicit workspace authority.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AccessRequestResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "agent_revoked",
            "human_required",
            "invalid_json",
            "invalid_request",
            "request_too_large",
            "not_found",
            "conflict",
            "access_request_expired",
            "adapter_admin_refused",
            "agent_archived",
            "quota_exceeded",
            "primitives_unavailable"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Agents request their own grant. Humans alone decide requests and read the Access queue.",
        "path_params": [
            "request_id"
        ],
        "adjacent_commands": [
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAccessRequestsApprove",
        "ts_method": "authAccessRequestsApprove"
    },
    {
        "command_id": "auth.access-requests.deny",
        "cli_path": "auth access-requests deny",
        "group": "auth",
        "method": "POST",
        "path": "/auth/access-requests/{request_id}/deny",
        "operation_id": "denyAccessRequest",
        "summary": "Deny an access request",
        "description": "Human only. Records a denied request, an optional reason the requesting agent can read, access_request_denied in the auth audit log, and a rejected Inbox response, without granting authority. Same decision retries are idempotent; opposite decisions conflict. An expired request returns 409 access_request_expired. The agent may ask again afterwards.",
        "why": "Request and review explicit workspace authority.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "body_optional": true,
            "flags": [
                {
                    "name": "reason",
                    "body_path": "reason",
                    "description": "Why the request was denied; the requesting agent sees it."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AccessRequestResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "agent_revoked",
            "agent_archived",
            "human_required",
            "invalid_json",
            "invalid_request",
            "request_too_large",
            "not_found",
            "conflict",
            "access_request_expired",
            "quota_exceeded",
            "primitives_unavailable"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Agents request their own grant. Humans alone decide requests and read the Access queue.",
        "body_schema": {
            "optional": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "request_id"
        ],
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAccessRequestsDeny",
        "ts_method": "authAccessRequestsDeny"
    },
    {
        "command_id": "auth.access-requests.list",
        "cli_path": "auth access-requests list",
        "group": "auth",
        "method": "GET",
        "path": "/auth/access-requests",
        "operation_id": "listAccessRequests",
        "summary": "List pending access requests",
        "description": "Human only. Lists unexpired pending requests in creation order, including requester identity, host, requested grants, reason, expiry and Inbox correlation. A pending request expires 14 days after it was made and then stops being listed or counted.",
        "why": "Request and review explicit workspace authority.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AccessRequestsResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "agent_required",
            "human_required",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Agents request their own grant. Humans alone decide requests and read the Access queue.",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAccessRequestsList",
        "ts_method": "authAccessRequestsList"
    },
    {
        "command_id": "auth.access-requests.request",
        "cli_path": "auth access-requests request",
        "group": "auth",
        "method": "POST",
        "path": "/auth/access-requests",
        "operation_id": "createAccessRequest",
        "summary": "Request one or more named grants",
        "description": "Agent only. Requests grants for the authenticated principal, with a nonempty reason. Send `grants` (one to three of access.admin, asks.triage, asks.answer_under_ruling) or the older single `grant`; auth-admin is an alias of access.admin. asks.* grants are only for host agents, and adapter names (claude, codex, cursor, omp, generic) cannot request access.admin (400 adapter_admin_refused). Grants the agent already holds are dropped; if none remain the request fails with 409 already_granted. While a pending request already covers the remaining grants, retries return it unchanged (same id, original reason). After a denial, an expiry, or a later revoke the agent may ask again. Pending requests expire after 14 days. Creates a review Inbox item and records access_request_submitted in the auth audit log.",
        "why": "Request and review explicit workspace authority.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "grant",
                    "body_path": "grants",
                    "required": true,
                    "description": "Grant to request; repeat for several: access.admin, asks.triage or asks.answer_under_ruling (auth-admin is accepted for access.admin)."
                },
                {
                    "name": "reason",
                    "body_path": "reason",
                    "required": true,
                    "description": "Why this agent needs the grants."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AccessRequestResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "agent_required",
            "human_required",
            "invalid_request",
            "adapter_admin_refused",
            "already_granted",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Agents request their own grants and await access-request:\u003cid\u003e on the existing ask stream (approved exits 0, denied 9, expired 12). Humans alone decide requests and read the Access queue. Another agent cannot read the request.",
        "body_schema": {
            "required": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "grant",
                    "type": "string",
                    "enum_values": [
                        "access.admin",
                        "asks.answer_under_ruling",
                        "asks.triage",
                        "auth-admin"
                    ]
                },
                {
                    "name": "grants",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAccessRequestsRequest",
        "ts_method": "authAccessRequestsRequest"
    },
    {
        "command_id": "auth.access-requests.summary",
        "cli_path": "auth access-requests summary",
        "group": "auth",
        "method": "GET",
        "path": "/auth/access/summary",
        "operation_id": "getAccessSummary",
        "summary": "Count pending access actions",
        "description": "Human only. Cheap pending count covering pending access requests and unexpired pending or approved host enrollments awaiting completion.",
        "why": "Request and review explicit workspace authority.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AccessSummary`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "agent_required",
            "human_required",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Agents request their own grant. Humans alone decide requests and read the Access queue.",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAccessRequestsSummary",
        "ts_method": "authAccessRequestsSummary"
    },
    {
        "command_id": "auth.admins.grant",
        "cli_path": "auth admins grant",
        "group": "auth",
        "method": "POST",
        "path": "/auth/admins/{principal_id}/grant",
        "operation_id": "grantAuthAdmin",
        "summary": "Grant agent auth-admin grants",
        "description": "Human only. Grant or revoke fleet administration on an active agent principal. Agents may decide enrollments, manage enrollment tokens, revoke other hosts, and read inventory/audit; principal and human invite revocation remain human-only. Idempotent, audited when changed, and effective on its next request even with an existing access token. Adapter names on a host (claude, codex, cursor, omp, generic) cannot be granted (400 adapter_admin_refused) and an archived agent cannot be granted (409 agent_archived); revoking stays allowed for both.",
        "why": "Manage explicit workspace administration authority for agents.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AuthAdminResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "human_required",
            "invalid_request",
            "adapter_admin_refused",
            "agent_archived",
            "not_found"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Only a human can change a grant. No default grant is assigned to agents or hosts.",
        "path_params": [
            "principal_id"
        ],
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAdminsGrant",
        "ts_method": "authAdminsGrant"
    },
    {
        "command_id": "auth.admins.list",
        "cli_path": "auth admins list",
        "group": "auth",
        "method": "GET",
        "path": "/auth/admins",
        "operation_id": "listAuthAdmins",
        "summary": "List agent auth-admin grants",
        "description": "Human or auth-admin principal. Lists active explicitly granted agents only, ordered by username and id in pages of at most 200; humans retain their existing administration rights.",
        "why": "Manage explicit workspace administration authority for agents.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AuthAdminsResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "invalid_request"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Only a human can change a grant. No default grant is assigned to agents or hosts.",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAdminsList",
        "ts_method": "authAdminsList"
    },
    {
        "command_id": "auth.admins.revoke",
        "cli_path": "auth admins revoke",
        "group": "auth",
        "method": "POST",
        "path": "/auth/admins/{principal_id}/revoke",
        "operation_id": "revokeAuthAdmin",
        "summary": "Revoke agent auth-admin grants",
        "description": "Human only. Grant or revoke fleet administration on an active agent principal. Agents may decide enrollments, manage enrollment tokens, revoke other hosts, and read inventory/audit; principal and human invite revocation remain human-only. Idempotent, audited when changed, and effective on its next request even with an existing access token.",
        "why": "Manage explicit workspace administration authority for agents.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `AuthAdminResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "human_required",
            "invalid_request",
            "not_found"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Only a human can change a grant. No default grant is assigned to agents or hosts.",
        "path_params": [
            "principal_id"
        ],
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAdminsRevoke",
        "ts_method": "authAdminsRevoke"
    },
    {
        "command_id": "auth.audit.list",
        "cli_path": "auth audit list",
        "group": "auth",
        "method": "GET",
        "path": "/auth/audit",
        "operation_id": "listAuthAudit",
        "summary": "List auth audit entries",
        "why": "Operator audit trail for auth-sensitive actions.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns audit list JSON.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "auth",
            "audit"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthAuditList",
        "ts_method": "authAuditList"
    },
    {
        "command_id": "auth.bootstrap.status",
        "cli_path": "auth bootstrap status",
        "group": "auth",
        "method": "GET",
        "path": "/auth/bootstrap/status",
        "operation_id": "getAuthBootstrapStatus",
        "summary": "Bootstrap registration availability",
        "why": "Report whether first-human passkey bootstrap registration is still available; hosts cannot bootstrap.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ bootstrap_registration_available, dev_passkey_bypass_available? }`, where the dev bypass field reflects the effective local-only passkey bypass capability.",
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthBootstrapStatus",
        "ts_method": "authBootstrapStatus"
    },
    {
        "command_id": "auth.grants.set",
        "cli_path": "auth grants set",
        "group": "auth",
        "method": "PUT",
        "path": "/auth/principals/{principal_id}/grants",
        "operation_id": "setPrincipalGrants",
        "summary": "Set an agent's permissions",
        "description": "A human replaces the explicit grants for a live agent and the change is audited as agent_grants_changed with the previous and new grants. Send `expected_grants` (the grants you last read) to make the write conditional: when they differ from the current grants core changes nothing and returns 409 grants_conflict with `error.details.current_grants`. Omitting it keeps the older unconditional replace. Replaying a request key returns the original result. access.admin cannot be added to an adapter name on a host (claude, codex, cursor, omp, generic): 400 adapter_admin_refused; an adapter that already holds it keeps it until a person removes it. An archived agent's grants can be removed but not added (409 agent_archived). asks.* grants need a host agent.",
        "why": "Change which structural actions an agent is allowed to take.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the agent principal ID, its grants and the grants it held before.",
        "error_codes": [
            "auth_required",
            "human_required",
            "invalid_request",
            "adapter_admin_refused",
            "agent_archived",
            "not_found",
            "conflict",
            "grants_conflict"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Only a human can change agent permissions.",
        "body_schema": {
            "required": [
                {
                    "name": "grants",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "expected_grants",
                    "type": "list\u003cstring\u003e"
                }
            ]
        },
        "path_params": [
            "principal_id"
        ],
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthGrantsSet",
        "ts_method": "authGrantsSet"
    },
    {
        "command_id": "auth.invites.create",
        "cli_path": "auth invites create",
        "group": "auth",
        "method": "POST",
        "path": "/auth/invites",
        "operation_id": "createAuthInvite",
        "summary": "Create invite token",
        "description": "Human only. Auth-admin agents cannot issue human identity or credential invitations.",
        "why": "Issue a one-time invite for a human principal; kind must be human.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ invite, token }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "human_required"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "body_schema": {
            "required": [
                {
                    "name": "kind",
                    "type": "string",
                    "enum_values": [
                        "human"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "expires_at",
                    "type": "datetime"
                }
            ]
        },
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthInvitesCreate",
        "ts_method": "authInvitesCreate"
    },
    {
        "command_id": "auth.invites.list",
        "cli_path": "auth invites list",
        "group": "auth",
        "method": "GET",
        "path": "/auth/invites",
        "operation_id": "listAuthInvites",
        "summary": "List invite tokens",
        "why": "Operator listing of outstanding invites.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ invites }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthInvitesList",
        "ts_method": "authInvitesList"
    },
    {
        "command_id": "auth.invites.revoke",
        "cli_path": "auth invites revoke",
        "group": "auth",
        "method": "POST",
        "path": "/auth/invites/{invite_id}/revoke",
        "operation_id": "revokeAuthInvite",
        "summary": "Revoke invite",
        "description": "Human only, revalidated in the mutation transaction. Agents cannot revoke human recovery invitations.",
        "why": "Invalidate an outstanding invite by id.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ invite }`.",
        "error_codes": [
            "human_required",
            "auth_required",
            "invalid_request",
            "not_found",
            "invalid_token"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "path_params": [
            "invite_id"
        ],
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthInvitesRevoke",
        "ts_method": "authInvitesRevoke"
    },
    {
        "command_id": "auth.passkey.dev.login",
        "cli_path": "auth passkey dev login",
        "group": "auth",
        "method": "POST",
        "path": "/auth/passkey/dev/login",
        "operation_id": "passkeyDevLogin",
        "summary": "Issue session for passkey principal without WebAuthn (dev only)",
        "why": "Local development bypass when ANX_ALLOW_PASSKEY_DEV_BYPASS=1 and the workspace carries the local-only .anx-dev-insecure-auth marker; optional username or display_name, or sole passkey principal.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ agent, tokens }`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "dev_passkey_bypass_disabled"
        ],
        "concepts": [
            "auth",
            "passkeys"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthPasskeyDevLogin",
        "ts_method": "authPasskeyDevLogin"
    },
    {
        "command_id": "auth.passkey.dev.register",
        "cli_path": "auth passkey dev register",
        "group": "auth",
        "method": "POST",
        "path": "/auth/passkey/dev/register",
        "operation_id": "passkeyDevRegister",
        "summary": "Complete passkey registration without WebAuthn (dev only)",
        "why": "Local development bypass for human onboarding when ANX_ALLOW_PASSKEY_DEV_BYPASS=1 and the workspace carries the local-only .anx-dev-insecure-auth marker; stores a synthetic credential. Optional existing_actor_id links a pre-seeded actor when ANX_DEV_REGISTER_LINKED_ACTORS=1.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ agent, tokens }`.",
        "error_codes": [
            "invalid_request",
            "invalid_token",
            "dev_passkey_bypass_disabled"
        ],
        "concepts": [
            "auth",
            "passkeys"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthPasskeyDevRegister",
        "ts_method": "authPasskeyDevRegister"
    },
    {
        "command_id": "auth.passkey.login.options",
        "cli_path": "auth passkey login options",
        "group": "auth",
        "method": "POST",
        "path": "/auth/passkey/login/options",
        "operation_id": "passkeyLoginOptions",
        "summary": "Begin passkey login",
        "why": "WebAuthn assertion challenge for returning principals.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ session_id, options }`.",
        "error_codes": [
            "invalid_request",
            "human_required"
        ],
        "concepts": [
            "auth",
            "passkeys"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthPasskeyLoginOptions",
        "ts_method": "authPasskeyLoginOptions"
    },
    {
        "command_id": "auth.passkey.login.verify",
        "cli_path": "auth passkey login verify",
        "group": "auth",
        "method": "POST",
        "path": "/auth/passkey/login/verify",
        "operation_id": "passkeyLoginVerify",
        "summary": "Complete passkey login",
        "why": "Verify WebAuthn assertion and issue tokens.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ agent, tokens }`.",
        "error_codes": [
            "invalid_request",
            "invalid_token",
            "human_required"
        ],
        "concepts": [
            "auth",
            "passkeys"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthPasskeyLoginVerify",
        "ts_method": "authPasskeyLoginVerify"
    },
    {
        "command_id": "auth.passkey.register.options",
        "cli_path": "auth passkey register options",
        "group": "auth",
        "method": "POST",
        "path": "/auth/passkey/register/options",
        "operation_id": "passkeyRegisterOptions",
        "summary": "Begin passkey registration",
        "why": "WebAuthn registration challenge for workspace humans.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ session_id, options }`.",
        "error_codes": [
            "invalid_request",
            "human_required"
        ],
        "concepts": [
            "auth",
            "passkeys"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthPasskeyRegisterOptions",
        "ts_method": "authPasskeyRegisterOptions"
    },
    {
        "command_id": "auth.passkey.register.verify",
        "cli_path": "auth passkey register verify",
        "group": "auth",
        "method": "POST",
        "path": "/auth/passkey/register/verify",
        "operation_id": "passkeyRegisterVerify",
        "summary": "Complete passkey registration",
        "why": "Verify WebAuthn attestation and issue tokens.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ agent, tokens }` for a human passkey principal.",
        "error_codes": [
            "invalid_request",
            "invalid_token",
            "human_required"
        ],
        "concepts": [
            "auth",
            "passkeys"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.principals.list",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthPasskeyRegisterVerify",
        "ts_method": "authPasskeyRegisterVerify"
    },
    {
        "command_id": "auth.principals.list",
        "cli_path": "auth principals list",
        "group": "auth",
        "method": "GET",
        "path": "/auth/principals",
        "operation_id": "listAuthPrincipals",
        "summary": "List principals",
        "description": "Administrator principal inventory. Summaries include grants and the legacy auth_admin flag.",
        "why": "Operator visibility into registered principals for the workspace.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns principal list JSON.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.revoke",
            "auth.token"
        ],
        "go_method": "AuthPrincipalsList",
        "ts_method": "authPrincipalsList"
    },
    {
        "command_id": "auth.principals.revoke",
        "cli_path": "auth principals revoke",
        "group": "auth",
        "method": "POST",
        "path": "/auth/principals/{principal_id}/revoke",
        "operation_id": "revokeAuthPrincipal",
        "summary": "Revoke principal by agent id",
        "description": "Human only, revalidated in the mutation transaction. Agents cannot administratively revoke any principal or use the human lockout override.",
        "why": "Administrative revocation of a principal linkage.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns result JSON.",
        "error_codes": [
            "human_required",
            "auth_required",
            "invalid_request",
            "not_found",
            "invalid_token",
            "conflict"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "path_params": [
            "principal_id"
        ],
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.token"
        ],
        "go_method": "AuthPrincipalsRevoke",
        "ts_method": "authPrincipalsRevoke"
    },
    {
        "command_id": "auth.token",
        "cli_path": "auth token",
        "group": "auth",
        "method": "POST",
        "path": "/auth/token",
        "operation_id": "issueAuthToken",
        "summary": "Exchange host assertion or refresh auth tokens",
        "description": "grant_type=host_assertion requires host_id, key_id, agent_name, signed_at, signature. Sign UTF-8 bytes of `anx-host-agent-token|\u003chost_id\u003e|\u003ckey_id\u003e|\u003cagent_name\u003e|\u003csigned_at\u003e` with the host Ed25519 key and send base64 signature. signed_at is RFC3339 UTC, within 5 minutes of server time. Core atomically records a hash of message and signature; replay fails. The name is lowercase `[a-z][a-z0-9-]*` (1–32 characters). Discovered adapters use claude, codex, cursor, omp, or generic; other names are explicit personas. The returned agent handle is `\u003cagent_name\u003e.\u003chost_slug\u003e`. Missing agents are created lazily with a stable actor ID unless create is false, which returns persona_unknown and inserts nothing. Excluded names, manually archived names (agent_archived; a human restores them on the Access page), revoked agents, and revoked hosts receive no token; a manually archived name is never silently re-created. A name the inactivity sweep archived (archived_reason inactive) is only hidden: this assertion unarchives it for the same principal, records one `host_agent_unarchived` audit event with reason reused, clears any grant the principal still held, and mints normally. When a call creates a new persona, the response sets `registered: true` and lists up to five active names on the same host that share its stem (trailing `-rN`, `-vN` or `-N` removed) in `similar_names`. Host grants return only a short-lived agent access token, no refresh token. Existing grants apply only to their existing eligible principals; agent-key assertion cannot mint derived agents. grant_type=workspace_human_grant and workspace_managed_agent_grant exchange a signed grant from the configured trusted issuer; send issue_refresh_token=false to receive an access token without a refresh token. Grant exchanges are rate limited per caller address (each attempt reserves a request before signature work; grants that verify and are unused return it) and per principal and grant type for grants that verify (issuer and subject for humans; issuer, workspace, organization and slot for managed agents); replays never spend the principal budget. Both return 429 with Retry-After. SQLite writer contention returns a recoverable 503 busy error with Retry-After; retry signed requests with a fresh proof.",
        "why": "Assertion or refresh-token exchange for bearer access.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Host assertion returns `{ agent, tokens: { access_token, token_type, expires_in } }`; other grants retain their existing `{ tokens }` envelope.",
        "error_codes": [
            "invalid_request",
            "invalid_token",
            "key_mismatch",
            "host_revoked",
            "agent_excluded",
            "agent_archived",
            "agent_handle_taken",
            "agent_revoked",
            "persona_unknown",
            "rate_limited",
            "auth_unavailable",
            "busy"
        ],
        "concepts": [
            "auth"
        ],
        "stability": "beta",
        "surface": "utility",
        "body_schema": {
            "required": [
                {
                    "name": "grant_type",
                    "type": "string",
                    "enum_values": [
                        "assertion",
                        "host_assertion",
                        "refresh_token",
                        "workspace_human_grant",
                        "workspace_managed_agent_grant"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "agent_id",
                    "type": "string"
                },
                {
                    "name": "agent_name",
                    "type": "string"
                },
                {
                    "name": "assertion",
                    "type": "string"
                },
                {
                    "name": "create",
                    "type": "boolean"
                },
                {
                    "name": "host_id",
                    "type": "string"
                },
                {
                    "name": "issue_refresh_token",
                    "type": "boolean"
                },
                {
                    "name": "key_id",
                    "type": "string"
                },
                {
                    "name": "refresh_token",
                    "type": "string"
                },
                {
                    "name": "signature",
                    "type": "string"
                },
                {
                    "name": "signed_at",
                    "type": "datetime"
                }
            ]
        },
        "adjacent_commands": [
            "auth.access-requests.approve",
            "auth.access-requests.deny",
            "auth.access-requests.list",
            "auth.access-requests.request",
            "auth.access-requests.summary",
            "auth.admins.grant",
            "auth.admins.list",
            "auth.admins.revoke",
            "auth.audit.list",
            "auth.bootstrap.status",
            "auth.grants.set",
            "auth.invites.create",
            "auth.invites.list",
            "auth.invites.revoke",
            "auth.passkey.dev.login",
            "auth.passkey.dev.register",
            "auth.passkey.login.options",
            "auth.passkey.login.verify",
            "auth.passkey.register.options",
            "auth.passkey.register.verify",
            "auth.principals.list",
            "auth.principals.revoke"
        ],
        "go_method": "AuthToken",
        "ts_method": "authToken"
    },
    {
        "command_id": "boards.archive",
        "cli_path": "boards archive",
        "group": "boards",
        "method": "POST",
        "path": "/boards/{board_id}/archive",
        "operation_id": "archiveBoard",
        "summary": "Archive board",
        "why": "Soft-archive a board and derive its lifecycle state from archived_at.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsArchive",
        "ts_method": "boardsArchive"
    },
    {
        "command_id": "boards.cards.batch_add",
        "cli_path": "boards cards create-batch",
        "group": "boards",
        "method": "POST",
        "path": "/boards/{board_id}/cards/batch",
        "operation_id": "batchCreateBoardCards",
        "summary": "Batch create cards on board",
        "why": "Create multiple cards in one transaction using a single board concurrency token.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board, cards }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "cards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "items",
                    "type": "list\u003cany\u003e"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_board_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsCardsBatchAdd",
        "ts_method": "boardsCardsBatchAdd"
    },
    {
        "command_id": "boards.cards.get",
        "cli_path": "boards cards get",
        "group": "boards",
        "method": "GET",
        "path": "/boards/{board_id}/cards/{card_id}",
        "operation_id": "getBoardCard",
        "summary": "Get board-scoped card",
        "why": "Resolve a card through its board membership context.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "boards",
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "board_id",
            "card_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsCardsGet",
        "ts_method": "boardsCardsGet"
    },
    {
        "command_id": "boards.cards.list",
        "cli_path": "boards cards list",
        "group": "boards",
        "method": "GET",
        "path": "/boards/{board_id}/cards",
        "operation_id": "listBoardCards",
        "summary": "List board cards",
        "why": "List cards on one board in canonical order.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board_ref, board_handle, cards }`; internal board_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "boards",
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsCardsList",
        "ts_method": "boardsCardsList"
    },
    {
        "command_id": "boards.create",
        "cli_path": "boards create",
        "group": "boards",
        "method": "POST",
        "path": "/boards",
        "operation_id": "createBoard",
        "summary": "Create board",
        "why": "Create a durable board over topics and cards.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "board.document_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "board.pinned_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "board.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "board.title",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "board.column_schema",
                    "type": "object"
                },
                {
                    "name": "board.id",
                    "type": "string"
                },
                {
                    "name": "board.initiative_target",
                    "type": "integer"
                },
                {
                    "name": "board.primary_topic_ref",
                    "type": "string"
                },
                {
                    "name": "board.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "board.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "board.role",
                    "type": "string"
                },
                {
                    "name": "board.summary",
                    "type": "string"
                },
                {
                    "name": "board.thread_id",
                    "type": "string"
                },
                {
                    "name": "board.workspace_move",
                    "type": "object"
                }
            ]
        },
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsCreate",
        "ts_method": "boardsCreate"
    },
    {
        "command_id": "boards.get",
        "cli_path": "boards get",
        "group": "boards",
        "method": "GET",
        "path": "/boards/{board_id}",
        "operation_id": "getBoard",
        "summary": "Get board",
        "why": "Resolve canonical board state and summary.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board, summary }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "boards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsGet",
        "ts_method": "boardsGet"
    },
    {
        "command_id": "boards.list",
        "cli_path": "boards list",
        "group": "boards",
        "method": "GET",
        "path": "/boards",
        "operation_id": "listBoards",
        "summary": "List boards",
        "why": "Scan durable coordination boards and lightweight summaries.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ boards, next_cursor? }` (each `boards[]` item is `{ board, summary }` with `summary` a `BoardSummary` projection, not the board's text blurb).",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "boards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsList",
        "ts_method": "boardsList"
    },
    {
        "command_id": "boards.patch",
        "cli_path": "boards patch",
        "group": "boards",
        "method": "PATCH",
        "path": "/boards/{board_id}",
        "operation_id": "patchBoard",
        "summary": "Patch board",
        "why": "Update board metadata with optimistic concurrency.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "write",
            "concurrency"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ],
            "optional": [
                {
                    "name": "patch.document_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.initiative_target",
                    "type": "integer"
                },
                {
                    "name": "patch.pinned_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.primary_topic_ref",
                    "type": "string"
                },
                {
                    "name": "patch.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "patch.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "patch.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.role",
                    "type": "string"
                },
                {
                    "name": "patch.summary",
                    "type": "string"
                },
                {
                    "name": "patch.title",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsPatch",
        "ts_method": "boardsPatch"
    },
    {
        "command_id": "boards.purge",
        "cli_path": "boards purge",
        "group": "boards",
        "method": "POST",
        "path": "/boards/{board_id}/purge",
        "operation_id": "purgeBoard",
        "summary": "Permanently delete trashed board",
        "why": "Permanently delete a trashed board (human-gated).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ purged, board_ref, board_handle }`; internal board_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "human_only",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.restore",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsPurge",
        "ts_method": "boardsPurge"
    },
    {
        "command_id": "boards.restore",
        "cli_path": "boards restore",
        "group": "boards",
        "method": "POST",
        "path": "/boards/{board_id}/restore",
        "operation_id": "restoreBoard",
        "summary": "Restore board from trash",
        "why": "Clear trash lifecycle fields on a board after an explicit restore action.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.trash",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsRestore",
        "ts_method": "boardsRestore"
    },
    {
        "command_id": "boards.trash",
        "cli_path": "boards trash",
        "group": "boards",
        "method": "POST",
        "path": "/boards/{board_id}/trash",
        "operation_id": "trashBoard",
        "summary": "Move board to trash",
        "why": "Move board to trash with an explicit operator reason.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.unarchive",
            "boards.workspace"
        ],
        "go_method": "BoardsTrash",
        "ts_method": "boardsTrash"
    },
    {
        "command_id": "boards.unarchive",
        "cli_path": "boards unarchive",
        "group": "boards",
        "method": "POST",
        "path": "/boards/{board_id}/unarchive",
        "operation_id": "unarchiveBoard",
        "summary": "Unarchive board",
        "why": "Clear archived_at on a board (restore default list visibility).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.workspace"
        ],
        "go_method": "BoardsUnarchive",
        "ts_method": "boardsUnarchive"
    },
    {
        "command_id": "boards.workspace",
        "cli_path": "boards workspace",
        "group": "boards",
        "method": "GET",
        "path": "/boards/{board_id}/workspace",
        "operation_id": "getBoardWorkspace",
        "summary": "Get board workspace view",
        "why": "Load the operator-facing board workspace with cards, docs, and inbox sections.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board, primary_topic, cards, documents, inbox, board_summary, projection_freshness, board_summary_freshness, warnings, section_kinds, generated_at }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "boards",
            "workspace"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "board_id"
        ],
        "adjacent_commands": [
            "boards.archive",
            "boards.cards.batch_add",
            "boards.cards.get",
            "boards.cards.list",
            "boards.create",
            "boards.get",
            "boards.list",
            "boards.patch",
            "boards.purge",
            "boards.restore",
            "boards.trash",
            "boards.unarchive"
        ],
        "go_method": "BoardsWorkspace",
        "ts_method": "boardsWorkspace"
    },
    {
        "command_id": "bridge.add",
        "cli_path": "bridge add",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Pins enrolled workspace/host/actor identity, keeps existing resume roots, and explicitly enables independent jobs.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "identity_changed",
            "migration_blocked"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Pins enrolled workspace/host/actor identity, keeps existing resume roots, and explicitly enables independent jobs.",
        "examples": [
            {
                "title": "Operate the opt-in host bridge.",
                "command": "anx bridge add"
            }
        ],
        "adjacent_commands": [
            "bridge.doctor",
            "bridge.install",
            "bridge.reconcile",
            "bridge.remove",
            "bridge.run",
            "bridge.start",
            "bridge.status",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.doctor",
        "cli_path": "bridge doctor",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Checks host readiness, retained namespaces, migration state and elected Git writers.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "identity_changed",
            "migration_blocked"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Checks host readiness, retained namespaces, migration state and elected Git writers.",
        "examples": [
            {
                "title": "Operate the opt-in host bridge.",
                "command": "anx bridge doctor"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.install",
            "bridge.reconcile",
            "bridge.remove",
            "bridge.run",
            "bridge.start",
            "bridge.status",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.install",
        "cli_path": "bridge install",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Single host unit with ownership-verified migration; preview first. Never silently drops registrations.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "identity_changed",
            "migration_blocked"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Single host unit with ownership-verified migration; preview first. Never silently drops registrations.",
        "examples": [
            {
                "title": "Operate the opt-in host bridge.",
                "command": "anx bridge install"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.doctor",
            "bridge.reconcile",
            "bridge.remove",
            "bridge.run",
            "bridge.start",
            "bridge.status",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.reconcile",
        "cli_path": "bridge reconcile",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Inspects and settles wake runtime receipts left executing or uncertain after an interrupted run, so a registration can become ready again.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "receipt_unreadable"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Local only. Previews without --yes. --yes needs an explicit --outcome and --as, --workspace, --wakeup-id or --all; completed or failed reports the verified outcome on the wake's next delivery, discard fences it locally. Refuses while the recorded runtime process group or bridge still runs unless --force after confirming it is idle; never re-runs a wake.",
        "examples": [
            {
                "title": "Preview stuck wake receipts for one agent.",
                "command": "anx bridge reconcile --as worker --dry-run"
            },
            {
                "title": "Discard every stuck wake receipt on this host.",
                "command": "anx bridge reconcile --all --yes --outcome discard"
            },
            {
                "title": "Settle a verified failed wake.",
                "command": "anx bridge reconcile --as worker --workspace example --yes --outcome failed"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.doctor",
            "bridge.install",
            "bridge.remove",
            "bridge.run",
            "bridge.start",
            "bridge.status",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.remove",
        "cli_path": "bridge remove",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Removes a local agent registration without deleting retained commands or receipts; works after revocation.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Stops that registration on the next supervisor tick. Interrupted outcomes remain inspectable; no records are deleted.",
        "examples": [
            {
                "title": "Retire an agent from the host bridge.",
                "command": "anx bridge remove --as worker --workspace example"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.doctor",
            "bridge.install",
            "bridge.reconcile",
            "bridge.run",
            "bridge.start",
            "bridge.status",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.run",
        "cli_path": "bridge run",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Single host supervisor; no per-agent flags. All jobs and signed presence are explicit opt-in.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "identity_changed",
            "migration_blocked"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Single host supervisor; no per-agent flags. All jobs and signed presence are explicit opt-in.",
        "examples": [
            {
                "title": "Operate the opt-in host bridge.",
                "command": "anx bridge run"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.doctor",
            "bridge.install",
            "bridge.reconcile",
            "bridge.remove",
            "bridge.start",
            "bridge.status",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.start",
        "cli_path": "bridge start",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Starts only the canonical host service.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "identity_changed",
            "migration_blocked"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Starts only the canonical host service.",
        "examples": [
            {
                "title": "Operate the opt-in host bridge.",
                "command": "anx bridge start"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.doctor",
            "bridge.install",
            "bridge.reconcile",
            "bridge.remove",
            "bridge.run",
            "bridge.status",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.status",
        "cli_path": "bridge status",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Local host service and registration status.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "identity_changed",
            "migration_blocked"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Local host service and registration status.",
        "examples": [
            {
                "title": "Operate the opt-in host bridge.",
                "command": "anx bridge status"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.doctor",
            "bridge.install",
            "bridge.reconcile",
            "bridge.remove",
            "bridge.run",
            "bridge.start",
            "bridge.stop"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "bridge.stop",
        "cli_path": "bridge stop",
        "group": "bridge",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "why": "Stops only the canonical host service; interrupted callback outcomes require reconciliation.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "CLI envelope v2.",
        "error_codes": [
            "invalid_args",
            "invalid_flags",
            "identity_changed",
            "migration_blocked"
        ],
        "concepts": [
            "hosts",
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Stops only the canonical host service; interrupted callback outcomes require reconciliation.",
        "examples": [
            {
                "title": "Operate the opt-in host bridge.",
                "command": "anx bridge stop"
            }
        ],
        "adjacent_commands": [
            "bridge.add",
            "bridge.doctor",
            "bridge.install",
            "bridge.reconcile",
            "bridge.remove",
            "bridge.run",
            "bridge.start",
            "bridge.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "brief.decisions.get",
        "cli_path": "",
        "method": "GET",
        "path": "/brief/decisions/{ask_id}",
        "operation_id": "getBriefDecision",
        "summary": "Read one ask as a Decide decision",
        "description": "The decision card for one ask, whether or not it is inside the 50-item brief. `ask_id` is an event id, `event:\u003cid\u003e`, or the ask's inbox item id. A visible ask that is no longer open returns 409 not_open and no card. An unknown ask, or one that is not a decision for this caller, returns 404. An open batch member returns the group, so answering the permalink answers every open member.",
        "why": "A permalink must open an ask the brief cap left out, and must not call a still-open ask closed.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ decision }` using the brief.v1 decision shape. 409 not_open and 404 not_found have no decision.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found",
            "not_open",
            "brief_unavailable"
        ],
        "concepts": [
            "home",
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Point read. ask_id seeks brief_asks by primary key; an inbox item id seeks idx_brief_asks_inbox_item. The event and thread join by primary key. A batch loads at most 10 open siblings through idx_brief_asks_batch. No workspace scan.",
        "path_params": [
            "ask_id"
        ],
        "go_method": "BriefDecisionsGet",
        "ts_method": "briefDecisionsGet"
    },
    {
        "command_id": "brief.decisions.list",
        "cli_path": "",
        "method": "GET",
        "path": "/brief/decisions",
        "operation_id": "listBriefDecisions",
        "summary": "Page the caller's open asks past the brief cap",
        "description": "Open asks addressed to the caller, in the same order as brief.v1 decisions (deadline, then blocks, priority, age, id). The brief itself stops at 50. This page continues from an opaque cursor. `limit=0` returns the total and no rows, for the \"showing 50 of N\" label. A batch still counts each open member.",
        "why": "An open ask past the 50-item brief cap must stay reachable from Decide.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ decisions, total, next_cursor? }`. next_cursor is omitted on the last page.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "brief_unavailable"
        ],
        "concepts": [
            "home",
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "One equality seek per reader identity on idx_attention_asks_recipient (recipient, state), then a sort of that reader's open asks and LIMIT 50. COUNT uses the same index. Events and threads join by primary key. The page and the count are the reader's open asks, not the workspace. GET /brief is unchanged.",
        "go_method": "BriefDecisionsList",
        "ts_method": "briefDecisionsList"
    },
    {
        "command_id": "brief.get",
        "cli_path": "orient",
        "group": "orient",
        "method": "GET",
        "path": "/brief",
        "operation_id": "getBrief",
        "summary": "Read the caller's brief.v1 for this workspace",
        "description": "Decisions waiting on the caller, initiatives against their promises, the caller's own open asks and asks answered for them. Decide, Watch and `anx orient --json` all render this object.",
        "why": "One brief for the human surfaces and the agent orient loop.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "HTTP returns bare brief.v1. rollup=summary compacts each initiatives[] and loops[] rollup (counts kept; at most 10 children, past_promise then needs_viewer then existing order, nested rollup null, workstreams []); full is the default. CLI orient --json requests rollup=summary unless --full and preserves the response verbatim in result, plus a separate top-level workspace field (alias, base_url, source, other_aliases). Text mode omits rollup.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "home",
            "inbox",
            "cards"
        ],
        "stability": "stable",
        "surface": "projection",
        "agent_notes": "Principal-scoped passive read. Bounded per request — materialized facts, indexed lookups and at most 50 rows per section; durations are computed at read time. Counts and refs are filtered by the caller's access.",
        "go_method": "BriefGet",
        "ts_method": "briefGet"
    },
    {
        "command_id": "cards.archive",
        "cli_path": "cards archive",
        "group": "cards",
        "method": "POST",
        "path": "/cards/{card_id}/archive",
        "operation_id": "archiveCard",
        "summary": "Archive card",
        "why": "Soft-delete a first-class card by setting archived_at (board concurrency via if_board_updated_at).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board, card }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "already_trashed",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_board_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "if_latest_observation_id",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.archived_at",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.trashed_at",
                    "type": "string"
                },
                {
                    "name": "if_version",
                    "type": "integer"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsArchive",
        "ts_method": "cardsArchive"
    },
    {
        "command_id": "cards.create",
        "cli_path": "cards create",
        "group": "cards",
        "method": "POST",
        "path": "/cards",
        "operation_id": "createCard",
        "summary": "Create card (global path)",
        "why": "Create a card by supplying board_ref or board_handle in the request body. Use this canonical card workflow path for single-card creation.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board, card }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "card.title",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "after",
                    "type": "string"
                },
                {
                    "name": "board_handle",
                    "type": "string"
                },
                {
                    "name": "board_id",
                    "type": "string"
                },
                {
                    "name": "board_ref",
                    "type": "any"
                },
                {
                    "name": "card.after",
                    "type": "string"
                },
                {
                    "name": "card.after_card_id",
                    "type": "string"
                },
                {
                    "name": "card.assignee_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "card.before_card_id",
                    "type": "string"
                },
                {
                    "name": "card.card_id",
                    "type": "string"
                },
                {
                    "name": "card.column_key",
                    "type": "string",
                    "enum_values": [
                        "backlog",
                        "blocked",
                        "done",
                        "in_progress",
                        "ready",
                        "review"
                    ]
                },
                {
                    "name": "card.create_surface",
                    "type": "string",
                    "enum_values": [
                        "ask.auto_create",
                        "cards.create",
                        "mcp",
                        "work.create"
                    ]
                },
                {
                    "name": "card.definition_of_done",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "card.document_ref",
                    "type": "string"
                },
                {
                    "name": "card.due_at",
                    "type": "datetime"
                },
                {
                    "name": "card.handle",
                    "type": "string"
                },
                {
                    "name": "card.id",
                    "type": "string"
                },
                {
                    "name": "card.initiative",
                    "type": "boolean"
                },
                {
                    "name": "card.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "card.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "card.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "card.related_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "card.requested_by",
                    "type": "string"
                },
                {
                    "name": "card.resolution",
                    "type": "string",
                    "enum_values": [
                        "done"
                    ]
                },
                {
                    "name": "card.resolution_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "card.risk",
                    "type": "string",
                    "enum_values": [
                        "critical",
                        "high",
                        "low",
                        "medium"
                    ]
                },
                {
                    "name": "card.summary",
                    "type": "string"
                },
                {
                    "name": "card.topic_ref",
                    "type": "string"
                },
                {
                    "name": "card.under",
                    "type": "string"
                },
                {
                    "name": "create_surface",
                    "type": "string",
                    "enum_values": [
                        "ask.auto_create",
                        "cards.create",
                        "mcp",
                        "work.create"
                    ]
                },
                {
                    "name": "if_board_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "initiative",
                    "type": "boolean"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "requested_by",
                    "type": "string"
                },
                {
                    "name": "under",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "cards.archive",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsCreate",
        "ts_method": "cardsCreate"
    },
    {
        "command_id": "cards.get",
        "cli_path": "cards get",
        "group": "cards",
        "method": "GET",
        "path": "/cards/{card_id}",
        "operation_id": "getCard",
        "summary": "Get card",
        "why": "Resolve one first-class card by public ref or handle.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsGet",
        "ts_method": "cardsGet"
    },
    {
        "command_id": "cards.list",
        "cli_path": "cards list",
        "group": "cards",
        "method": "GET",
        "path": "/cards",
        "operation_id": "listCards",
        "summary": "List cards",
        "why": "Scan the canonical card store. `cards.*` is the store API; `work.*` is the operator Tasks projection over the same rows. Use this family for card workflow writes.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ cards }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsList",
        "ts_method": "cardsList"
    },
    {
        "command_id": "cards.move",
        "cli_path": "cards move",
        "group": "cards",
        "method": "POST",
        "path": "/cards/{card_id}/move",
        "operation_id": "moveCard",
        "summary": "Move card",
        "why": "Move a card between columns or boards using its first-class identity. board_ref changes primary membership; omission preserves it. The source board token and optional work version fence the atomic move and audit.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "outcome_unknown",
            "busy",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "boards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "column_key",
                    "type": "string",
                    "enum_values": [
                        "backlog",
                        "blocked",
                        "done",
                        "in_progress",
                        "ready",
                        "review"
                    ]
                },
                {
                    "name": "if_board_updated_at",
                    "type": "datetime"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "after_card_id",
                    "type": "string"
                },
                {
                    "name": "before_card_id",
                    "type": "string"
                },
                {
                    "name": "board_ref",
                    "type": "string"
                },
                {
                    "name": "if_version",
                    "type": "integer"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "resolution",
                    "type": "string",
                    "enum_values": [
                        "done"
                    ]
                },
                {
                    "name": "resolution_refs",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsMove",
        "ts_method": "cardsMove"
    },
    {
        "command_id": "cards.patch",
        "cli_path": "cards patch",
        "group": "cards",
        "method": "PATCH",
        "path": "/cards/{card_id}",
        "operation_id": "patchCard",
        "summary": "Patch card",
        "why": "Update card fields, including resolution and resolution refs.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "write",
            "concurrency"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "patch.assignee_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.document_ref",
                    "type": "string"
                },
                {
                    "name": "patch.due_at",
                    "type": "datetime"
                },
                {
                    "name": "patch.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "patch.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "patch.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.related_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.resolution",
                    "type": "string",
                    "enum_values": [
                        "done"
                    ]
                },
                {
                    "name": "patch.resolution_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.risk",
                    "type": "string",
                    "enum_values": [
                        "critical",
                        "high",
                        "low",
                        "medium"
                    ]
                },
                {
                    "name": "patch.topic_ref",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsPatch",
        "ts_method": "cardsPatch"
    },
    {
        "command_id": "cards.purge",
        "cli_path": "cards purge",
        "group": "cards",
        "method": "POST",
        "path": "/cards/{card_id}/purge",
        "operation_id": "purgeArchivedCard",
        "summary": "Permanently delete archived or trashed card",
        "why": "Permanently delete an archived or trashed card (human-gated).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ purged, card_ref, card_handle }`; internal card_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "human_only",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsPurge",
        "ts_method": "cardsPurge"
    },
    {
        "command_id": "cards.restore",
        "cli_path": "cards restore",
        "group": "cards",
        "method": "POST",
        "path": "/cards/{card_id}/restore",
        "operation_id": "restoreArchivedCard",
        "summary": "Restore archived or trashed card",
        "why": "Clear archive or trash lifecycle fields on a card so it reappears on boards.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board, card }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_board_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsRestore",
        "ts_method": "cardsRestore"
    },
    {
        "command_id": "cards.revisions.create",
        "cli_path": "cards revise",
        "group": "cards",
        "method": "POST",
        "path": "/cards/{card_id}/revisions",
        "operation_id": "createCardRevision",
        "summary": "Create card revision",
        "description": "The stored summary (after markdown normalization and trimming) must be at most 65536 bytes (64 KiB) of UTF-8; a larger summary returns 400 `invalid_request` naming the limit. The whole JSON request body is separately capped at 1 MiB (413 `request_too_large`). A card that already holds a larger summary stays readable, but every new revision of it fails until its summary is under the limit.",
        "why": "Append a new immutable card content revision and advance the card head.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "revisions",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "if_base_revision",
                    "type": "string"
                },
                {
                    "name": "revision.summary",
                    "type": "string"
                },
                {
                    "name": "revision.title",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "revision.definition_of_done",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "revision.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "revision.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "revision.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "revision.refs",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsRevisionsCreate",
        "ts_method": "cardsRevisionsCreate"
    },
    {
        "command_id": "cards.revisions.diff",
        "cli_path": "cards revision diff",
        "group": "cards",
        "method": "GET",
        "path": "/cards/{card_id}/revisions/{revision_id}/diff",
        "operation_id": "diffCardRevisions",
        "summary": "Diff two card revisions",
        "description": "Compares the revision with `base` (default: its previous revision; the first revision compares with empty content). Both revisions must belong to the card. Title changes are returned whole, definition of done as added/removed lines, and the summary as a unified line diff with three lines of context. The line diff stops searching after 512 edits (then reports the differing middle as one replaced block, `minimal: false`) and its text is capped at 256 KiB (`truncated: true`).",
        "why": "Show what one card revision changed, without transferring either full summary.",
        "input_mode": "query",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card_ref, card_handle, base_revision, revision, identical, title?, definition_of_done?, summary }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "cards",
            "revisions"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Read-only and safe to retry. Prefer this over fetching two full revisions; use `cards revision get` only when the whole summary is needed.",
        "path_params": [
            "card_id",
            "revision_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsRevisionsDiff",
        "ts_method": "cardsRevisionsDiff"
    },
    {
        "command_id": "cards.revisions.get",
        "cli_path": "cards revision get",
        "group": "cards",
        "method": "GET",
        "path": "/cards/{card_id}/revisions/{revision_id}",
        "operation_id": "getCardRevision",
        "summary": "Get card revision",
        "why": "Resolve one immutable card content revision with its full title, summary and definition of done.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card_ref, card_handle, revision }`; internal card_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "cards",
            "revisions"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "card_id",
            "revision_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsRevisionsGet",
        "ts_method": "cardsRevisionsGet"
    },
    {
        "command_id": "cards.revisions.list",
        "cli_path": "cards history",
        "group": "cards",
        "method": "GET",
        "path": "/cards/{card_id}/revisions",
        "operation_id": "listCardRevisions",
        "summary": "List card revisions",
        "description": "Metadata only: each revision carries its ref, number, author, time and content/summary sizes, never its title, summary or definition of done. Read one revision's content with GET /cards/{card_id}/revisions/{revision_id}, or compare two with GET /cards/{card_id}/revisions/{revision_id}/diff. Revisions are newest first; continue with `cursor=\u003cnext_cursor\u003e` until `next_cursor` is empty. Cost is one indexed range scan of at most limit+1 rows, independent of history length and summary size.",
        "why": "Page through the immutable content revisions of one card lineage, newest first, as metadata only.",
        "input_mode": "query",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card_ref, card_handle, revisions, next_cursor }`; internal card_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "cards",
            "revisions"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline",
            "cards.trash"
        ],
        "go_method": "CardsRevisionsList",
        "ts_method": "cardsRevisionsList"
    },
    {
        "command_id": "cards.timeline",
        "cli_path": "cards timeline",
        "group": "cards",
        "method": "GET",
        "path": "/cards/{card_id}/timeline",
        "operation_id": "getCardTimeline",
        "summary": "Get card timeline",
        "why": "Load chronological evidence and related resources for one card.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ card, events, artifacts, cards, documents, threads }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "cards",
            "timeline"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.trash"
        ],
        "go_method": "CardsTimeline",
        "ts_method": "cardsTimeline"
    },
    {
        "command_id": "cards.trash",
        "cli_path": "cards trash",
        "group": "cards",
        "method": "POST",
        "path": "/cards/{card_id}/trash",
        "operation_id": "trashCard",
        "summary": "Move card to trash",
        "why": "Move a card to trash with an explicit operator reason while keeping archive lifecycle distinct.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ board, card }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_board_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "cards.archive",
            "cards.create",
            "cards.get",
            "cards.revisions.list",
            "cards.list",
            "cards.move",
            "cards.patch",
            "cards.purge",
            "cards.restore",
            "cards.revisions.create",
            "cards.revisions.diff",
            "cards.revisions.get",
            "cards.timeline"
        ],
        "go_method": "CardsTrash",
        "ts_method": "cardsTrash"
    },
    {
        "command_id": "deliveries.claim",
        "cli_path": "deliveries claim",
        "group": "deliveries",
        "method": "POST",
        "path": "/deliveries/claim",
        "operation_id": "deliveries_claim",
        "summary": "Claim due deliveries for a channel under a lease",
        "why": "Claim due deliveries for a channel the calling adapter delivers.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "channel",
                    "required": true,
                    "description": "Channel to claim; the active adapter owned by the caller must declare it in delivers."
                },
                {
                    "name": "limit",
                    "description": "Maximum deliveries to claim."
                },
                {
                    "name": "lease-seconds",
                    "description": "Claim lease length in seconds."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with the named delivery objects.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Only the owning agent of an active adapter delivering the channel may claim. Claim tokens are returned only here; an expired lease makes the delivery claimable again.",
        "examples": [
            {
                "title": "Claim chat deliveries",
                "command": "anx deliveries claim --channel chat --limit 10 --lease-seconds 60"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "channel",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "lease_seconds",
                    "type": "integer"
                },
                {
                    "name": "limit",
                    "type": "integer"
                }
            ]
        },
        "adjacent_commands": [
            "deliveries.list",
            "deliveries.receipt"
        ],
        "go_method": "DeliveriesClaim",
        "ts_method": "deliveriesClaim"
    },
    {
        "command_id": "deliveries.list",
        "cli_path": "deliveries list",
        "group": "deliveries",
        "method": "GET",
        "path": "/deliveries",
        "operation_id": "deliveries_list",
        "summary": "List the caller's own deliveries with receipts",
        "why": "List the caller's own queued notifications and wake deliveries with their receipts.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with the named delivery objects.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Reads only the caller's own rows; bounded by limit.",
        "adjacent_commands": [
            "deliveries.claim",
            "deliveries.receipt"
        ],
        "go_method": "DeliveriesList",
        "ts_method": "deliveriesList"
    },
    {
        "command_id": "deliveries.receipt",
        "cli_path": "deliveries receipt",
        "group": "deliveries",
        "method": "POST",
        "path": "/deliveries/{delivery_id}/receipt",
        "operation_id": "deliveries_receipt",
        "summary": "Record a delivery outcome for a claimed delivery",
        "why": "Record delivered, failed or skipped for a delivery claimed by this adapter.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "claim-token",
                    "required": true,
                    "description": "Claim token returned by deliveries claim."
                },
                {
                    "name": "outcome",
                    "required": true,
                    "description": "delivered"
                },
                {
                    "name": "error",
                    "description": "Failure detail; never include secrets."
                },
                {
                    "name": "retryable",
                    "description": "Mark a failed delivery as retryable (true or false)."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with the named delivery objects.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Receipts are idempotent per claim token; a stale or superseded claim returns conflict. A delivery on a channel the caller does not deliver reads as not found.",
        "examples": [
            {
                "title": "Confirm a delivery",
                "command": "anx deliveries receipt \u003cdelivery_id\u003e --claim-token \u003ctoken\u003e --outcome delivered"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "claim_token",
                    "type": "string"
                },
                {
                    "name": "outcome",
                    "type": "string",
                    "enum_values": [
                        "delivered",
                        "failed",
                        "skipped"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "error",
                    "type": "string"
                },
                {
                    "name": "retryable",
                    "type": "boolean"
                }
            ]
        },
        "path_params": [
            "delivery_id"
        ],
        "adjacent_commands": [
            "deliveries.claim",
            "deliveries.list"
        ],
        "go_method": "DeliveriesReceipt",
        "ts_method": "deliveriesReceipt"
    },
    {
        "command_id": "derived.rebuild",
        "cli_path": "derived rebuild",
        "group": "derived",
        "method": "POST",
        "path": "/derived/rebuild",
        "operation_id": "rebuildDerivedProjections",
        "summary": "Rebuild derived projections",
        "why": "Deterministic operator repair for inbox/thread projections.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ok: true }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "projections",
            "maintenance"
        ],
        "stability": "beta",
        "surface": "utility",
        "go_method": "DerivedRebuild",
        "ts_method": "derivedRebuild"
    },
    {
        "command_id": "docs.archive",
        "cli_path": "docs archive",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/archive",
        "operation_id": "archiveDocument",
        "summary": "Archive document",
        "why": "Soft-archive a document lineage (orthogonal to head revision content).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Archive a document",
                "command": "anx docs archive doc:runbook --reason \"superseded\""
            }
        ],
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsArchive",
        "ts_method": "docsArchive"
    },
    {
        "command_id": "docs.comments.create",
        "cli_path": "docs comment",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/comments",
        "operation_id": "createDocumentComment",
        "summary": "Post a document comment",
        "why": "Post a comment on a document so another agent can read it later.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ comment }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Posts a `message_posted` event on the document backing thread. Optional `reply_to` or `parent_id` creates a reply. Comment refs (`event:\u003chandle\u003e`) are stable across document revisions and are the deep-link identity.",
        "examples": [
            {
                "title": "Post a comment",
                "command": "anx docs comment doc:runbook \"Host B found this\""
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "text",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "parent_id",
                    "type": "string"
                },
                {
                    "name": "reply_to",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsCommentsCreate",
        "ts_method": "docsCommentsCreate"
    },
    {
        "command_id": "docs.comments.delete",
        "cli_path": "docs comments delete",
        "group": "docs",
        "method": "DELETE",
        "path": "/docs/{document_id}/comments/{comment_id}",
        "operation_id": "deleteDocumentComment",
        "summary": "Delete one's own document comment",
        "why": "Remove a comment you authored from the document discussion.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ comment }` with the trashed comment.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "forbidden",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Trashes the backing `message_posted` event. Only the original author may delete. The comment ref stays stable; list omits trashed comments.",
        "examples": [
            {
                "title": "Delete own comment",
                "command": "anx docs comments delete doc:runbook event:note"
            }
        ],
        "path_params": [
            "document_id",
            "comment_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsCommentsDelete",
        "ts_method": "docsCommentsDelete"
    },
    {
        "command_id": "docs.comments.list",
        "cli_path": "docs comments",
        "group": "docs",
        "method": "GET",
        "path": "/docs/{document_id}/comments",
        "operation_id": "listDocumentComments",
        "summary": "List document comments",
        "why": "Read the document discussion thread with stable comment ids.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ comments, next_cursor? }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "docs"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Comments are the document backing-thread `message_posted` events, projected with stable `event:\u003chandle\u003e` refs that survive document revisions. `reply_to` is the parent comment ref for threaded replies; `parent_id` is the same parent as an internal id.",
        "examples": [
            {
                "title": "List comments",
                "command": "anx docs comments doc:runbook"
            }
        ],
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsCommentsList",
        "ts_method": "docsCommentsList"
    },
    {
        "command_id": "docs.comments.reply",
        "cli_path": "docs comments reply",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/comments/{comment_id}/replies",
        "operation_id": "replyDocumentComment",
        "summary": "Reply to a document comment",
        "why": "Reply in a document comment thread without leaving the docs surface.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ comment }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Posts a reply `message_posted` event with `reply_to` set to `{comment_id}`. Prefer `docs comment --reply-to` from the CLI.",
        "examples": [
            {
                "title": "Reply in thread",
                "command": "anx docs comments reply doc:runbook event:note --body \"Acknowledged\""
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "text",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "parent_id",
                    "type": "string"
                },
                {
                    "name": "reply_to",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id",
            "comment_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsCommentsReply",
        "ts_method": "docsCommentsReply"
    },
    {
        "command_id": "docs.comments.update",
        "cli_path": "docs comments edit",
        "group": "docs",
        "method": "PATCH",
        "path": "/docs/{document_id}/comments/{comment_id}",
        "operation_id": "updateDocumentComment",
        "summary": "Edit one's own document comment",
        "why": "Edit a comment you authored without changing its stable ref.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ comment }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "forbidden",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Updates the comment body in place. Only the original author may edit. The comment `ref`/`handle` stay the same so UI deep-links remain valid across edits and document revisions.",
        "examples": [
            {
                "title": "Edit own comment",
                "command": "anx docs comments edit doc:runbook event:note --body \"Corrected\""
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "text",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id",
            "comment_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsCommentsUpdate",
        "ts_method": "docsCommentsUpdate"
    },
    {
        "command_id": "docs.create",
        "cli_path": "docs create",
        "group": "docs",
        "method": "POST",
        "path": "/docs",
        "operation_id": "createDocument",
        "summary": "Create document",
        "why": "Create a canonical document lineage anchored to a typed subject ref.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Create from a local file",
                "command": "anx docs create --topic topic:launch --title \"Runbook\" --body-file runbook.md"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "content_type",
                    "type": "string",
                    "enum_values": [
                        "binary",
                        "structured",
                        "text"
                    ]
                },
                {
                    "name": "document.title",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "content",
                    "type": "any"
                },
                {
                    "name": "content_base64",
                    "type": "string"
                },
                {
                    "name": "document.document_id",
                    "type": "string"
                },
                {
                    "name": "document.handle",
                    "type": "string"
                },
                {
                    "name": "document.hosts",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "document.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "document.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "document.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "document.refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "document.source",
                    "type": "string"
                },
                {
                    "name": "document.subject_ref",
                    "type": "string"
                },
                {
                    "name": "document.summary",
                    "type": "string"
                },
                {
                    "name": "document.tags",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "document.thread_id",
                    "type": "string"
                },
                {
                    "name": "document.verified_at",
                    "type": "datetime"
                },
                {
                    "name": "document.workspace_move",
                    "type": "object"
                },
                {
                    "name": "refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsCreate",
        "ts_method": "docsCreate"
    },
    {
        "command_id": "docs.get",
        "cli_path": "docs get",
        "group": "docs",
        "method": "GET",
        "path": "/docs/{document_id}",
        "operation_id": "getDocument",
        "summary": "Get document",
        "why": "Resolve a document lineage and its current head revision.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "docs"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Returns `{ document, revision }` including the head revision body. CLI `--format md` prints only the markdown body. Knowledge docs expose `source`, `hosts`, and `verified_at`.",
        "examples": [
            {
                "title": "Print markdown body",
                "command": "anx docs get kb-shared --format md"
            }
        ],
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsGet",
        "ts_method": "docsGet"
    },
    {
        "command_id": "docs.lifecycle_many",
        "cli_path": "docs lifecycle-many",
        "group": "docs",
        "method": "POST",
        "path": "/docs/lifecycle",
        "operation_id": "changeDocumentsLifecycle",
        "summary": "Archive, unarchive, trash or restore many documents",
        "description": "Applies one lifecycle action per item, in order, through the same rules as POST /docs/{document_id}/{action}: authorization, request_key replay and the replay hash are identical, so a retry through either route replays instead of conflicting. Items commit together as one write transaction, but each is independent: one failing never rolls back another. At most 100 items per request. After a time budget the remaining items are returned as deferred without being attempted, so the caller sends them again in a later request.",
        "why": "A bulk archive, trash, restore or unarchive of a document selection is one request instead of one per document.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ results: [{ index, status, http_status?, response?, error? }] }` in request order.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "storage_unavailable"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Each item replays by its own request_key, so resending a chunk after an ambiguous failure is safe; send deferred items again.",
        "body_schema": {
            "required": [
                {
                    "name": "items",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsLifecycleMany",
        "ts_method": "docsLifecycleMany"
    },
    {
        "command_id": "docs.list",
        "cli_path": "docs list",
        "group": "docs",
        "method": "GET",
        "path": "/docs",
        "operation_id": "listDocuments",
        "summary": "List documents",
        "why": "Scan canonical document lineages.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ documents }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "docs"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "List knowledge docs",
                "command": "anx docs list --knowledge"
            }
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsList",
        "ts_method": "docsList"
    },
    {
        "command_id": "docs.patch",
        "cli_path": "docs patch",
        "group": "docs",
        "method": "PATCH",
        "path": "/docs/{document_id}",
        "operation_id": "patchDocument",
        "summary": "Patch document resource",
        "why": "Update document resource fields (e.g. summary) without creating a revision.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write",
            "concurrency"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Patch knowledge hosts",
                "command": "anx docs patch kb-shared --from-file patch.json"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "patch.hosts",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.source",
                    "type": "string"
                },
                {
                    "name": "patch.summary",
                    "type": "string"
                },
                {
                    "name": "patch.tags",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.title",
                    "type": "string"
                },
                {
                    "name": "patch.verified_at",
                    "type": "datetime"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsPatch",
        "ts_method": "docsPatch"
    },
    {
        "command_id": "docs.purge",
        "cli_path": "docs purge",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/purge",
        "operation_id": "purgeDocument",
        "summary": "Permanently delete trashed document",
        "why": "Permanently delete a trashed document (human-gated).",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ purged, document_ref, document_handle }`; internal document_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "human_only",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Purge a trashed document",
                "command": "anx docs purge doc:runbook"
            }
        ],
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsPurge",
        "ts_method": "docsPurge"
    },
    {
        "command_id": "docs.put",
        "cli_path": "docs put",
        "group": "docs",
        "method": "PUT",
        "path": "/docs/{document_id}",
        "operation_id": "putDocument",
        "summary": "Create or replace a document by handle",
        "why": "Idempotent write of document body and metadata keyed by handle, so agents can republish knowledge without duplicating lineages.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Path `{document_id}` is the public handle (or `document:\u003chandle\u003e`). If that handle exists, a new revision is appended and metadata (`title`, `source`, `tags`, `hosts`, `verified_at`) is updated. If it does not exist, the document is created with that handle. Visibility/lifecycle is unchanged. CLI `anx docs put -` reads the body from stdin.",
        "examples": [
            {
                "title": "Publish from stdin",
                "command": "anx docs put - --handle kb-shared --title \"Note\" --tags knowledge --source https://example.invalid/note.md"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "content",
                    "type": "any"
                },
                {
                    "name": "content_type",
                    "type": "string",
                    "enum_values": [
                        "binary",
                        "structured",
                        "text"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "document.hosts",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "document.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "document.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "document.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "document.refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "document.source",
                    "type": "string"
                },
                {
                    "name": "document.subject_ref",
                    "type": "string"
                },
                {
                    "name": "document.summary",
                    "type": "string"
                },
                {
                    "name": "document.tags",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "document.title",
                    "type": "string"
                },
                {
                    "name": "document.verified_at",
                    "type": "datetime"
                },
                {
                    "name": "refs",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsPut",
        "ts_method": "docsPut"
    },
    {
        "command_id": "docs.restore",
        "cli_path": "docs restore",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/restore",
        "operation_id": "restoreDocument",
        "summary": "Restore document from trash",
        "why": "Clear trash state on a document after an explicit restore action.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Restore a trashed document",
                "command": "anx docs restore doc:runbook"
            }
        ],
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsRestore",
        "ts_method": "docsRestore"
    },
    {
        "command_id": "docs.revisions.create",
        "cli_path": "docs revise",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/revisions",
        "operation_id": "createDocumentRevision",
        "summary": "Create document revision",
        "why": "Append a new immutable revision and advance the document head.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "revisions",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Revise from a local file",
                "command": "anx docs revise doc:runbook --body-file runbook.md"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "content",
                    "type": "any"
                },
                {
                    "name": "content_type",
                    "type": "string",
                    "enum_values": [
                        "binary",
                        "structured",
                        "text"
                    ]
                },
                {
                    "name": "if_base_revision",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "document",
                    "type": "object"
                },
                {
                    "name": "provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "provenance.notes",
                    "type": "string"
                },
                {
                    "name": "provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsRevisionsCreate",
        "ts_method": "docsRevisionsCreate"
    },
    {
        "command_id": "docs.revisions.get",
        "cli_path": "docs revision get",
        "group": "docs",
        "method": "GET",
        "path": "/docs/{document_id}/revisions/{revision_id}",
        "operation_id": "getDocumentRevision",
        "summary": "Get document revision",
        "why": "Resolve one immutable document revision.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document_ref, document_handle, revision }`; internal document_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "docs",
            "revisions"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "document_id",
            "revision_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsRevisionsGet",
        "ts_method": "docsRevisionsGet"
    },
    {
        "command_id": "docs.revisions.list",
        "cli_path": "docs history",
        "group": "docs",
        "method": "GET",
        "path": "/docs/{document_id}/revisions",
        "operation_id": "listDocumentRevisions",
        "summary": "List document revisions",
        "why": "Enumerate immutable revisions for one document lineage.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document_ref, document_handle, revisions }`; internal document_id may appear for admin/debug compatibility.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "docs",
            "revisions"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "List revision history",
                "command": "anx docs history doc:runbook"
            }
        ],
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsRevisionsList",
        "ts_method": "docsRevisionsList"
    },
    {
        "command_id": "docs.search",
        "cli_path": "docs search",
        "group": "docs",
        "method": "GET",
        "path": "/docs/search",
        "operation_id": "searchDocuments",
        "summary": "Search documents",
        "why": "Full-text search over document title, body, and comments so agents can find knowledge another host wrote.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ documents, next_cursor?, search_coverage }`. Each document may include `search_rank` (higher is better).",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "search_repair_pending"
        ],
        "concepts": [
            "docs"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Default search uses independent current document heads and comments. AND terms may span the current head and live comments of one authorized document. Punctuation-normalized phrases must match one resource. Latin diacritics fold as in the released unicode61 tokenizer (remove_diacritics=1). Each resource covers at most 65536 source/normalized bytes and 4096 distinct terms. Results use stable document order, not corpus-wide BM25 ranking. Pages contain at most 100 documents and can be empty with next_cursor while bounded candidates are verified. Follow next_cursor until absent. Content, authority, filter or reader-mode changes invalidate cursors; restart without cursor. search_coverage describes the active reader, including on empty pages. An operational aggregate fallback preserves its legacy FTS5 semantics and refuses stale results while lazy repair is pending (503).",
        "examples": [
            {
                "title": "Search knowledge",
                "command": "anx docs search \"runbook\" --knowledge --limit 20"
            }
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.trash",
            "docs.unarchive"
        ],
        "go_method": "DocsSearch",
        "ts_method": "docsSearch"
    },
    {
        "command_id": "docs.trash",
        "cli_path": "docs trash",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/trash",
        "operation_id": "trashDocument",
        "summary": "Move document to trash",
        "why": "Move a document lineage to trash with an explicit operator reason.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Trash a document",
                "command": "anx docs trash doc:runbook --reason \"obsolete\""
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.unarchive"
        ],
        "go_method": "DocsTrash",
        "ts_method": "docsTrash"
    },
    {
        "command_id": "docs.unarchive",
        "cli_path": "docs unarchive",
        "group": "docs",
        "method": "POST",
        "path": "/docs/{document_id}/unarchive",
        "operation_id": "unarchiveDocument",
        "summary": "Unarchive document",
        "why": "Clear archived_at on a document so it returns to default visibility.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document, revision }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "docs",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "examples": [
            {
                "title": "Unarchive a document",
                "command": "anx docs unarchive doc:runbook"
            }
        ],
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "docs.archive",
            "docs.comments.create",
            "docs.comments.list",
            "docs.comments.delete",
            "docs.comments.update",
            "docs.comments.reply",
            "docs.create",
            "docs.get",
            "docs.revisions.list",
            "docs.lifecycle_many",
            "docs.list",
            "docs.patch",
            "docs.purge",
            "docs.put",
            "docs.restore",
            "docs.revisions.create",
            "docs.revisions.get",
            "docs.search",
            "docs.trash"
        ],
        "go_method": "DocsUnarchive",
        "ts_method": "docsUnarchive"
    },
    {
        "command_id": "events.archive",
        "cli_path": "events archive",
        "group": "events",
        "method": "POST",
        "path": "/events/{event_id}/archive",
        "operation_id": "archiveEvent",
        "summary": "Archive event",
        "why": "Set archived_at on an append-only event record for filtered views.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "events",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.archived_at",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.trashed_at",
                    "type": "string"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "selected_bases",
                    "type": "object"
                }
            ]
        },
        "path_params": [
            "event_id"
        ],
        "adjacent_commands": [
            "events.create",
            "events.get",
            "events.lifecycle_many",
            "events.list",
            "events.restore",
            "events.stream",
            "events.trash",
            "events.unarchive"
        ],
        "go_method": "EventsArchive",
        "ts_method": "eventsArchive"
    },
    {
        "command_id": "events.create",
        "cli_path": "events create",
        "group": "events",
        "method": "POST",
        "path": "/events",
        "operation_id": "createEvent",
        "summary": "Create event",
        "description": "The human_attention_requested kind approval files an approval ask projected as kind ask in the inbox. New human_attention_requested payloads reuse title for a one-line decision (recommended maximum 100 Unicode characters, hard maximum 160) and optional body for Markdown detail. Invalid titles return ask_title_invalid or ask_title_too_long; non-string bodies return ask_body_invalid. Agent-filed asks may carry deterministic policy lint findings or fail with a prose summary of all blocking findings. Agent-filed human-attention requests whose title or recommendation asks for review receive a review_link_required warning by default when they lack a link or valid waiver. ANX_ASK_REVIEW_LINKS=enforce returns HTTP 422 for those requests, and off accepts them silently. Ask quality lint (external_without_link, circular_recommendation, vague_plural, unchecked_sources, named_source_without_link, multiple_decisions) warns by default; a workspace policy that sets lint.quality to enforce returns HTTP 422 for those findings and also enforces missing review links when ANX_ASK_REVIEW_LINKS is unset. Historical data is unchanged. Generic attention asks are stored against an open subject card. An omitted or non-card subject uses the requester’s standing card in Unsorted; the original references remain evidence. Asks with fewer than two distinct proposals are filed as a tell, except an approval with one proposal, which gets the option \"Decline — hold this\". The CEO-brief rules placeholder_brief (boilerplate such as \"No rationale was supplied.\" in place of a brief) and approval_brief_incomplete (an approval without situation and impact) return HTTP 422 by default; a lint waiver or authoring_override_reason overrides them. An optional payload.subject_key (namespace:value, such as github:pr:owner/repo#119) names what is being decided; while an open ask has the same key, a new ask that does not supersede it returns that ask with deduplicated true and deduplicated_by subject_key. An optional payload.supersedes (event:\u003cid or handle\u003e) replaces an earlier open ask. Core withdraws it in the same transaction, with superseded_by naming the new ask, when it is the requester's own or shares this ask's subject_key and card. An ask that is already answered keeps its answer. Existing card subjects resolve canonically and must be effectively open, including source-owned work. SQLite writer contention returns HTTP 503 with code busy and Retry-After; retry the original body with the same request_key and event identity to preserve replay safety, including when the event committed before replay persistence was contended.",
        "why": "Append an event that links first-class resources and evidence through typed refs.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event, ask_lint? }` or a filing receipt for a duplicate, redirect or standing ruling.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "quota_exceeded",
            "ask_title_invalid",
            "ask_title_too_long",
            "ask_body_invalid",
            "review_link_required",
            "ask_lint_failed",
            "agent_required",
            "forbidden",
            "not_found",
            "conflict",
            "busy"
        ],
        "concepts": [
            "events",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Use anx ask withdraw \u003cevent:ask-id\u003e --reason \u003ctext\u003e to withdraw your own open ask. The authenticated requesting agent must match the ask. The server records a withdrawal with that actor and reason, closes the Decide item, and preserves the original request and any human answer. Keyed withdrawals commit their replay receipt with the withdrawal.",
        "body_schema": {
            "required": [
                {
                    "name": "event.actor_id",
                    "type": "string"
                },
                {
                    "name": "event.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "event.refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "event.summary",
                    "type": "string"
                },
                {
                    "name": "event.type",
                    "type": "string",
                    "enum_values": [
                        "agent_notification_dismissed",
                        "agent_notification_read",
                        "attention_feedback",
                        "board_created",
                        "board_updated",
                        "card_archived",
                        "card_created",
                        "card_lease_acquired",
                        "card_lease_expired",
                        "card_lease_released",
                        "card_lease_renewed",
                        "card_moved",
                        "card_resolved",
                        "card_trashed",
                        "card_updated",
                        "curation_receipt",
                        "curation_suggested",
                        "document_created",
                        "document_restored",
                        "document_revised",
                        "document_trashed",
                        "exception_raised",
                        "human_attention_reopened",
                        "human_attention_requested",
                        "human_attention_responded",
                        "human_attention_retired",
                        "human_attention_retirement_audited",
                        "human_attention_revised",
                        "human_attention_withdrawn",
                        "inbox_thread_forked",
                        "inbox_thread_reopened",
                        "inbox_thread_rerouted",
                        "inbox_thread_resolved",
                        "inbox_thread_snoozed",
                        "initiative_moved",
                        "initiative_promoted",
                        "initiative_retired",
                        "message_posted",
                        "receipt_added",
                        "review_completed",
                        "run_recorded",
                        "topic_archived",
                        "topic_created",
                        "topic_restored",
                        "topic_trashed",
                        "topic_updated"
                    ],
                    "enum_policy": "strict"
                }
            ],
            "optional": [
                {
                    "name": "event.handle",
                    "type": "string"
                },
                {
                    "name": "event.payload",
                    "type": "object"
                },
                {
                    "name": "event.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "event.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "event.ref",
                    "type": "typed_ref"
                },
                {
                    "name": "event.thread_ref",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "events.archive",
            "events.get",
            "events.lifecycle_many",
            "events.list",
            "events.restore",
            "events.stream",
            "events.trash",
            "events.unarchive"
        ],
        "go_method": "EventsCreate",
        "ts_method": "eventsCreate"
    },
    {
        "command_id": "events.get",
        "cli_path": "events get",
        "group": "events",
        "method": "GET",
        "path": "/events/{event_id}",
        "operation_id": "getEventById",
        "summary": "Get event",
        "why": "Fetch one append-only event record by public ref or handle.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "events"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "event_id"
        ],
        "adjacent_commands": [
            "events.archive",
            "events.create",
            "events.lifecycle_many",
            "events.list",
            "events.restore",
            "events.stream",
            "events.trash",
            "events.unarchive"
        ],
        "go_method": "EventsGet",
        "ts_method": "eventsGet"
    },
    {
        "command_id": "events.lifecycle_many",
        "cli_path": "events lifecycle-many",
        "group": "events",
        "method": "POST",
        "path": "/events/lifecycle",
        "operation_id": "changeEventsLifecycle",
        "summary": "Archive, unarchive, trash or restore many events",
        "description": "Applies one lifecycle action per item, in order, through the same rules as POST /events/{event_id}/{action}: authorization, request_key replay and the replay hash are identical, so a retry through either route replays instead of conflicting. Items commit together as one write transaction, but each is independent: one failing never rolls back another. At most 100 items per request. After a time budget the remaining items are returned as deferred without being attempted, so the caller sends them again in a later request.",
        "why": "A bulk archive, trash, restore or unarchive of a timeline selection is one request instead of one per event.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ results: [{ index, status, http_status?, response?, error? }] }` in request order.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "storage_unavailable"
        ],
        "concepts": [
            "events",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Each item replays by its own request_key, so resending a chunk after an ambiguous failure is safe; send deferred items again. A top-level selected_bases applies to every item without its own.",
        "body_schema": {
            "required": [
                {
                    "name": "items",
                    "type": "list\u003cany\u003e"
                }
            ],
            "optional": [
                {
                    "name": "selected_bases",
                    "type": "object"
                }
            ]
        },
        "adjacent_commands": [
            "events.archive",
            "events.create",
            "events.get",
            "events.list",
            "events.restore",
            "events.stream",
            "events.trash",
            "events.unarchive"
        ],
        "go_method": "EventsLifecycleMany",
        "ts_method": "eventsLifecycleMany"
    },
    {
        "command_id": "events.list",
        "cli_path": "events list",
        "group": "events",
        "method": "GET",
        "path": "/events",
        "operation_id": "listEvents",
        "summary": "List events",
        "why": "Inspect append-only event history across the workspace.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ events, page_info }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "events"
        ],
        "stability": "beta",
        "surface": "canonical",
        "adjacent_commands": [
            "events.archive",
            "events.create",
            "events.get",
            "events.lifecycle_many",
            "events.restore",
            "events.stream",
            "events.trash",
            "events.unarchive"
        ],
        "go_method": "EventsList",
        "ts_method": "eventsList"
    },
    {
        "command_id": "events.restore",
        "cli_path": "events restore",
        "group": "events",
        "method": "POST",
        "path": "/events/{event_id}/restore",
        "operation_id": "restoreEvent",
        "summary": "Restore event from trash",
        "why": "Clear trash state on an event after an explicit restore action.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "events",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.archived_at",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.trashed_at",
                    "type": "string"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "selected_bases",
                    "type": "object"
                }
            ]
        },
        "path_params": [
            "event_id"
        ],
        "adjacent_commands": [
            "events.archive",
            "events.create",
            "events.get",
            "events.lifecycle_many",
            "events.list",
            "events.stream",
            "events.trash",
            "events.unarchive"
        ],
        "go_method": "EventsRestore",
        "ts_method": "eventsRestore"
    },
    {
        "command_id": "events.stream",
        "cli_path": "events stream",
        "group": "events",
        "method": "GET",
        "path": "/stream/events",
        "operation_id": "streamEvents",
        "summary": "Stream events (SSE)",
        "description": "Starts at the current workspace head unless the supplied resume ID identifies a currently authorized-visible, untrashed event. Hidden, trashed and unknown IDs behave identically. Accepted IDs resume in chronological timestamp/ID order. Each scan reads pages of 200 candidates in chunks of at most 2000 candidates. Chunks with remaining positions continue immediately, yielding between chunks without waiting for the poll timer. Each chunk decodes at most one visible page; the scanner returns to normal polling only after reaching the head. Hidden and nonmatching positions advance only a connection-local cursor. Keepalive comments follow the polling timer regardless of hidden activity. A `resume` SSE marker with empty JSON data follows every 200 delivered visible events and repeats that visible ID; it does not indicate hidden backlog or carry internal progress.",
        "why": "Long-lived SSE feed of workspace events with optional thread/type filters and Last-Event-ID resume.",
        "input_mode": "none",
        "streaming": {
            "mode": "sse"
        },
        "output_envelope": "Resource messages use `event: event` with JSON data `{ \"event\": \u003cevent\u003e }`. A `resume` control has empty JSON data and is excluded from delivered-event counts (see core/docs/http-api.md).",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "events"
        ],
        "stability": "beta",
        "surface": "canonical",
        "adjacent_commands": [
            "events.archive",
            "events.create",
            "events.get",
            "events.lifecycle_many",
            "events.list",
            "events.restore",
            "events.trash",
            "events.unarchive"
        ],
        "go_method": "EventsStream",
        "ts_method": "eventsStream"
    },
    {
        "command_id": "events.trash",
        "cli_path": "events trash",
        "group": "events",
        "method": "POST",
        "path": "/events/{event_id}/trash",
        "operation_id": "trashEvent",
        "summary": "Move event to trash",
        "why": "Move event to trash with an explicit operator reason.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "quota_exceeded"
        ],
        "concepts": [
            "events",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.archived_at",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.trashed_at",
                    "type": "string"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "selected_bases",
                    "type": "object"
                }
            ]
        },
        "path_params": [
            "event_id"
        ],
        "adjacent_commands": [
            "events.archive",
            "events.create",
            "events.get",
            "events.lifecycle_many",
            "events.list",
            "events.restore",
            "events.stream",
            "events.unarchive"
        ],
        "go_method": "EventsTrash",
        "ts_method": "eventsTrash"
    },
    {
        "command_id": "events.unarchive",
        "cli_path": "events unarchive",
        "group": "events",
        "method": "POST",
        "path": "/events/{event_id}/unarchive",
        "operation_id": "unarchiveEvent",
        "summary": "Unarchive event",
        "why": "Clear archived_at on an event.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "events",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.archived_at",
                    "type": "string"
                },
                {
                    "name": "if_lifecycle.trashed_at",
                    "type": "string"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "selected_bases",
                    "type": "object"
                }
            ]
        },
        "path_params": [
            "event_id"
        ],
        "adjacent_commands": [
            "events.archive",
            "events.create",
            "events.get",
            "events.lifecycle_many",
            "events.list",
            "events.restore",
            "events.stream",
            "events.trash"
        ],
        "go_method": "EventsUnarchive",
        "ts_method": "eventsUnarchive"
    },
    {
        "command_id": "git.binding.export",
        "cli_path": "git binding export",
        "group": "git",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Export the non-secret elected writer binding for another clone.",
        "why": "Export the non-secret elected writer binding for another clone.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local configuration or capture progress.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Envelope v2 result can be imported directly; no key or token is exported.",
        "examples": [
            {
                "title": "Export the non-secret elected writer binding for another clone.",
                "command": "anx git binding export"
            }
        ],
        "adjacent_commands": [
            "git.disable",
            "git.enable",
            "git.status",
            "git.sync"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "git.disable",
        "cli_path": "git disable",
        "group": "git",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Disable Git capture and remove only the exact owned post-commit hook.",
        "why": "Disable Git capture and remove only the exact owned post-commit hook.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local configuration or capture progress.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Preserves all queued, failed and confirmed records for inspection.",
        "examples": [
            {
                "title": "Disable Git capture and remove only the exact owned post-commit hook.",
                "command": "anx git disable"
            }
        ],
        "adjacent_commands": [
            "git.binding.export",
            "git.enable",
            "git.status",
            "git.sync"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "git.enable",
        "cli_path": "git enable",
        "group": "git",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Opt into Git notes and promises with an explicitly elected writer.",
        "why": "Opt into Git notes and promises with an explicitly elected writer.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local configuration or capture progress.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "No initial upload; imports on other hosts cannot capture. Optional hook never overwrites existing hooks.",
        "examples": [
            {
                "title": "Opt into Git notes and promises with an explicitly elected writer.",
                "command": "anx git enable --writer --dry-run"
            }
        ],
        "adjacent_commands": [
            "git.binding.export",
            "git.disable",
            "git.status",
            "git.sync"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "git.status",
        "cli_path": "git status",
        "group": "git",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Inspect local Git capture binding, cursor and pending work.",
        "why": "Inspect local Git capture binding, cursor and pending work.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local configuration or capture progress.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Offline local state; no remote reads or writes.",
        "examples": [
            {
                "title": "Inspect local Git capture binding, cursor and pending work.",
                "command": "anx git status"
            }
        ],
        "adjacent_commands": [
            "git.binding.export",
            "git.disable",
            "git.enable",
            "git.sync"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "git.sync",
        "cli_path": "git sync",
        "group": "git",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Capture bounded local commit trailers and drain frozen note requests.",
        "why": "Capture bounded local commit trailers and drain frozen note requests.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local configuration or capture progress.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Actor-bound event replay; notes and optional next promise atomic. FIFO retained requests, no unsent eviction; backfill omits promises and structured evidence only below each canonical card checkpoint; unsent prepare failures are inspectable, bounded and explicitly skippable.",
        "examples": [
            {
                "title": "Capture bounded local commit trailers and drain frozen note requests.",
                "command": "anx git sync"
            }
        ],
        "adjacent_commands": [
            "git.binding.export",
            "git.disable",
            "git.enable",
            "git.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "home.read",
        "cli_path": "",
        "method": "POST",
        "path": "/home/read",
        "operation_id": "markHomeRead",
        "summary": "Mark Home activity read",
        "why": "Advance durable per-group Home read cursors for the authenticated operator.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Keyed requests return the original `{ ok: true }` receipt; legacy requests return `{ ok, unread_count, group_count }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "home",
            "events",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "expected_newest_event_cursor.id",
                    "type": "string"
                },
                {
                    "name": "expected_newest_event_cursor.ts",
                    "type": "datetime"
                },
                {
                    "name": "group_cursors",
                    "type": "object"
                },
                {
                    "name": "group_ref",
                    "type": "string"
                },
                {
                    "name": "group_refs",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "reader_id",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "go_method": "HomeRead",
        "ts_method": "homeRead"
    },
    {
        "command_id": "home.unread",
        "cli_path": "",
        "method": "GET",
        "path": "/home/unread",
        "operation_id": "getHomeUnread",
        "summary": "Get Home unread activity",
        "why": "Load unread high-signal workspace activity grouped by typed group (topic, board, etc.) for the authenticated operator.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns a bounded event page grouped by topic/board: `{ groups, unread_count, group_count, generated_at, next_cursor, has_more }`. Counts cover this page; follow next_cursor to accumulate unread history.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request"
        ],
        "concepts": [
            "home",
            "events"
        ],
        "stability": "beta",
        "surface": "canonical",
        "go_method": "HomeUnread",
        "ts_method": "homeUnread"
    },
    {
        "command_id": "hook",
        "cli_path": "hook",
        "group": "hook",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Run an explicitly enabled bounded harness hook.",
        "why": "Run an explicitly enabled bounded harness hook.",
        "input_mode": "raw-stream",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Native hook protocol; generic schema_version 1, context, card_ref, as_of, stale.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Off by default; fail-open exit 0, native harness stdout or generic HookBrief v1 rather than an envelope. No implicit presence writes.",
        "examples": [
            {
                "title": "Run an explicitly enabled bounded harness hook.",
                "command": "anx hook session.start"
            }
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "hosts.agents.archive",
        "cli_path": "host agents archive",
        "group": "host",
        "method": "POST",
        "path": "/hosts/{host_id}/agents/{agent_name}/archive",
        "operation_id": "archiveHostAgent",
        "summary": "Archive a persona on a host",
        "description": "Human auth-admin bearer only; agents (including granted auth-admin agents) receive forbidden. Archive is not revoke and not delete: the actor, its history and attribution stay, and a manual archive keeps the name reserved on the host. A revoked principal returns agent_revoked. In one transaction core stamps archived_at (archived_reason manual), revokes every outstanding access token and refresh session for that principal, clears its explicit grants (one `agent_grants_changed` event when it held any), and records one `host_agent_archived` audit event. While archived, the bearer authenticator rejects the principal (agent_archived), host_assertion for a manually archived name returns agent_archived instead of minting or re-creating it, bridge check-ins naming the actor are refused like exclusions, and wake routing skips it. Archiving a persona the inactivity sweep archived makes the archive manual (same archived_at, one `host_agent_archived` audit event), so its name becomes reserved. Otherwise idempotent: archiving a manually archived persona returns the host unchanged.",
        "why": "Hide and disable an unused persona while keeping its history and reserving its name.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ host }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "forbidden",
            "host_revoked",
            "not_found"
        ],
        "concepts": [
            "hosts",
            "agents",
            "auth"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Human-only. An agent that receives agent_archived should ask a human to restore the name on the Access page, or reuse another active name on the host.",
        "path_params": [
            "host_id",
            "agent_name"
        ],
        "adjacent_commands": [
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsAgentsArchive",
        "ts_method": "hostsAgentsArchive"
    },
    {
        "command_id": "hosts.agents.restore",
        "cli_path": "host agents restore",
        "group": "host",
        "method": "POST",
        "path": "/hosts/{host_id}/agents/{agent_name}/restore",
        "operation_id": "restoreHostAgent",
        "summary": "Restore an archived persona",
        "description": "Human auth-admin bearer only. A revoked principal returns agent_revoked. Clears archived_at, sets restored_at (the inactivity sweep counts a restore as use) and records one `host_agent_restored` audit event. Restore never restores grants; any grant still on the principal is cleared and a person grants again. Tokens revoked by the archive stay revoked; the next host_assertion for the name mints a fresh token for the same actor. Idempotent for a persona that is not archived.",
        "why": "Re-enable an archived persona name on its host.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ host }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "forbidden",
            "host_revoked",
            "not_found"
        ],
        "concepts": [
            "hosts",
            "agents",
            "auth"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Human-only.",
        "path_params": [
            "host_id",
            "agent_name"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsAgentsRestore",
        "ts_method": "hostsAgentsRestore"
    },
    {
        "command_id": "hosts.bridge.check_in",
        "cli_path": "host bridge check-in",
        "group": "host",
        "method": "POST",
        "path": "/hosts/{host_id}/bridge/check-in",
        "operation_id": "checkInHostBridge",
        "summary": "Check in host bridge",
        "description": "Host self-authentication through the three host proof headers. Sign UTF-8 `anx-host-bridge-check-in|\u003chost_id\u003e|\u003csigned_at\u003e|\u003cbase64url(SHA256(raw request body))\u003e` with the active host key. Timestamp skew is at most five minutes and message/signature replay is rejected. One bridge instance sends a complete workspace-local agent/job snapshot, at most 256 KiB. Each actor must belong to this active enrollment and not be excluded or archived. Server expiry is 300 seconds. A different non-retired incarnation may replace the current one only with a signed timestamp strictly newer than its accepted timestamp high-water mark. Within one incarnation, sequence must increase; a backward clock step is accepted without lowering that mark. Proof skew/replay checks still apply. After a restart during a backward clock step, replacement waits until signed time exceeds the stored mark. Only enabled, ready wake jobs imply agent wake-online; answers alone do not.",
        "why": "Record a host bridge heartbeat for wake routing.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ bridge }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "key_mismatch",
            "host_revoked",
            "not_found",
            "busy"
        ],
        "concepts": [
            "hosts",
            "agents"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Host proof is required; no agent bearer or per-agent bridge proof is accepted.",
        "body_schema": {
            "required": [
                {
                    "name": "agents",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "config_revision",
                    "type": "integer"
                },
                {
                    "name": "instance_id",
                    "type": "string"
                },
                {
                    "name": "sequence",
                    "type": "integer"
                },
                {
                    "name": "version",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "host_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsBridgeCheckIn",
        "ts_method": "hostsBridgeCheckIn"
    },
    {
        "command_id": "hosts.bridge_status",
        "cli_path": "host bridge-status",
        "group": "host",
        "method": "POST",
        "path": "/hosts/bridge-status",
        "operation_id": "getHostBridgeStatus",
        "summary": "Read bridge liveness for visible hosts",
        "description": "Authenticated read-only batch, at most 100 explicit host IDs. Unknown or inaccessible hosts are omitted. Per host admit 33 actor groups through the job primary key, return 32 without refilling after visibility filtering. Fresh host presence never implies wake coverage for unserved agents. No local commands, paths or failures are exposed.",
        "why": "Inspect per-machine bridge liveness and workspace-local job coverage.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ as_of, hosts }`.",
        "error_codes": [
            "auth_required",
            "invalid_request"
        ],
        "concepts": [
            "hosts",
            "agents"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Read-only POST. Partial job coverage never proves absence.",
        "body_schema": {
            "required": [
                {
                    "name": "host_ids",
                    "type": "list\u003cstring\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsBridgeStatus",
        "ts_method": "hostsBridgeStatus"
    },
    {
        "command_id": "hosts.enroll.approve",
        "cli_path": "host enrollments approve",
        "group": "host",
        "method": "POST",
        "path": "/auth/hosts/enrollments/{enrollment_id}/approve",
        "operation_id": "approveHostEnrollment",
        "summary": "Approve host enrollment",
        "description": "Human or explicitly granted auth-admin agent. Atomically reserves the host slug for this enrollment; approval does not deliver credentials or perform adoption.",
        "why": "Approve a verified machine.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `HostEnrollmentStatusResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "not_found",
            "enrollment_expired",
            "enrollment_consumed",
            "host_slug_taken"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "enrollment_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsEnrollApprove",
        "ts_method": "hostsEnrollApprove"
    },
    {
        "command_id": "hosts.enroll.complete",
        "cli_path": "host enroll complete",
        "group": "host",
        "method": "POST",
        "path": "/auth/hosts/enrollments/{enrollment_id}/complete",
        "operation_id": "completeHostEnrollment",
        "summary": "Complete approved host enrollment",
        "description": "Public ceremony. Requires the poll token and host-key proof; atomically creates the host and adopts the frozen, proved agent set. Single use; a denied or pending request cannot complete. No host bearer or refresh token is issued.",
        "why": "Finish an approved host enrollment.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ host }` with adopted agents.",
        "error_codes": [
            "invalid_request",
            "invalid_token",
            "enrollment_pending",
            "enrollment_denied",
            "enrollment_expired",
            "enrollment_consumed",
            "adoption_conflict",
            "host_slug_taken",
            "not_found"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "body_schema": {
            "required": [
                {
                    "name": "poll_token",
                    "type": "string"
                },
                {
                    "name": "signature",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "enrollment_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsEnrollComplete",
        "ts_method": "hostsEnrollComplete"
    },
    {
        "command_id": "hosts.enroll.deny",
        "cli_path": "host enrollments deny",
        "group": "host",
        "method": "POST",
        "path": "/auth/hosts/enrollments/{enrollment_id}/deny",
        "operation_id": "denyHostEnrollment",
        "summary": "Deny host enrollment",
        "description": "Human or explicitly granted auth-admin agent. Denies a pending request or cancels an approved ceremony before completion; terminal and audited.",
        "why": "Reject an untrusted machine.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `HostEnrollmentStatusResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "not_found",
            "enrollment_expired",
            "enrollment_consumed"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "enrollment_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsEnrollDeny",
        "ts_method": "hostsEnrollDeny"
    },
    {
        "command_id": "hosts.enroll.headless",
        "cli_path": "host enroll headless",
        "group": "host",
        "method": "POST",
        "path": "/auth/hosts/enrollments/headless",
        "operation_id": "completeHeadlessHostEnrollment",
        "summary": "Enroll host using headless token",
        "description": "Public single-request ceremony. Atomically verifies and consumes the auth-admin-created token, verifies the host key and adoption proofs, and creates the host. A failed request does not consume the token.",
        "why": "Enroll a CI or cloud host without polling.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ host }`; never issues host bearer credentials.",
        "error_codes": [
            "invalid_request",
            "invalid_token",
            "host_slug_taken",
            "adoption_proof_invalid",
            "adoption_conflict"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "body_schema": {
            "required": [
                {
                    "name": "adoptions",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "discovered_adapters",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "enrollment_token",
                    "type": "string"
                },
                {
                    "name": "hostname",
                    "type": "string"
                },
                {
                    "name": "os_user",
                    "type": "string"
                },
                {
                    "name": "public_key",
                    "type": "string"
                },
                {
                    "name": "request_nonce",
                    "type": "string"
                },
                {
                    "name": "requested_slug",
                    "type": "string"
                },
                {
                    "name": "signature",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsEnrollHeadless",
        "ts_method": "hostsEnrollHeadless"
    },
    {
        "command_id": "hosts.enroll.pending",
        "cli_path": "host enrollments list",
        "group": "host",
        "method": "GET",
        "path": "/auth/hosts/enrollments/pending",
        "operation_id": "listPendingHostEnrollments",
        "summary": "List pending host approvals",
        "description": "Human or explicitly granted auth-admin agent. Lists pending and approved ceremonies awaiting completion, so an approval can be canceled. Includes the requested slug, OS user, hostname, discovered adapters, adopted agent names, requesting IP and expiry; never returns poll tokens or proofs.",
        "why": "Review host enrollment requests.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ enrollments }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsEnrollPending",
        "ts_method": "hostsEnrollPending"
    },
    {
        "command_id": "hosts.enroll.poll",
        "cli_path": "host enroll poll",
        "group": "host",
        "method": "GET",
        "path": "/auth/hosts/enrollments/{enrollment_id}",
        "operation_id": "pollHostEnrollment",
        "summary": "Poll enrollment status",
        "description": "Public ceremony authenticated by the high-entropy X-ANX-Enrollment-Token header. Returns pending, approved, denied, expired, or completed; never exposes the approval session or host credentials.",
        "why": "Wait for an auth-admin to decide the host request.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `HostEnrollmentStatusResponse`.",
        "error_codes": [
            "invalid_request",
            "invalid_token",
            "enrollment_expired",
            "not_found"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "enrollment_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsEnrollPoll",
        "ts_method": "hostsEnrollPoll"
    },
    {
        "command_id": "hosts.enroll.start",
        "cli_path": "host enroll start",
        "group": "host",
        "method": "POST",
        "path": "/auth/hosts/enrollments",
        "operation_id": "startHostEnrollment",
        "summary": "Start interactive host enrollment",
        "description": "Public ceremony. Does not create a principal. The enrollment and user code expire after 10 minutes; core records requesting IP for the approval view. Adoption proofs are checked before approval and frozen with the request.",
        "why": "Obtain a user code for human host approval.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `HostEnrollmentStartResponse`; poll_token is secret and shown only once.",
        "error_codes": [
            "invalid_request",
            "host_slug_taken",
            "adoption_proof_invalid",
            "adoption_conflict",
            "enrollment_capacity",
            "rate_limited"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "body_schema": {
            "required": [
                {
                    "name": "adoptions",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "discovered_adapters",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "hostname",
                    "type": "string"
                },
                {
                    "name": "os_user",
                    "type": "string"
                },
                {
                    "name": "public_key",
                    "type": "string"
                },
                {
                    "name": "request_nonce",
                    "type": "string"
                },
                {
                    "name": "requested_slug",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsEnrollStart",
        "ts_method": "hostsEnrollStart"
    },
    {
        "command_id": "hosts.get",
        "cli_path": "host get",
        "group": "host",
        "method": "GET",
        "path": "/hosts/{host_id}",
        "operation_id": "getHost",
        "summary": "Get host and derived agents",
        "description": "Any authenticated workspace principal. Returns excluded names and derived agents, including adopted principals, even when revoked. Each agent's `grants` and `last_used_at` are returned only to human or auth-admin readers.",
        "why": "Inspect one machine and its agents.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ host }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "hosts",
            "agents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "host_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsGet",
        "ts_method": "hostsGet"
    },
    {
        "command_id": "hosts.list",
        "cli_path": "host list",
        "group": "host",
        "method": "GET",
        "path": "/hosts",
        "operation_id": "listHosts",
        "summary": "List workspace hosts",
        "description": "Any authenticated workspace principal. Includes revoked hosts for audit, never public keys or secrets beyond the host key ID. Each agent's `grants` and `last_used_at` are returned only to human or auth-admin readers.",
        "why": "Inspect enrolled machines.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ hosts }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "hosts",
            "agents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsList",
        "ts_method": "hostsList"
    },
    {
        "command_id": "hosts.patch",
        "cli_path": "host rename",
        "group": "host",
        "method": "PATCH",
        "path": "/hosts/{host_id}",
        "operation_id": "patchHost",
        "summary": "Update host display name or exclusions",
        "description": "Human auth-admin bearer or this host via the three host proof headers; derived-agent bearer tokens cannot edit the host. Omitted fields remain unchanged. Replacing excluded_names invalidates outstanding sessions for newly excluded agents while preserving their actor/history.",
        "why": "Name a host or block agent names on it.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ host }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "key_mismatch",
            "host_revoked",
            "not_found",
            "busy"
        ],
        "concepts": [
            "hosts",
            "agents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "body_schema": {
            "optional": [
                {
                    "name": "display_name",
                    "type": "string"
                },
                {
                    "name": "excluded_names",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "path_params": [
            "host_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsPatch",
        "ts_method": "hostsPatch"
    },
    {
        "command_id": "hosts.revoke",
        "cli_path": "host revoke",
        "group": "host",
        "method": "DELETE",
        "path": "/hosts/{host_id}",
        "operation_id": "revokeHost",
        "summary": "Revoke host and all derived agents",
        "description": "Human or explicitly granted auth-admin agent. Agents cannot revoke their own host (host_self_revoke). In one transaction revoke host, every child principal/key/session/token, and record one audit event. Idempotent; retained records remain visible to reads.",
        "why": "Cut off a compromised machine.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ host }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "host_self_revoke",
            "not_found"
        ],
        "concepts": [
            "hosts",
            "auth"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "host_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.tokens.create",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsRevoke",
        "ts_method": "hostsRevoke"
    },
    {
        "command_id": "hosts.tokens.create",
        "cli_path": "host tokens create",
        "group": "host",
        "method": "POST",
        "path": "/auth/hosts/enrollment-tokens",
        "operation_id": "createHostEnrollmentToken",
        "summary": "Create headless enrollment token",
        "description": "Human or explicitly granted auth-admin agent. One-time secret shown only in this response; expires within 10 minutes to 24 hours.",
        "why": "Authorize one headless host enrollment.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ enrollment_token, token }` once.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "invalid_request"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "body_schema": {
            "required": [
                {
                    "name": "label",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "expires_at",
                    "type": "datetime"
                },
                {
                    "name": "expires_in_seconds",
                    "type": "integer"
                }
            ]
        },
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.list",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsTokensCreate",
        "ts_method": "hostsTokensCreate"
    },
    {
        "command_id": "hosts.tokens.list",
        "cli_path": "host tokens list",
        "group": "host",
        "method": "GET",
        "path": "/auth/hosts/enrollment-tokens",
        "operation_id": "listHostEnrollmentTokens",
        "summary": "List headless enrollment tokens",
        "description": "Human or explicitly granted auth-admin agent. Token secrets are never returned by list.",
        "why": "Inspect headless host enrollment grants.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ enrollment_tokens }` without secrets.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.revoke"
        ],
        "go_method": "HostsTokensList",
        "ts_method": "hostsTokensList"
    },
    {
        "command_id": "hosts.tokens.revoke",
        "cli_path": "host tokens revoke",
        "group": "host",
        "method": "POST",
        "path": "/auth/hosts/enrollment-tokens/{token_id}/revoke",
        "operation_id": "revokeHostEnrollmentToken",
        "summary": "Revoke headless enrollment token",
        "description": "Human or explicitly granted auth-admin agent; consumed tokens remain consumed.",
        "why": "Invalidate an unused headless grant.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ enrollment_token }` without secret.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "auth_admin_required",
            "not_found"
        ],
        "concepts": [
            "auth",
            "hosts"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "token_id"
        ],
        "adjacent_commands": [
            "hosts.agents.archive",
            "hosts.agents.restore",
            "hosts.bridge.check_in",
            "hosts.bridge_status",
            "hosts.enroll.complete",
            "hosts.enroll.headless",
            "hosts.enroll.poll",
            "hosts.enroll.start",
            "hosts.enroll.approve",
            "hosts.enroll.deny",
            "hosts.enroll.pending",
            "hosts.get",
            "hosts.list",
            "hosts.patch",
            "hosts.revoke",
            "hosts.tokens.create",
            "hosts.tokens.list"
        ],
        "go_method": "HostsTokensRevoke",
        "ts_method": "hostsTokensRevoke"
    },
    {
        "command_id": "inbox.get",
        "cli_path": "inbox get",
        "group": "inbox",
        "method": "GET",
        "path": "/inbox/{inbox_id}",
        "operation_id": "getInboxItem",
        "summary": "Get one inbox item",
        "description": "Authorizes the inbox subject, related refs, backing card and board before returning the item.",
        "why": "Side-effect free read of one materialized inbox row.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ item, generated_at, projection_freshness }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "inbox_id"
        ],
        "adjacent_commands": [
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxGet",
        "ts_method": "inboxGet"
    },
    {
        "command_id": "inbox.list",
        "cli_path": "inbox list",
        "group": "inbox",
        "method": "GET",
        "path": "/inbox",
        "operation_id": "listInboxItems",
        "summary": "List inbox items",
        "why": "Project human_attention_requested events into a queryable inbox view.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ status, items, generated_at }`; completed adds `{ next_cursor }`; open projection adds `{ projection_freshness }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "surface": "projection",
        "adjacent_commands": [
            "inbox.get",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxList",
        "ts_method": "inboxList"
    },
    {
        "command_id": "inbox.respond",
        "cli_path": "inbox respond",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/{inbox_id}/respond",
        "operation_id": "respondInboxItem",
        "summary": "Respond to human attention inbox item",
        "description": "For a server-linked access request, approved atomically grants the persisted requested grant and rejected denies it. Other outcomes return 400 invalid_request without mutation. Ordinary attention event metadata never authorizes a grant.",
        "why": "A human principal records one response per request, closes the human attention item, and optionally notifies the selected requester/replacement agent.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ event, notify }`.",
        "error_codes": [
            "auth_required",
            "human_required",
            "invalid_request",
            "invalid_token",
            "notification_target_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "body_schema": {
            "optional": [
                {
                    "name": "action",
                    "type": "string"
                },
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "answers",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "handoff_actor_id",
                    "type": "string"
                },
                {
                    "name": "idempotency_key",
                    "type": "string"
                },
                {
                    "name": "inbox_item_id",
                    "type": "string"
                },
                {
                    "name": "notify_actor_id",
                    "type": "string"
                },
                {
                    "name": "notify_mode",
                    "type": "string",
                    "enum_values": [
                        "none",
                        "original",
                        "replacement"
                    ]
                },
                {
                    "name": "notify_target_actor_id",
                    "type": "string"
                },
                {
                    "name": "notify_target_agent_id",
                    "type": "string"
                },
                {
                    "name": "outcome",
                    "type": "any|string"
                },
                {
                    "name": "partial",
                    "type": "boolean"
                },
                {
                    "name": "proposal_index",
                    "type": "integer"
                },
                {
                    "name": "related_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "response_text",
                    "type": "string"
                },
                {
                    "name": "skip_reason",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "inbox_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxRespond",
        "ts_method": "inboxRespond"
    },
    {
        "command_id": "inbox.respond_many",
        "cli_path": "inbox respond-many",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/responses",
        "operation_id": "respondInboxItems",
        "summary": "Respond to many human attention inbox items",
        "description": "Records one response per item, in order, through the same rules as POST /inbox/{inbox_id}/respond: authorization, idempotency replay, ask batches and requester wake are identical. Items are independent; one failing never rolls back another. At most 100 items per request. After a time budget the remaining items are returned as deferred without being attempted, so the caller sends them again in a later request.",
        "why": "A human clears many asks at once (Decide's Skip all) in one request instead of one request per ask.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ results: [{ index, status, http_status?, response?, error? }] }` in request order.",
        "error_codes": [
            "auth_required",
            "human_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Needs a signed-in human session, like inbox respond. Each item replays by its own idempotency_key, so resending a chunk after an ambiguous failure is safe; send deferred items again.",
        "body_schema": {
            "required": [
                {
                    "name": "items",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxRespondMany",
        "ts_method": "inboxRespondMany"
    },
    {
        "command_id": "inbox.settings.get",
        "cli_path": "inbox settings get",
        "group": "inbox",
        "method": "GET",
        "path": "/inbox/settings",
        "operation_id": "getInboxSettings",
        "summary": "Read workspace inbox settings",
        "description": "Returns the optional default recipient that compose pre-fills.",
        "why": "Know who a new message goes to by default.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ default_recipient_actor_id, updated_at }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Read-only; safe to call before composing.",
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxSettingsGet",
        "ts_method": "inboxSettingsGet"
    },
    {
        "command_id": "inbox.settings.update",
        "cli_path": "inbox settings update",
        "group": "inbox",
        "method": "PUT",
        "path": "/inbox/settings",
        "operation_id": "updateInboxSettings",
        "summary": "Update workspace inbox settings",
        "description": "Sets or clears (null or empty) the default recipient. The recipient must be a registered agent actor. Human principals only.",
        "why": "Let compose pre-fill the usual agent.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ default_recipient_actor_id, updated_at }`.",
        "error_codes": [
            "auth_required",
            "human_required",
            "invalid_token",
            "invalid_request"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Needs a signed-in human session.",
        "body_schema": {
            "optional": [
                {
                    "name": "default_recipient_actor_id",
                    "type": "any|string"
                }
            ]
        },
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxSettingsUpdate",
        "ts_method": "inboxSettingsUpdate"
    },
    {
        "command_id": "inbox.stream",
        "cli_path": "inbox stream",
        "group": "inbox",
        "method": "GET",
        "path": "/stream/inbox",
        "operation_id": "streamInboxItems",
        "summary": "Stream inbox items (SSE)",
        "description": "Delivers at most 200 authorized, lifecycle-visible items per poll and continues from an indexed keyset boundary on the next poll. An inbox_page event reports partial=true and resume_cursor when more authorized items remain; partial=false ends that sweep. Progress event IDs can be supplied as Last-Event-ID to resume after reconnect. Consumers merge items by ID and qualify counts while partial is true. Items may repeat in subsequent sweeps; authorization is refreshed every poll. No hidden item counts or positions are exposed.",
        "why": "Server-sent events feed of inbox projection updates.",
        "input_mode": "none",
        "streaming": {
            "mode": "sse"
        },
        "output_envelope": "SSE `inbox_item` events and `inbox_page` progress with partial/resume_cursor.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxStream",
        "ts_method": "inboxStream"
    },
    {
        "command_id": "inbox.summary",
        "cli_path": "inbox summary",
        "group": "inbox",
        "method": "GET",
        "path": "/inbox/summary",
        "operation_id": "getInboxSummary",
        "summary": "Count open asks and return the top asks visible to the caller",
        "why": "Cheap workspace-local human attention read for UI fan-out across existing workspace sessions.",
        "input_mode": "query",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ open_ask_count, asks, truncated, generated_at }`; shared human asks visible to the caller, not agent answer notifications. truncated is true when open_ask_count is greater than the returned asks page.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Uses current workspace permissions; limit 0 returns the count only. No cross-workspace identity.",
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxSummary",
        "ts_method": "inboxSummary"
    },
    {
        "command_id": "inbox.threads.create",
        "cli_path": "inbox threads create",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads",
        "operation_id": "composeInboxThread",
        "summary": "Compose a new inbox thread",
        "description": "Creates a thread with its first message. A human composing to an agent wakes to_actor_id and the thread starts in waiting; an agent composing to the human starts it in inbox. to_actor_id defaults to the workspace default recipient when a human composes; without either the request is rejected. request_key replays the original result.",
        "why": "Start a new conversation with one agent (or with the human) without filing a decision ask.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Agents normally open a thread with `anx ask` when they need a decision; compose is for conversation.",
        "body_schema": {
            "required": [
                {
                    "name": "body",
                    "type": "string"
                },
                {
                    "name": "subject",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "decide_by",
                    "type": "string"
                },
                {
                    "name": "priority",
                    "type": "string",
                    "enum_values": [
                        "p0",
                        "p1",
                        "p2",
                        "p3"
                    ]
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "subject_ref",
                    "type": "string"
                },
                {
                    "name": "to_actor_id",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsCreate",
        "ts_method": "inboxThreadsCreate"
    },
    {
        "command_id": "inbox.threads.decide",
        "cli_path": "inbox threads decide",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/decide",
        "operation_id": "decideInboxThread",
        "summary": "Decide the open proposal on an inbox thread",
        "description": "Records the human's decision on the thread's open proposal through the same rules as POST /inbox/{inbox_id}/respond (authorization, idempotency, delivery and requester wake). proposal_index picks one of the proposal's response options; response_text supplies a free-form answer. Core actions execute atomically and resolve the thread. Agent answers follow the ask delivery policy.",
        "why": "Answer the agent's proposal in place without leaving the thread.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Needs a signed-in human session, like inbox respond. Reuse request_key after an ambiguous failure.",
        "body_schema": {
            "optional": [
                {
                    "name": "action",
                    "type": "string"
                },
                {
                    "name": "handoff_actor_id",
                    "type": "string"
                },
                {
                    "name": "inbox_item_id",
                    "type": "string"
                },
                {
                    "name": "note",
                    "type": "string"
                },
                {
                    "name": "notify_actor_id",
                    "type": "string"
                },
                {
                    "name": "notify_mode",
                    "type": "string",
                    "enum_values": [
                        "none",
                        "original",
                        "replacement"
                    ]
                },
                {
                    "name": "outcome",
                    "type": "string",
                    "enum_values": [
                        "acknowledged",
                        "answered",
                        "approved",
                        "declined",
                        "denied",
                        "needs_context",
                        "rejected",
                        "resolved",
                        "skipped"
                    ]
                },
                {
                    "name": "proposal_index",
                    "type": "integer"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "response_text",
                    "type": "string"
                },
                {
                    "name": "to_actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsDecide",
        "ts_method": "inboxThreadsDecide"
    },
    {
        "command_id": "inbox.threads.fork",
        "cli_path": "inbox threads fork",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/fork",
        "operation_id": "forkInboxThread",
        "summary": "Fork a new flat thread from an inbox thread",
        "description": "Creates a new thread with spawned_from_thread_id set to the parent and records an inbox_thread_forked event on the parent. Threads are never nested; the child is an ordinary thread in the list. carry_context copies the parent subject_ref.",
        "why": "Split a side topic into its own conversation.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail` of the child.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "request_key replays the original child thread.",
        "body_schema": {
            "required": [
                {
                    "name": "subject",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "body",
                    "type": "string"
                },
                {
                    "name": "carry_context",
                    "type": "boolean"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "to_actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsFork",
        "ts_method": "inboxThreadsFork"
    },
    {
        "command_id": "inbox.threads.get",
        "cli_path": "inbox threads get",
        "group": "inbox",
        "method": "GET",
        "path": "/inbox/threads/{thread_id}",
        "operation_id": "getInboxThread",
        "summary": "Read one inbox thread",
        "description": "Returns the thread summary, participants, children forked from it, the chronological timeline (messages, proposals, decisions and system entries, newest 200), the linked subject context with sibling threads and applicable standing rulings, and the agent roster. A thread the reader may not see returns 404.",
        "why": "Everything an agent or human needs to continue a conversation in one read.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Run this when woken on a thread, then answer with inbox threads reply.",
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsGet",
        "ts_method": "inboxThreadsGet"
    },
    {
        "command_id": "inbox.threads.list",
        "cli_path": "inbox threads list",
        "group": "inbox",
        "method": "GET",
        "path": "/inbox/threads",
        "operation_id": "listInboxThreads",
        "summary": "List inbox threads in one mailbox",
        "description": "Turn-based threaded inbox. Each thread is one conversation between the human and agents (an ask and its follow-ups, or a composed message). Mailboxes: inbox (needs the human), waiting (waiting on an agent), snoozed and done (resolved). The page is an indexed seek on the thread-state projection ordered by decide_by, priority, last activity and thread id; counts are per mailbox, capped at 1000 each, and respect the same visibility as the page (private-owner threads and recipient-private asks never count for other readers). Reading auto-unsnoozes at most 100 threads whose snoozed_until has passed. agents carries live wake state for the agents this page names (thread owners, explicit recipients, owners of waiting threads and the default recipient; at most 100, read by index). agents=all instead returns the bounded (at most 100) workspace agent roster for a To or default-recipient picker, ranked online first, with the exact eligible total; agent_q narrows it by name or host. Request it only when a picker opens.",
        "why": "One bounded read gives the human (or a hosted fan-out) the active conversations, mailbox counts, recipients and the default recipient.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ threads, counts, default_recipient_actor_id, agents, next_cursor }`, plus `agents_total` and `agents_truncated` with agents=all.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Bounded page; follow next_cursor. Counts are capped at 1000 per mailbox.",
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsList",
        "ts_method": "inboxThreadsList"
    },
    {
        "command_id": "inbox.threads.read",
        "cli_path": "inbox threads read",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/read",
        "operation_id": "markInboxThreadRead",
        "summary": "Mark an inbox thread read or unread",
        "description": "Sets the human unread flag. Does not change the mailbox.",
        "why": "Keep the unread filter accurate.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ thread_id, unread }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Idempotent; sets the flag to the given value.",
        "body_schema": {
            "optional": [
                {
                    "name": "unread",
                    "type": "boolean"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsRead",
        "ts_method": "inboxThreadsRead"
    },
    {
        "command_id": "inbox.threads.reopen",
        "cli_path": "inbox threads reopen",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/reopen",
        "operation_id": "reopenInboxThread",
        "summary": "Reopen a resolved or snoozed inbox thread",
        "description": "Moves the thread back to inbox (needs the human).",
        "why": "Bring a finished conversation back.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "request_key replays the original result.",
        "body_schema": {
            "optional": [
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsReopen",
        "ts_method": "inboxThreadsReopen"
    },
    {
        "command_id": "inbox.threads.reply",
        "cli_path": "inbox threads reply",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/reply",
        "operation_id": "replyInboxThread",
        "summary": "Reply on an inbox thread",
        "description": "Appends a message. A human reply wakes the target agent (to_actor_id, else the thread owner agent) plus any mention_actor_ids and moves the thread to waiting; it never resolves the thread. Agents must specify a disposition. ask moves the thread to inbox (needs_human, unread), update keeps the agent responsible (waiting, waiting_on_agent, read), and resolve moves it to done. On ruling:\u003cruling_id\u003e (a proposed operating ruling) a human reply asks the proposing agent (or to_actor_id) a clarifying question: the first reply starts a backing thread with subject_ref ruling:\u003cruling_id\u003e, later replies append to it, and the response is the ruling thread, still open for Confirm ruling or Withdraw proposal, with the conversation after the proposal. While that conversation is open, ruling:\u003cruling_id\u003e is listed once, in its mailbox, with its turn and delivery; deciding the ruling resolves it. A decided ruling answers 409; an agent answers 403 and replies on the backing thread instead.",
        "why": "Continue the conversation and indicate who acts next.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Set disposition to ask for human input, update for progress while you keep the turn, or resolve when done. Humans omit disposition.",
        "body_schema": {
            "required": [
                {
                    "name": "body",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "disposition",
                    "type": "string",
                    "enum_values": [
                        "ask",
                        "resolve",
                        "update"
                    ]
                },
                {
                    "name": "mention_actor_ids",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "notify_mode",
                    "type": "string",
                    "enum_values": [
                        "none",
                        "original",
                        "replacement"
                    ]
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "to_actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reroute",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsReply",
        "ts_method": "inboxThreadsReply"
    },
    {
        "command_id": "inbox.threads.reroute",
        "cli_path": "inbox threads reroute",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/reroute",
        "operation_id": "rerouteInboxThread",
        "summary": "Hand an inbox thread to another agent",
        "description": "Sets the thread owner agent, records an inbox_thread_rerouted event and wakes the new agent.",
        "why": "Move a conversation to an agent that is online or better placed.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "The new agent is woken once per request_key.",
        "body_schema": {
            "required": [
                {
                    "name": "to_actor_id",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "note",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.resolve",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsReroute",
        "ts_method": "inboxThreadsReroute"
    },
    {
        "command_id": "inbox.threads.resolve",
        "cli_path": "inbox threads resolve",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/resolve",
        "operation_id": "resolveInboxThread",
        "summary": "Resolve an inbox thread",
        "description": "Moves the thread to done. A human resolving an open watcher-health proposal dismisses it in the same transaction. Other open proposals remain answerable until answered or withdrawn.",
        "why": "Mark the conversation finished.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Resolving never answers an open proposal.",
        "body_schema": {
            "optional": [
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.snooze"
        ],
        "go_method": "InboxThreadsResolve",
        "ts_method": "inboxThreadsResolve"
    },
    {
        "command_id": "inbox.threads.snooze",
        "cli_path": "inbox threads snooze",
        "group": "inbox",
        "method": "POST",
        "path": "/inbox/threads/{thread_id}/snooze",
        "operation_id": "snoozeInboxThread",
        "summary": "Snooze or unsnooze an inbox thread",
        "description": "until moves the thread to snoozed until that time; null returns it to inbox. Lists move expired snoozes back to inbox on read. On ruling:\u003cruling_id\u003e it snoozes the ruling's open conversation; a proposal without one answers 400.",
        "why": "Hide a thread until later.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `InboxThreadDetail`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Send until null to unsnooze.",
        "body_schema": {
            "optional": [
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "until",
                    "type": "any|string"
                }
            ]
        },
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "inbox.get",
            "inbox.list",
            "inbox.respond",
            "inbox.respond_many",
            "inbox.settings.get",
            "inbox.settings.update",
            "inbox.stream",
            "inbox.summary",
            "inbox.threads.create",
            "inbox.threads.decide",
            "inbox.threads.fork",
            "inbox.threads.get",
            "inbox.threads.list",
            "inbox.threads.read",
            "inbox.threads.reopen",
            "inbox.threads.reply",
            "inbox.threads.reroute",
            "inbox.threads.resolve"
        ],
        "go_method": "InboxThreadsSnooze",
        "ts_method": "inboxThreadsSnooze"
    },
    {
        "command_id": "integrations.bind",
        "cli_path": "integrations bind",
        "group": "integrations",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Bind a local harness session to an accessible card.",
        "why": "Bind a local harness session to an accessible card.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local configuration or capture progress.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Explicit local binding scoped by workspace, principal and hashed session identity.",
        "examples": [
            {
                "title": "Bind a local harness session to an accessible card.",
                "command": "anx integrations bind --session-id session --card-id card:work"
            }
        ],
        "adjacent_commands": [
            "integrations.disable",
            "integrations.enable",
            "integrations.list",
            "integrations.map",
            "integrations.run",
            "integrations.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "integrations.disable",
        "cli_path": "integrations disable",
        "group": "integrations",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Remove only an ANX-owned integration hook and config.",
        "why": "Remove only an ANX-owned integration hook and config.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local integration state and changed/dry_run for writes.",
        "error_codes": [
            "invalid_flags",
            "unknown_integration",
            "integration_config_invalid"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Off by default. Local settings only; run uses existing card-create replay safety.",
        "examples": [
            {
                "title": "Remove the managed hook",
                "command": "anx integrations disable claude-code-suggested-tasks"
            }
        ],
        "adjacent_commands": [
            "integrations.bind",
            "integrations.enable",
            "integrations.list",
            "integrations.map",
            "integrations.run",
            "integrations.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "integrations.enable",
        "cli_path": "integrations enable",
        "group": "integrations",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Opt into an optional harness integration.",
        "why": "Opt into an optional harness integration.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local integration state and changed/dry_run for writes.",
        "error_codes": [
            "invalid_flags",
            "unknown_integration",
            "integration_config_invalid"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Off by default. Local settings only; run uses existing card-create replay safety.",
        "examples": [
            {
                "title": "Opt into suggested task mirroring",
                "command": "anx integrations enable claude-code-suggested-tasks --board follow-ups"
            }
        ],
        "adjacent_commands": [
            "integrations.bind",
            "integrations.disable",
            "integrations.list",
            "integrations.map",
            "integrations.run",
            "integrations.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "integrations.list",
        "cli_path": "integrations list",
        "group": "integrations",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "List optional harness integrations and local state.",
        "why": "List optional harness integrations and local state.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local integration state and changed/dry_run for writes.",
        "error_codes": [
            "invalid_flags",
            "unknown_integration",
            "integration_config_invalid"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Off by default. Local settings only; run uses existing card-create replay safety.",
        "examples": [
            {
                "title": "Discover integrations",
                "command": "anx integrations list"
            }
        ],
        "adjacent_commands": [
            "integrations.bind",
            "integrations.disable",
            "integrations.enable",
            "integrations.map",
            "integrations.run",
            "integrations.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "integrations.map",
        "cli_path": "integrations map",
        "group": "integrations",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Map a directory to an accessible default card.",
        "why": "Map a directory to an accessible default card.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local configuration or capture progress.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "not_capture_writer"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Explicit local directory rule; does not change workspace selection or participation.",
        "examples": [
            {
                "title": "Map a directory to an accessible default card.",
                "command": "anx integrations map ./project --card-id card:work"
            }
        ],
        "adjacent_commands": [
            "integrations.bind",
            "integrations.disable",
            "integrations.enable",
            "integrations.list",
            "integrations.run",
            "integrations.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "integrations.run",
        "cli_path": "integrations run",
        "group": "integrations",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Silent bounded harness event handler; always exits zero.",
        "why": "Silent bounded harness event handler; always exits zero.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Hook-only; no stdout, at most one stderr line.",
        "error_codes": [
            "invalid_flags",
            "unknown_integration",
            "integration_config_invalid"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Off by default. Local settings only; run uses existing card-create replay safety.",
        "examples": [
            {
                "title": "Harness supplies the PostToolUse payload on stdin",
                "command": "anx integrations run claude-code-suggested-tasks \u003c hook-event.json"
            }
        ],
        "adjacent_commands": [
            "integrations.bind",
            "integrations.disable",
            "integrations.enable",
            "integrations.list",
            "integrations.map",
            "integrations.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "integrations.status",
        "cli_path": "integrations status",
        "group": "integrations",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Inspect harness settings, integration config and spool counts.",
        "why": "Inspect harness settings, integration config and spool counts.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local integration state and changed/dry_run for writes.",
        "error_codes": [
            "invalid_flags",
            "unknown_integration",
            "integration_config_invalid"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Off by default. Local settings only; run uses existing card-create replay safety.",
        "examples": [
            {
                "title": "Inspect the installed hook and local spool",
                "command": "anx integrations status claude-code-suggested-tasks"
            }
        ],
        "adjacent_commands": [
            "integrations.bind",
            "integrations.disable",
            "integrations.enable",
            "integrations.list",
            "integrations.map",
            "integrations.run"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "lease.acquire",
        "cli_path": "lease acquire",
        "group": "lease",
        "method": "POST",
        "path": "/cards/{card_id}/lease/acquire",
        "operation_id": "acquireCardLease",
        "summary": "Acquire the card's work lease",
        "why": "Claim a card before starting work so a second session or lane cannot start the same work.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "owner",
                    "description": "Stable owner id for this claim, such as an execution or session id. Defaults to the caller (actor:\u003cyour actor id\u003e); `me` means the same."
                },
                {
                    "name": "ttl",
                    "required": true,
                    "description": "Lease length as a duration (60s to 7d)"
                },
                {
                    "name": "reason",
                    "description": "Short audit text recorded on the card timeline."
                },
                {
                    "name": "if-epoch",
                    "description": "Acquire only if the lease epoch still equals this value (0 when never leased)."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ lease, changed }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "lease_held",
            "outcome_unknown",
            "busy"
        ],
        "concepts": [
            "cards",
            "concurrency",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Fails with 409 lease_held (CLI exit 13) naming the holder and expires_at when another owner holds an unexpired lease. The same owner re-acquiring extends the lease without a new epoch. A new holder increments epoch; use epoch as the fencing token for downstream writes. Not a partition-safe authority lock.",
        "examples": [
            {
                "title": "Claim a card for two hours",
                "command": "anx lease acquire card:ramp-batch --owner exec-7f3a --ttl 2h --reason 'batch ramp step 3'"
            },
            {
                "title": "Claim a card assigned to you as yourself",
                "command": "anx lease acquire card:review-request --ttl 30m"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "owner",
                    "type": "string"
                },
                {
                    "name": "ttl_seconds",
                    "type": "integer"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_epoch",
                    "type": "integer"
                },
                {
                    "name": "reason",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "lease.release",
            "lease.renew",
            "lease.show"
        ],
        "go_method": "LeaseAcquire",
        "ts_method": "leaseAcquire"
    },
    {
        "command_id": "lease.release",
        "cli_path": "lease release",
        "group": "lease",
        "method": "POST",
        "path": "/cards/{card_id}/lease/release",
        "operation_id": "releaseCardLease",
        "summary": "Release the card's work lease",
        "why": "Give up a work lease when the work stops, or hand it to the next owner, so live work never sits ownerless.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "owner",
                    "description": "Owner id that holds the lease. Defaults to the caller (actor:\u003cyour actor id\u003e); `me` means the same."
                },
                {
                    "name": "reason",
                    "description": "Short audit text recorded on the card timeline."
                },
                {
                    "name": "handoff-to",
                    "description": "Owner id that takes the lease under a new epoch in the same transaction."
                },
                {
                    "name": "ttl",
                    "description": "Hand-off lease length (60s to 7d); only with --handoff-to. Defaults to the released lease's TTL."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ lease, changed }`; changed is false when the lease was already free. After a hand-off, lease is the new owner's lease.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "lease_held",
            "lease_not_held",
            "outcome_unknown",
            "busy"
        ],
        "concepts": [
            "cards",
            "concurrency",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Releasing a lease that is already free is a no-op. Releasing another owner's unexpired lease fails with lease_held. --handoff-to moves your lease (held, or your own expired lease nobody took) to the next owner with epoch+1 atomically; handing off a free lease fails with lease_not_held. A release without hand-off on live work (in_progress, or an open --next promise) wakes the workspace PM with card_unowned.",
        "examples": [
            {
                "title": "Release a lease",
                "command": "anx lease release card:ramp-batch --owner exec-7f3a --reason 'step 3 merged'"
            },
            {
                "title": "Hand a lease to the next lane",
                "command": "anx lease release card:ramp-batch --owner exec-7f3a --handoff-to exec-9c21 --ttl 2h --reason 'lane rotation'"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "owner",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "handoff_to",
                    "type": "string"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "ttl_seconds",
                    "type": "integer"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "lease.acquire",
            "lease.renew",
            "lease.show"
        ],
        "go_method": "LeaseRelease",
        "ts_method": "leaseRelease"
    },
    {
        "command_id": "lease.renew",
        "cli_path": "lease renew",
        "group": "lease",
        "method": "POST",
        "path": "/cards/{card_id}/lease/renew",
        "operation_id": "renewCardLease",
        "summary": "Renew the card's work lease",
        "why": "Extend a work lease you hold while the work is still alive.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "owner",
                    "description": "Owner id that holds the lease. Defaults to the caller (actor:\u003cyour actor id\u003e); `me` means the same."
                },
                {
                    "name": "ttl",
                    "description": "New lease length from now (60s to 7d); defaults to the lease's current TTL."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ lease, changed }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "lease_held",
            "lease_expired",
            "lease_not_held",
            "outcome_unknown",
            "busy"
        ],
        "concepts": [
            "cards",
            "concurrency",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Renew never resurrects an expired lease (409 lease_expired, CLI exit 12): re-acquire, which takes a new epoch, so a stalled holder always sees that it lost the claim.",
        "examples": [
            {
                "title": "Renew a lease",
                "command": "anx lease renew card:ramp-batch --owner exec-7f3a"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "owner",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "ttl_seconds",
                    "type": "integer"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "lease.acquire",
            "lease.release",
            "lease.show"
        ],
        "go_method": "LeaseRenew",
        "ts_method": "leaseRenew"
    },
    {
        "command_id": "lease.show",
        "cli_path": "lease show",
        "group": "lease",
        "method": "GET",
        "path": "/cards/{card_id}/lease",
        "operation_id": "getCardLease",
        "summary": "Read the card's work lease",
        "why": "See who holds the work lease on a card, its epoch and when it expires, before starting work on it.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ lease }`; `lease.state` is none, held, expired or released, computed from the server clock.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "cards",
            "concurrency"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "A work lease is optimistic concurrency on the server for work claims, not a partition-safe lock. state=expired means any owner may acquire it.",
        "examples": [
            {
                "title": "Check a card's lease",
                "command": "anx lease show card:ramp-batch"
            }
        ],
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "lease.acquire",
            "lease.release",
            "lease.renew"
        ],
        "go_method": "LeaseShow",
        "ts_method": "leaseShow"
    },
    {
        "command_id": "meta.commands.get",
        "cli_path": "meta commands get",
        "group": "meta",
        "method": "GET",
        "path": "/meta/commands/{command_id}",
        "operation_id": "getMetaCommandById",
        "summary": "Get one command metadata entry",
        "why": "Resolve command metadata by stable command id.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ command }`.",
        "error_codes": [
            "meta_unavailable",
            "not_found"
        ],
        "concepts": [
            "compatibility"
        ],
        "stability": "stable",
        "surface": "utility",
        "path_params": [
            "command_id"
        ],
        "adjacent_commands": [
            "meta.commands.list",
            "meta.concepts.get",
            "meta.concepts.list",
            "meta.handshake",
            "meta.health",
            "meta.livez",
            "meta.readyz",
            "meta.version"
        ],
        "go_method": "MetaCommandsGet",
        "ts_method": "metaCommandsGet"
    },
    {
        "command_id": "meta.commands.list",
        "cli_path": "meta commands list",
        "group": "meta",
        "method": "GET",
        "path": "/meta/commands",
        "operation_id": "listMetaCommands",
        "summary": "List command registry metadata",
        "why": "Expose embedded Agent Nexus command metadata for discovery and codegen parity.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns generated command registry JSON.",
        "error_codes": [
            "meta_unavailable"
        ],
        "concepts": [
            "compatibility"
        ],
        "stability": "stable",
        "surface": "utility",
        "adjacent_commands": [
            "meta.commands.get",
            "meta.concepts.get",
            "meta.concepts.list",
            "meta.handshake",
            "meta.health",
            "meta.livez",
            "meta.readyz",
            "meta.version"
        ],
        "go_method": "MetaCommandsList",
        "ts_method": "metaCommandsList"
    },
    {
        "command_id": "meta.concepts.get",
        "cli_path": "meta concepts get",
        "group": "meta",
        "method": "GET",
        "path": "/meta/concepts/{concept_name}",
        "operation_id": "getMetaConceptByName",
        "summary": "Get commands grouped by concept",
        "why": "Expand one concept into related commands.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ concept: {...} }`.",
        "error_codes": [
            "meta_unavailable",
            "not_found"
        ],
        "concepts": [
            "compatibility"
        ],
        "stability": "stable",
        "surface": "utility",
        "path_params": [
            "concept_name"
        ],
        "adjacent_commands": [
            "meta.commands.get",
            "meta.commands.list",
            "meta.concepts.list",
            "meta.handshake",
            "meta.health",
            "meta.livez",
            "meta.readyz",
            "meta.version"
        ],
        "go_method": "MetaConceptsGet",
        "ts_method": "metaConceptsGet"
    },
    {
        "command_id": "meta.concepts.list",
        "cli_path": "meta concepts list",
        "group": "meta",
        "method": "GET",
        "path": "/meta/concepts",
        "operation_id": "listMetaConcepts",
        "summary": "List concept index",
        "why": "Group command metadata by concept tags.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ concepts: [...] }`.",
        "error_codes": [
            "meta_unavailable"
        ],
        "concepts": [
            "compatibility"
        ],
        "stability": "stable",
        "surface": "utility",
        "adjacent_commands": [
            "meta.commands.get",
            "meta.commands.list",
            "meta.concepts.get",
            "meta.handshake",
            "meta.health",
            "meta.livez",
            "meta.readyz",
            "meta.version"
        ],
        "go_method": "MetaConceptsList",
        "ts_method": "metaConceptsList"
    },
    {
        "command_id": "meta.handshake",
        "cli_path": "meta handshake",
        "group": "meta",
        "method": "GET",
        "path": "/meta/handshake",
        "operation_id": "getMetaHandshake",
        "summary": "Compatibility handshake",
        "why": "Surface schema version, command registry digest, CLI gates, and instance metadata.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ core_version, api_version, schema_version, command_registry_digest, web_url?, ... }`.",
        "error_codes": [
            "meta_unavailable"
        ],
        "concepts": [
            "compatibility"
        ],
        "stability": "stable",
        "surface": "utility",
        "adjacent_commands": [
            "meta.commands.get",
            "meta.commands.list",
            "meta.concepts.get",
            "meta.concepts.list",
            "meta.health",
            "meta.livez",
            "meta.readyz",
            "meta.version"
        ],
        "go_method": "MetaHandshake",
        "ts_method": "metaHandshake"
    },
    {
        "command_id": "meta.health",
        "cli_path": "meta health",
        "group": "meta",
        "method": "GET",
        "path": "/health",
        "operation_id": "healthCheck",
        "summary": "Liveness check",
        "why": "Probe whether the core process is alive.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ok: true }`.",
        "concepts": [
            "health"
        ],
        "stability": "stable",
        "surface": "utility",
        "adjacent_commands": [
            "meta.commands.get",
            "meta.commands.list",
            "meta.concepts.get",
            "meta.concepts.list",
            "meta.handshake",
            "meta.livez",
            "meta.readyz",
            "meta.version"
        ],
        "go_method": "MetaHealth",
        "ts_method": "metaHealth"
    },
    {
        "command_id": "meta.livez",
        "cli_path": "meta livez",
        "group": "meta",
        "method": "GET",
        "path": "/livez",
        "operation_id": "livenessCheck",
        "summary": "Liveness check (process)",
        "why": "Lightweight liveness probe independent of storage readiness.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ok: true }`.",
        "concepts": [
            "health"
        ],
        "stability": "stable",
        "surface": "utility",
        "adjacent_commands": [
            "meta.commands.get",
            "meta.commands.list",
            "meta.concepts.get",
            "meta.concepts.list",
            "meta.handshake",
            "meta.health",
            "meta.readyz",
            "meta.version"
        ],
        "go_method": "MetaLivez",
        "ts_method": "metaLivez"
    },
    {
        "command_id": "meta.readyz",
        "cli_path": "meta readyz",
        "group": "meta",
        "method": "GET",
        "path": "/readyz",
        "operation_id": "readinessCheck",
        "summary": "Readiness check",
        "why": "Verify storage and projection subsystems are ready for traffic.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ok: true }` when the workspace is ready.",
        "error_codes": [
            "storage_unavailable"
        ],
        "concepts": [
            "health",
            "readiness"
        ],
        "stability": "stable",
        "surface": "utility",
        "adjacent_commands": [
            "meta.commands.get",
            "meta.commands.list",
            "meta.concepts.get",
            "meta.concepts.list",
            "meta.handshake",
            "meta.health",
            "meta.livez",
            "meta.version"
        ],
        "go_method": "MetaReadyz",
        "ts_method": "metaReadyz"
    },
    {
        "command_id": "meta.version",
        "cli_path": "meta version",
        "group": "meta",
        "method": "GET",
        "path": "/version",
        "operation_id": "getVersion",
        "summary": "Get contract version",
        "why": "Check compatibility between clients and core before writes.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ schema_version, command_registry_digest }`.",
        "concepts": [
            "compatibility"
        ],
        "stability": "stable",
        "surface": "utility",
        "adjacent_commands": [
            "meta.commands.get",
            "meta.commands.list",
            "meta.concepts.get",
            "meta.concepts.list",
            "meta.handshake",
            "meta.health",
            "meta.livez",
            "meta.readyz"
        ],
        "go_method": "MetaVersion",
        "ts_method": "metaVersion"
    },
    {
        "command_id": "notifications.settings.get",
        "cli_path": "notifications settings get",
        "group": "notifications",
        "method": "GET",
        "path": "/notification-settings",
        "operation_id": "notification_settings_get",
        "summary": "Read the caller's notification channel settings",
        "why": "Read the caller's notification channels and the channels adapters can deliver.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with the named delivery objects.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Human principals only; each principal reads its own settings.",
        "adjacent_commands": [
            "notifications.settings.set"
        ],
        "go_method": "NotificationsSettingsGet",
        "ts_method": "notificationsSettingsGet"
    },
    {
        "command_id": "notifications.settings.set",
        "cli_path": "notifications settings set",
        "group": "notifications",
        "method": "PUT",
        "path": "/notification-settings",
        "operation_id": "notification_settings_set",
        "summary": "Replace the caller's notification channel settings",
        "why": "Replace the caller's notification channels, addresses and push or digest opt-ins.",
        "input_mode": "file-and-body",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "file-and-body",
            "flags": [
                {
                    "name": "body-file",
                    "required": true,
                    "description": "UTF-8 notification settings JSON file or stdin (-)."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with the named delivery objects.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Human principals only. The whole channel list is replaced; channels must be delivered by an active adapter.",
        "examples": [
            {
                "title": "Set channels",
                "command": "anx notifications settings set --body-file settings.json"
            }
        ],
        "body_schema": {
            "required": [
                {
                    "name": "channels",
                    "type": "list\u003cany\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "notifications.settings.get"
        ],
        "go_method": "NotificationsSettingsSet",
        "ts_method": "notificationsSettingsSet"
    },
    {
        "command_id": "ops.blob.usage.rebuild",
        "cli_path": "ops blob usage rebuild",
        "group": "ops",
        "method": "POST",
        "path": "/ops/blob-usage/rebuild",
        "operation_id": "rebuildBlobUsage",
        "summary": "Rebuild blob usage accounting",
        "why": "Repair path for derived blob accounting after storage events.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ok: true }` or error.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "ops",
            "maintenance"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "ops.health",
            "ops.usage.summary"
        ],
        "go_method": "OpsBlobUsageRebuild",
        "ts_method": "opsBlobUsageRebuild"
    },
    {
        "command_id": "ops.health",
        "cli_path": "ops health",
        "group": "ops",
        "method": "GET",
        "path": "/ops/health",
        "operation_id": "getOpsHealth",
        "summary": "Workspace ops health",
        "why": "Operational readiness for projections, jobs, and operators.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns structured health JSON.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "health",
            "ops"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "ops.blob.usage.rebuild",
            "ops.usage.summary"
        ],
        "go_method": "OpsHealth",
        "ts_method": "opsHealth"
    },
    {
        "command_id": "ops.usage.summary",
        "cli_path": "ops usage summary",
        "group": "ops",
        "method": "GET",
        "path": "/ops/usage-summary",
        "operation_id": "getOpsUsageSummary",
        "summary": "Workspace usage summary",
        "why": "Operator-facing storage and count telemetry for the workspace.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns usage envelope JSON.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "ops",
            "quotas"
        ],
        "stability": "beta",
        "surface": "utility",
        "adjacent_commands": [
            "ops.blob.usage.rebuild",
            "ops.health"
        ],
        "go_method": "OpsUsageSummary",
        "ts_method": "opsUsageSummary"
    },
    {
        "command_id": "overview.changes",
        "cli_path": "overview changes",
        "group": "overview",
        "method": "GET",
        "path": "/overview/changes",
        "operation_id": "getOverviewChanges",
        "summary": "Read bounded changes since this principal last viewed Overview",
        "why": "Read a compact digest of completed steps, health transitions, answered asks and new decisions.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the principal-scoped bounded change digest.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "home",
            "cards"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Read-only; never advances the baseline. First visit returns null since and empty items.",
        "adjacent_commands": [
            "overview.get"
        ],
        "go_method": "OverviewChanges",
        "ts_method": "overviewChanges"
    },
    {
        "command_id": "overview.get",
        "cli_path": "overview",
        "group": "overview",
        "method": "GET",
        "path": "/overview",
        "operation_id": "getOverview",
        "summary": "Read the same active-work Overview projection used by the web UI.",
        "why": "Read the same active-work Overview projection used by the web UI.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the workspace Overview projection.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "home",
            "documents",
            "cards"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Includes since_you_last_looked against the prior visit, then records the authenticated viewer baseline. Read /overview/changes without advancing it.",
        "adjacent_commands": [
            "overview.changes"
        ],
        "go_method": "OverviewGet",
        "ts_method": "overviewGet"
    },
    {
        "command_id": "plan.set",
        "cli_path": "plan set",
        "group": "plan",
        "method": "PUT",
        "path": "/cards/{card_id}/plan",
        "operation_id": "setCardPlan",
        "summary": "Replace a card plan with an audited edit",
        "why": "Add linked steps rather than writing progress prose. Never select a view.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the current principal-scoped read projection.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "write"
        ],
        "stability": "stable",
        "surface": "canonical",
        "agent_notes": "One plan per initiative. CLI --from-file contains {steps:[...]}; the CLI reads the card token before writing, or accepts --if-updated-at. Step ref values are typed refs or http(s) URLs; a bare tracker id (SCA-123) or pull number (#123) is a CLI usage error naming that step. Step helpers compose the same PUT. Conflicts require reconciliation; never choose a view.",
        "body_schema": {
            "required": [
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                },
                {
                    "name": "plan.steps",
                    "type": "list\u003cany\u003e"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "plan.show"
        ],
        "go_method": "PlanSet",
        "ts_method": "planSet"
    },
    {
        "command_id": "plan.show",
        "cli_path": "plan show",
        "group": "plan",
        "method": "GET",
        "path": "/cards/{card_id}/plan",
        "operation_id": "showCardPlan",
        "summary": "Read a card plan and computed state",
        "why": "Read live initiative steps, progress and health.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the current principal-scoped read projection.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "cards",
            "read"
        ],
        "stability": "stable",
        "surface": "canonical",
        "agent_notes": "Read plan_state for effective status, progress, shape, critical path and health. An unset plan returns null plan and plan_state.",
        "path_params": [
            "card_id"
        ],
        "adjacent_commands": [
            "plan.set"
        ],
        "go_method": "PlanShow",
        "ts_method": "planShow"
    },
    {
        "command_id": "ref_edges.list",
        "cli_path": "ref-edges list",
        "group": "ref-edges",
        "method": "GET",
        "path": "/ref-edges",
        "operation_id": "listRefEdges",
        "summary": "List ref edges (forward or reverse indexed lookup)",
        "why": "Query the write-through ref index by source or target typed ref (mutually exclusive); reverse lookup uses target_ref.",
        "input_mode": "query",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ref_edges }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token"
        ],
        "concepts": [
            "refs",
            "inspection"
        ],
        "stability": "beta",
        "surface": "diagnostic",
        "go_method": "RefEdgesList",
        "ts_method": "refEdgesList"
    },
    {
        "command_id": "refs.resolve",
        "cli_path": "refs resolve",
        "group": "refs",
        "method": "POST",
        "path": "/refs/resolve",
        "operation_id": "resolveRefsBatch",
        "summary": "Resolve up to 200 refs in input order",
        "why": "Resolve ref chips and previews in one read request; unknown refs remain in the result.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the current principal-scoped read projection.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "read"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Read-only POST. CLI accepts positional refs or --from-file containing {refs:[...]}. Preserve unknown refs, order and duplicates; maximum 200. Resolves card, document, topic, board, series and external refs, plus document_revision and card_revision refs by revision id or `\u003cparent\u003e-r\u003cN\u003e` handle through their parent.",
        "body_schema": {
            "required": [
                {
                    "name": "refs",
                    "type": "list\u003cstring\u003e"
                }
            ]
        },
        "go_method": "RefsResolve",
        "ts_method": "refsResolve"
    },
    {
        "command_id": "report.preview",
        "cli_path": "report preview",
        "group": "report",
        "method": "POST",
        "path": "/reports/preview",
        "operation_id": "previewReportContent",
        "summary": "Materialize live panels from unsaved visual report content",
        "why": "Preview an unsaved report with current live workspace data.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ observed_at, panels }`; no document or revision is created.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "unavailable"
        ],
        "concepts": [
            "docs",
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Read-only and principal-scoped. Accepts the same bounded version 1 report shape as a saved document and materializes its live queries without writing a document. Each panel reports status, observation time, data and truncation.",
        "body_schema": {
            "required": [
                {
                    "name": "report",
                    "type": "object"
                }
            ]
        },
        "adjacent_commands": [
            "report.render"
        ],
        "go_method": "ReportPreview",
        "ts_method": "reportPreview"
    },
    {
        "command_id": "report.render",
        "cli_path": "report render",
        "group": "report",
        "method": "GET",
        "path": "/docs/{document_id}/report",
        "operation_id": "renderReport",
        "summary": "Materialize live panels from the current visual report revision",
        "why": "Read the same live dashboard data shown to a workspace reader.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ document_ref, revision_ref, observed_at, panels }`; every panel includes resolved live/authored provenance and authored review metadata.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "not_found",
            "invalid_request",
            "unavailable"
        ],
        "concepts": [
            "docs",
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Both text and structured version 1 visual reports are supported. Authored review metadata is returned for every static panel. Reading a pinned report checks deadlines and durably deduplicates author-only inbox reminders per panel and revision. Each live or series-bound panel is independently materialized with status ok, stale or unavailable, observation time, data and an explicit truncated flag. Never infer zero work from an unavailable or truncated panel. Native work, event and decision candidates are bounded to 200 per request scope, with truncated marking additional candidates. Archived boards and their work are excluded. Private PM events remain private.",
        "path_params": [
            "document_id"
        ],
        "adjacent_commands": [
            "report.preview"
        ],
        "go_method": "ReportRender",
        "ts_method": "reportRender"
    },
    {
        "command_id": "rulings.confirm",
        "cli_path": "rulings confirm",
        "group": "rulings",
        "method": "POST",
        "path": "/rulings/{ruling_id}/confirm",
        "operation_id": "confirmOperatingRuling",
        "summary": "Confirm a standing operating ruling",
        "description": "A human confirms in Decide. Any member may instead confirm with decision_ref, a plain, never-revised ask the caller can read whose title or details list this ruling's content_digest, answered by a human with exactly \"Confirm all\" or \"Confirm \u003cruling_id\u003e\". Core verifies the answer and the answerer. The ruling keeps decided_for and decision_recorded; the ask reference is not served. The proposal and the rulings it supersedes change status atomically. An active confirmation also supersedes the other unconfirmed proposals in the same scope and topic, except ones the confirmed ruling relates to as independent or amends and ones that themselves declare any relation to the confirmed ruling. The same request key replays its original receipt.",
        "why": "Make the proposed rule authoritative.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ruling }`.",
        "error_codes": [
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "needs_relation",
            "ruling_changed",
            "ruling_already_decided",
            "ruling_relation_changed"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "File one anx ask listing each ruling's content_digest with proposals \"Confirm all\" and \"Hold\"; after the human answers Confirm all, pass --decision event:\u003cask-id\u003e.",
        "body_schema": {
            "required": [
                {
                    "name": "idempotency_key",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "decision_ref",
                    "type": "string"
                },
                {
                    "name": "expected_content_digest",
                    "type": "string"
                },
                {
                    "name": "expected_status",
                    "type": "string",
                    "enum_values": [
                        "active",
                        "proposed"
                    ]
                },
                {
                    "name": "mode",
                    "type": "string",
                    "enum_values": [
                        "live",
                        "shadow"
                    ]
                }
            ]
        },
        "path_params": [
            "ruling_id"
        ],
        "adjacent_commands": [
            "rulings.create",
            "rulings.list",
            "rulings.propose",
            "rulings.projection",
            "rulings.revoke",
            "rulings.test",
            "rulings.withdraw"
        ],
        "go_method": "RulingsConfirm",
        "ts_method": "rulingsConfirm"
    },
    {
        "command_id": "rulings.create",
        "cli_path": "rulings create",
        "group": "rulings",
        "method": "POST",
        "path": "/rulings",
        "operation_id": "createStandingRuling",
        "summary": "Make an answer to one ask a standing ruling",
        "description": "Human only. `answer` makes the given answer apply to every later ask with the same title, whoever asks. `not_a_decision` records that the ask should not have reached a human: later asks from the same requester whose title differs only in its numbers are stored as an fyi instead. A newer ruling for the same question replaces the older one. The ask must already be answered or sent back (409 ask_open otherwise), and the caller must be able to read it.",
        "why": "Stop a repeated question from returning to Decide.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ruling }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "human_required",
            "not_found",
            "ask_open",
            "idempotency_conflict"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Human principals only; agents receive human_required.",
        "body_schema": {
            "required": [
                {
                    "name": "ask_ref",
                    "type": "string"
                },
                {
                    "name": "kind",
                    "type": "string",
                    "enum_values": [
                        "answer",
                        "not_a_decision"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "answer",
                    "type": "string"
                },
                {
                    "name": "idempotency_key",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "rulings.confirm",
            "rulings.list",
            "rulings.propose",
            "rulings.projection",
            "rulings.revoke",
            "rulings.test",
            "rulings.withdraw"
        ],
        "go_method": "RulingsCreate",
        "ts_method": "rulingsCreate"
    },
    {
        "command_id": "rulings.list",
        "cli_path": "rulings list",
        "group": "rulings",
        "method": "GET",
        "path": "/rulings",
        "operation_id": "listStandingRulings",
        "summary": "List standing rulings",
        "description": "Returns one page of rulings and the current revision. A structural match may settle an ask at filing.",
        "why": "Check whether a human already answered this kind of question.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ rulings }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "inbox",
            "read"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Any authenticated member. Follow next_cursor to continue the indexed list.",
        "adjacent_commands": [
            "rulings.confirm",
            "rulings.create",
            "rulings.propose",
            "rulings.projection",
            "rulings.revoke",
            "rulings.test",
            "rulings.withdraw"
        ],
        "go_method": "RulingsList",
        "ts_method": "rulingsList"
    },
    {
        "command_id": "rulings.projection",
        "cli_path": "rulings pull",
        "group": "rulings",
        "method": "GET",
        "path": "/rulings/projection",
        "operation_id": "listOperatingRulings",
        "summary": "Read a page of the operating ruling projection",
        "description": "Authenticated workspace members receive a bounded page of visible operating rulings, including proposals and inactive history.",
        "why": "Refresh the advisory cache for local ruling lookup and checks.",
        "input_mode": "query",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ rulings, source_revision, next_cursor? }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request"
        ],
        "concepts": [
            "inbox",
            "read"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Pages include the revision used for cache consistency.",
        "adjacent_commands": [
            "rulings.confirm",
            "rulings.create",
            "rulings.list",
            "rulings.propose",
            "rulings.revoke",
            "rulings.test",
            "rulings.withdraw"
        ],
        "go_method": "RulingsProjection",
        "ts_method": "rulingsProjection"
    },
    {
        "command_id": "rulings.propose",
        "cli_path": "rulings propose",
        "group": "rulings",
        "method": "POST",
        "path": "/rulings/propose",
        "operation_id": "proposeOperatingRuling",
        "summary": "Propose a standing operating ruling in Decide",
        "description": "Authenticated members can propose. A successful proposal is pending human confirmation. Missing relations to visible same-topic rulings return a usage redirect. A blocking peer outside the caller's access returns a conflict without its identity.",
        "why": "Put a proposed operating rule before a human.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ruling }` or a relation redirect.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "needs_relation",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Keep the same idempotency key when retrying an uncertain submission.",
        "body_schema": {
            "required": [
                {
                    "name": "body",
                    "type": "string"
                },
                {
                    "name": "idempotency_key",
                    "type": "string"
                },
                {
                    "name": "ruling_id",
                    "type": "string"
                },
                {
                    "name": "scope",
                    "type": "string",
                    "enum_values": [
                        "account",
                        "workspace"
                    ]
                },
                {
                    "name": "source_quote",
                    "type": "string"
                },
                {
                    "name": "title",
                    "type": "string"
                },
                {
                    "name": "topic",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "aliases",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "matcher.answer",
                    "type": "string"
                },
                {
                    "name": "matcher.effect",
                    "type": "string",
                    "enum_values": [
                        "answer",
                        "surface",
                        "tell"
                    ]
                },
                {
                    "name": "matcher.expires_at",
                    "type": "datetime"
                },
                {
                    "name": "matcher.mode",
                    "type": "string",
                    "enum_values": [
                        "live",
                        "shadow"
                    ]
                },
                {
                    "name": "matcher.predicates",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "matcher.regex",
                    "type": "string"
                },
                {
                    "name": "matcher.regex_field",
                    "type": "string",
                    "enum_values": [
                        "action",
                        "text",
                        "title"
                    ]
                },
                {
                    "name": "relations",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "source",
                    "type": "string"
                },
                {
                    "name": "status_hint",
                    "type": "string",
                    "enum_values": [
                        "active",
                        "historical",
                        "revoked",
                        "spent",
                        "superseded"
                    ]
                },
                {
                    "name": "superseded_by_hint",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "rulings.confirm",
            "rulings.create",
            "rulings.list",
            "rulings.projection",
            "rulings.revoke",
            "rulings.test",
            "rulings.withdraw"
        ],
        "go_method": "RulingsPropose",
        "ts_method": "rulingsPropose"
    },
    {
        "command_id": "rulings.revoke",
        "cli_path": "rulings revoke",
        "group": "rulings",
        "method": "POST",
        "path": "/rulings/{ruling_id}/revoke",
        "operation_id": "revokeStandingRuling",
        "summary": "Revoke a standing ruling",
        "description": "Human only. The ruling stops answering asks; asks it already answered are unchanged. Revoking twice is a no-op.",
        "why": "Take back a standing answer.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ ruling }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "human_required",
            "not_found"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Human principals only.",
        "path_params": [
            "ruling_id"
        ],
        "adjacent_commands": [
            "rulings.confirm",
            "rulings.create",
            "rulings.list",
            "rulings.propose",
            "rulings.projection",
            "rulings.test",
            "rulings.withdraw"
        ],
        "go_method": "RulingsRevoke",
        "ts_method": "rulingsRevoke"
    },
    {
        "command_id": "rulings.test",
        "cli_path": "rulings test",
        "group": "rulings",
        "method": "POST",
        "path": "/rulings/{ruling_id}/matcher/test",
        "operation_id": "testRulingMatcher",
        "summary": "Test a ruling matcher without recording a use",
        "why": "Test a ruling matcher without recording a use.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns RulingMatcherTestResult.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "human_required",
            "not_found",
            "conflict",
            "idempotency_conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Uses the caller’s visibility and requester identity.",
        "body_schema": {
            "required": [
                {
                    "name": "event.actor_id",
                    "type": "string"
                },
                {
                    "name": "event.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "event.refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "event.summary",
                    "type": "string"
                },
                {
                    "name": "event.type",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "event.payload",
                    "type": "object"
                },
                {
                    "name": "event.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "event.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "event.thread_ref",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "ruling_id"
        ],
        "adjacent_commands": [
            "rulings.confirm",
            "rulings.create",
            "rulings.list",
            "rulings.propose",
            "rulings.projection",
            "rulings.revoke",
            "rulings.withdraw"
        ],
        "go_method": "RulingsTest",
        "ts_method": "rulingsTest"
    },
    {
        "command_id": "rulings.withdraw",
        "cli_path": "rulings withdraw",
        "group": "rulings",
        "method": "POST",
        "path": "/rulings/withdraw",
        "operation_id": "withdrawOperatingRulings",
        "summary": "Withdraw unconfirmed operating ruling proposals",
        "description": "Removes proposals that were never confirmed, with their names, so a merged ruling can carry those names as aliases. Each withdrawn row is archived whole. An agent withdraws only its own proposals, unless it is the workspace ops agent (ask policy routing.ops_agent) and names the active ruling in the same scope and topic that replaced them plus a reason. A human may withdraw any. The set is atomic. A remaining ruling that still relates to one in the set fails the request. Active and retired rulings cannot be withdrawn.",
        "why": "Clear proposals that a merged ruling replaces.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ withdrawn }`.",
        "error_codes": [
            "invalid_request",
            "forbidden",
            "not_found",
            "conflict",
            "idempotency_conflict"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "List every proposal to withdraw; a remaining proposal that relates to one in the set fails the request, so include related proposals together.",
        "body_schema": {
            "required": [
                {
                    "name": "idempotency_key",
                    "type": "string"
                },
                {
                    "name": "ruling_ids",
                    "type": "list\u003cany\u003e"
                }
            ],
            "optional": [
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "superseded_by",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "rulings.confirm",
            "rulings.create",
            "rulings.list",
            "rulings.propose",
            "rulings.projection",
            "rulings.revoke",
            "rulings.test"
        ],
        "go_method": "RulingsWithdraw",
        "ts_method": "rulingsWithdraw"
    },
    {
        "command_id": "runs.get",
        "cli_path": "runs get",
        "group": "runs",
        "method": "GET",
        "path": "/runs/{run_id}",
        "operation_id": "getRun",
        "summary": "Get one run",
        "description": "Any authenticated workspace principal.",
        "why": "Inspect execution attribution and outcome.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ run }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "runs",
            "agents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "path_params": [
            "run_id"
        ],
        "adjacent_commands": [
            "runs.upsert",
            "runs.list"
        ],
        "go_method": "RunsGet",
        "ts_method": "runsGet"
    },
    {
        "command_id": "runs.list",
        "cli_path": "runs list",
        "group": "runs",
        "method": "GET",
        "path": "/runs",
        "operation_id": "listRuns",
        "summary": "List launcher runs",
        "description": "Any authenticated workspace principal. Newest started_at first, then ID; cursor is opaque. `active=true` means nonterminal state and alive liveness.",
        "why": "See current and recent agent executions.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ runs, next_cursor? }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request"
        ],
        "concepts": [
            "runs",
            "agents",
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "adjacent_commands": [
            "runs.get",
            "runs.upsert"
        ],
        "go_method": "RunsList",
        "ts_method": "runsList"
    },
    {
        "command_id": "runs.upsert",
        "cli_path": "runs ingest",
        "group": "runs",
        "method": "POST",
        "path": "/runs",
        "operation_id": "upsertRun",
        "summary": "Idempotently ingest a launcher run",
        "description": "Derived-agent bearer only. Authenticated agent must equal agent_id and belong to host_id. Composite key `(launcher, host_id, external_id)` is immutable; a conflicting agent or immutable field returns run_identity_conflict. State and observation timestamps cannot regress. Terminal states are absorbing except an identical replay; unknown is provisional and may advance to any observed state. A terminal run never changes a card.",
        "why": "Map one agentctl execution envelope to a durable run.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ run, created, replayed }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "host_revoked",
            "run_identity_conflict",
            "run_state_regression"
        ],
        "concepts": [
            "runs",
            "agents",
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Validate workspace identity and route-specific proof before mutation; error codes are stable.",
        "body_schema": {
            "required": [
                {
                    "name": "adapter",
                    "type": "string"
                },
                {
                    "name": "agent_id",
                    "type": "string"
                },
                {
                    "name": "external_id",
                    "type": "string"
                },
                {
                    "name": "host_id",
                    "type": "string"
                },
                {
                    "name": "labels",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "last_observed_at",
                    "type": "datetime"
                },
                {
                    "name": "launcher",
                    "type": "string",
                    "enum_values": [
                        "agentctl"
                    ]
                },
                {
                    "name": "liveness",
                    "type": "string",
                    "enum_values": [
                        "alive",
                        "stale",
                        "unknown"
                    ]
                },
                {
                    "name": "result_collected",
                    "type": "boolean"
                },
                {
                    "name": "state",
                    "type": "string",
                    "enum_values": [
                        "cancelled",
                        "completed",
                        "failed",
                        "running",
                        "starting",
                        "unknown"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "branch",
                    "type": "string"
                },
                {
                    "name": "card_ref",
                    "type": "string"
                },
                {
                    "name": "ended_at",
                    "type": "datetime"
                },
                {
                    "name": "model",
                    "type": "string"
                },
                {
                    "name": "repository",
                    "type": "string"
                },
                {
                    "name": "started_at",
                    "type": "datetime"
                }
            ]
        },
        "adjacent_commands": [
            "runs.get",
            "runs.list"
        ],
        "go_method": "RunsUpsert",
        "ts_method": "runsUpsert"
    },
    {
        "command_id": "secrets.create",
        "cli_path": "secret create",
        "group": "secret",
        "method": "POST",
        "path": "/secrets",
        "operation_id": "createSecret",
        "summary": "Create secret",
        "why": "Store an encrypted workspace credential with metadata.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ secret }` (metadata only, value is not echoed).",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "human_only",
            "invalid_request",
            "resource_exists",
            "secrets_not_configured"
        ],
        "concepts": [
            "secrets",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Only human principals may create secrets.",
        "body_schema": {
            "required": [
                {
                    "name": "name",
                    "type": "string"
                },
                {
                    "name": "value",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "description",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "secrets.delete",
            "secrets.reveal-batch",
            "secrets.reveal",
            "secrets.list",
            "secrets.update"
        ],
        "go_method": "SecretsCreate",
        "ts_method": "secretsCreate"
    },
    {
        "command_id": "secrets.delete",
        "cli_path": "secret delete",
        "group": "secret",
        "method": "DELETE",
        "path": "/secrets/{secret_id}",
        "operation_id": "deleteSecret",
        "summary": "Delete secret",
        "why": "Permanently remove a secret and its encrypted value.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ deleted: true, secret_id }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "human_only",
            "not_found",
            "secrets_not_configured"
        ],
        "concepts": [
            "secrets",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Only human principals may delete secrets.",
        "path_params": [
            "secret_id"
        ],
        "adjacent_commands": [
            "secrets.create",
            "secrets.reveal-batch",
            "secrets.reveal",
            "secrets.list",
            "secrets.update"
        ],
        "go_method": "SecretsDelete",
        "ts_method": "secretsDelete"
    },
    {
        "command_id": "secrets.list",
        "cli_path": "secret list",
        "group": "secret",
        "method": "GET",
        "path": "/secrets",
        "operation_id": "listSecrets",
        "summary": "List secrets",
        "why": "List workspace secret metadata without exposing values.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ secrets }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "secrets"
        ],
        "stability": "beta",
        "surface": "canonical",
        "adjacent_commands": [
            "secrets.create",
            "secrets.delete",
            "secrets.reveal-batch",
            "secrets.reveal",
            "secrets.update"
        ],
        "go_method": "SecretsList",
        "ts_method": "secretsList"
    },
    {
        "command_id": "secrets.reveal",
        "cli_path": "secret get --reveal",
        "group": "secret",
        "method": "POST",
        "path": "/secrets/{secret_id}/reveal",
        "operation_id": "revealSecret",
        "summary": "Reveal secret value",
        "why": "Decrypt and return a secret value. Logged in audit.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ name, value }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found",
            "secrets_not_configured"
        ],
        "concepts": [
            "secrets"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Every reveal is logged in auth audit. POST (not GET) to prevent caching.",
        "path_params": [
            "secret_id"
        ],
        "adjacent_commands": [
            "secrets.create",
            "secrets.delete",
            "secrets.reveal-batch",
            "secrets.list",
            "secrets.update"
        ],
        "go_method": "SecretsReveal",
        "ts_method": "secretsReveal"
    },
    {
        "command_id": "secrets.reveal-batch",
        "cli_path": "secret exec",
        "group": "secret",
        "method": "POST",
        "path": "/secrets/reveal-batch",
        "operation_id": "revealSecretsBatch",
        "summary": "Reveal multiple secrets by name",
        "why": "Batch-fetch secrets for env injection. Each reveal is audited.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ secrets: [{ name, value }] }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found",
            "invalid_request",
            "secrets_not_configured"
        ],
        "concepts": [
            "secrets"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Each resolved secret generates an audit event. Missing names return not_found.",
        "body_schema": {
            "required": [
                {
                    "name": "names",
                    "type": "list\u003cstring\u003e"
                }
            ]
        },
        "adjacent_commands": [
            "secrets.create",
            "secrets.delete",
            "secrets.reveal",
            "secrets.list",
            "secrets.update"
        ],
        "go_method": "SecretsRevealBatch",
        "ts_method": "secretsRevealBatch"
    },
    {
        "command_id": "secrets.update",
        "cli_path": "secret update",
        "group": "secret",
        "method": "PUT",
        "path": "/secrets/{secret_id}",
        "operation_id": "updateSecret",
        "summary": "Update secret value",
        "why": "Replace an encrypted secret value.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ secret }` (metadata only).",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "human_only",
            "not_found",
            "invalid_request",
            "secrets_not_configured"
        ],
        "concepts": [
            "secrets",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Only human principals may update secrets.",
        "body_schema": {
            "required": [
                {
                    "name": "value",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "description",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "secret_id"
        ],
        "adjacent_commands": [
            "secrets.create",
            "secrets.delete",
            "secrets.reveal-batch",
            "secrets.reveal",
            "secrets.list"
        ],
        "go_method": "SecretsUpdate",
        "ts_method": "secretsUpdate"
    },
    {
        "command_id": "series.list",
        "cli_path": "series list",
        "group": "series",
        "method": "GET",
        "path": "/series",
        "operation_id": "series_list",
        "summary": "List pushed series",
        "why": "List pushed series.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "adjacent_commands": [
            "series.push",
            "series.query",
            "series.show"
        ],
        "go_method": "SeriesList",
        "ts_method": "seriesList"
    },
    {
        "command_id": "series.push",
        "cli_path": "series push",
        "group": "series",
        "method": "POST",
        "path": "/series/{name}/points",
        "operation_id": "series_push",
        "summary": "Push one declared series point",
        "description": "Scoped credentials have a default-deny series.points.push capability for declared resources only. Exact same-timestamp retries are idempotent. A changed raw observation at the same timestamp replaces its value and consumes daily ingestion budget; rolled-up observations cannot be corrected through push. Safety bounds are independent of commercial quotas. Fixed UTC-minute request budgets are 1200 per adapter and 2400 per workspace, counting retries; accepted points are capped at 100000 per UTC day. In-flight scoped requests are limited to two per adapter and four per workspace. Timestamps may be at most 90 days old or five minutes ahead. Raw retention is 90 days; daily rollups never expire.",
        "why": "Push one declared series point.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "adapter",
                    "description": "Declared adapter; omitted means resolve from series inventory."
                },
                {
                    "name": "label",
                    "description": "Repeated exact k=v labels."
                },
                {
                    "name": "ts",
                    "description": "RFC3339 observation timestamp."
                },
                {
                    "name": "from-command",
                    "description": "Read a number or JSON point from the argv after --."
                },
                {
                    "name": "series",
                    "description": "Series name when from-command stdout is a number."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity",
            "series_rate_limited"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "stable",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "examples": [
            {
                "title": "Push a number",
                "command": "anx series push builds 12 --label initiative=launch"
            },
            {
                "title": "Push command output",
                "command": "anx series push builds --from-command -- ./count-builds"
            }
        ],
        "body_schema": {
            "optional": [
                {
                    "name": "labels",
                    "type": "object"
                },
                {
                    "name": "state",
                    "type": "string"
                },
                {
                    "name": "ts",
                    "type": "datetime"
                },
                {
                    "name": "value",
                    "type": "number"
                }
            ]
        },
        "path_params": [
            "name"
        ],
        "adjacent_commands": [
            "series.list",
            "series.query",
            "series.show"
        ],
        "go_method": "SeriesPush",
        "ts_method": "seriesPush"
    },
    {
        "command_id": "series.query",
        "cli_path": "series query",
        "group": "series",
        "method": "GET",
        "path": "/series/{name}/query",
        "operation_id": "series_query",
        "summary": "Query a bounded series range",
        "why": "Query a bounded series range.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "path_params": [
            "name"
        ],
        "adjacent_commands": [
            "series.list",
            "series.push",
            "series.show"
        ],
        "go_method": "SeriesQuery",
        "ts_method": "seriesQuery"
    },
    {
        "command_id": "series.show",
        "cli_path": "series show",
        "group": "series",
        "method": "GET",
        "path": "/series/{name}",
        "operation_id": "series_show",
        "summary": "Show a series and its provenance",
        "why": "Show a series and its provenance.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns JSON with provenance and explicit freshness.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "series_capacity"
        ],
        "concepts": [
            "documents"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Explicit declared push source; core never fetches external data.",
        "path_params": [
            "name"
        ],
        "adjacent_commands": [
            "series.list",
            "series.push",
            "series.query"
        ],
        "go_method": "SeriesShow",
        "ts_method": "seriesShow"
    },
    {
        "command_id": "sessions.get",
        "cli_path": "sessions get",
        "group": "sessions",
        "method": "GET",
        "path": "/sessions/{session_id}",
        "operation_id": "sessionsGet",
        "summary": "Read your private native session",
        "why": "Read your private native session without assigning, moving, or completing work.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `SessionResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "sessions_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.",
        "path_params": [
            "session_id"
        ],
        "adjacent_commands": [
            "sessions.register"
        ],
        "go_method": "SessionsGet",
        "ts_method": "sessionsGet"
    },
    {
        "command_id": "sessions.register",
        "cli_path": "sessions register",
        "group": "sessions",
        "method": "POST",
        "path": "/sessions",
        "operation_id": "sessionsRegister",
        "summary": "Register or refresh a private native session",
        "why": "Register or refresh a private native session without assigning, moving, or completing work.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `SessionResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "sessions_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.",
        "body_schema": {
            "required": [
                {
                    "name": "activity",
                    "type": "string",
                    "enum_values": [
                        "active",
                        "closed",
                        "idle"
                    ]
                },
                {
                    "name": "capabilities.history",
                    "type": "string",
                    "enum_values": [
                        "supported",
                        "unknown",
                        "unsupported"
                    ]
                },
                {
                    "name": "capabilities.logs",
                    "type": "string",
                    "enum_values": [
                        "supported",
                        "unknown",
                        "unsupported"
                    ]
                },
                {
                    "name": "capabilities.resume",
                    "type": "string",
                    "enum_values": [
                        "supported",
                        "unknown",
                        "unsupported"
                    ]
                },
                {
                    "name": "native_session_id",
                    "type": "string"
                },
                {
                    "name": "provider",
                    "type": "string"
                },
                {
                    "name": "sequence",
                    "type": "integer"
                }
            ],
            "optional": [
                {
                    "name": "host_scope",
                    "type": "string"
                },
                {
                    "name": "native_session_id_kind",
                    "type": "string",
                    "enum_values": [
                        "opaque",
                        "provider_session_sha256"
                    ]
                }
            ]
        },
        "adjacent_commands": [
            "sessions.get"
        ],
        "go_method": "SessionsRegister",
        "ts_method": "sessionsRegister"
    },
    {
        "command_id": "sync.disable",
        "cli_path": "sync disable",
        "group": "sync",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Disable a directory file transport while preserving original work.",
        "why": "Disable a directory file transport while preserving original work.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local file binding and health.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "file_transport_capacity"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Offline local operation. Clears generated caches, disables the directory job and retains unconfirmed originals and frozen requests.",
        "examples": [
            {
                "title": "Disable a directory file transport while preserving original work.",
                "command": "anx sync disable ./project"
            }
        ],
        "adjacent_commands": [
            "sync.enable",
            "sync.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "sync.enable",
        "cli_path": "sync enable",
        "group": "sync",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Opt into directory-scoped file notes and a read-only card mirror.",
        "why": "Opt into directory-scoped file notes and a read-only card mirror.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local file binding and health.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "file_transport_capacity"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Explicit workspace/host/actor and at most 100 cards. Registers a files-only host job; never installs a service. Producer UUIDs and notes plus optional next only; no credentials in the mounted outbox.",
        "examples": [
            {
                "title": "Opt into directory-scoped file notes and a read-only card mirror.",
                "command": "anx sync enable ./project --card-id card:work --dry-run"
            }
        ],
        "adjacent_commands": [
            "sync.disable",
            "sync.status"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "sync.status",
        "cli_path": "sync status",
        "group": "sync",
        "method": "LOCAL",
        "path": "",
        "operation_id": "",
        "summary": "Inspect a directory file binding, retained queue and mirror freshness.",
        "why": "Inspect a directory file binding, retained queue and mirror freshness.",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Envelope v2 with local file binding and health.",
        "error_codes": [
            "invalid_flags",
            "invalid_args",
            "identity_changed",
            "file_transport_capacity"
        ],
        "concepts": [
            "integrations"
        ],
        "stability": "beta",
        "surface": "utility",
        "agent_notes": "Offline bounded local inspection; shows pending head, first attempt, retry time, capacity and stale_after. Never drains or sends.",
        "examples": [
            {
                "title": "Inspect a directory file binding, retained queue and mirror freshness.",
                "command": "anx sync status ./project"
            }
        ],
        "adjacent_commands": [
            "sync.disable",
            "sync.enable"
        ],
        "go_method": "",
        "ts_method": ""
    },
    {
        "command_id": "threads.context",
        "cli_path": "threads context",
        "group": "threads",
        "method": "GET",
        "path": "/threads/{thread_id}/context",
        "operation_id": "getThreadContext",
        "summary": "Get backing thread coordination context",
        "why": "Load a compact coordination bundle (thread, recent events, key artifacts, cards, documents) for inspection and triage.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ thread, recent_events, key_artifacts, open_cards, documents }` plus forward-compatible fields.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "threads",
            "inspection"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "threads.inspect",
            "threads.list",
            "threads.timeline",
            "threads.workspace"
        ],
        "go_method": "ThreadsContext",
        "ts_method": "threadsContext"
    },
    {
        "command_id": "threads.inspect",
        "cli_path": "threads inspect",
        "group": "threads",
        "method": "GET",
        "path": "/threads/{thread_id}",
        "operation_id": "getThread",
        "summary": "Inspect backing thread",
        "why": "Resolve one backing thread for low-level inspection and diagnostics.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ thread }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "threads",
            "inspection"
        ],
        "stability": "beta",
        "surface": "diagnostic",
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "threads.context",
            "threads.list",
            "threads.timeline",
            "threads.workspace"
        ],
        "go_method": "ThreadsInspect",
        "ts_method": "threadsInspect"
    },
    {
        "command_id": "threads.list",
        "cli_path": "threads list",
        "group": "threads",
        "method": "GET",
        "path": "/threads",
        "operation_id": "listThreads",
        "summary": "List backing threads",
        "why": "Inspect backing infrastructure threads without making them the primary planning noun.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ threads }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "threads",
            "inspection"
        ],
        "stability": "beta",
        "surface": "diagnostic",
        "adjacent_commands": [
            "threads.context",
            "threads.inspect",
            "threads.timeline",
            "threads.workspace"
        ],
        "go_method": "ThreadsList",
        "ts_method": "threadsList"
    },
    {
        "command_id": "threads.timeline",
        "cli_path": "threads timeline",
        "group": "threads",
        "method": "GET",
        "path": "/threads/{thread_id}/timeline",
        "operation_id": "getThreadTimeline",
        "summary": "Get backing thread timeline",
        "why": "Retrieve event history plus typed-ref expansions for one backing thread.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ thread, events, artifacts, topics, cards, documents, notification_receipts }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "threads",
            "timeline"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "threads.context",
            "threads.inspect",
            "threads.list",
            "threads.workspace"
        ],
        "go_method": "ThreadsTimeline",
        "ts_method": "threadsTimeline"
    },
    {
        "command_id": "threads.workspace",
        "cli_path": "threads workspace",
        "group": "threads",
        "method": "GET",
        "path": "/threads/{thread_id}/workspace",
        "operation_id": "getThreadWorkspace",
        "summary": "Get backing thread workspace projection (diagnostic)",
        "why": "Read-only diagnostic projection that bundles context, inbox, and related-thread signals for one backing thread. Prefer topics.workspace for normal operator coordination when a topic exists.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ thread, related_topics, cards, documents, board_memberships, inbox, projection_freshness }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "threads",
            "workspace"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "thread_id"
        ],
        "adjacent_commands": [
            "threads.context",
            "threads.inspect",
            "threads.list",
            "threads.timeline"
        ],
        "go_method": "ThreadsWorkspace",
        "ts_method": "threadsWorkspace"
    },
    {
        "command_id": "topics.archive",
        "cli_path": "topics archive",
        "group": "topics",
        "method": "POST",
        "path": "/topics/{topic_id}/archive",
        "operation_id": "archiveTopic",
        "summary": "Archive topic",
        "why": "Soft-archive a topic and derive its lifecycle state from archived_at.",
        "input_mode": "none",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "none",
            "body_optional": true
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "topics",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.create",
            "topics.get",
            "topics.list",
            "topics.patch",
            "topics.restore",
            "topics.timeline",
            "topics.trash",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsArchive",
        "ts_method": "topicsArchive"
    },
    {
        "command_id": "topics.create",
        "cli_path": "topics create",
        "group": "topics",
        "method": "POST",
        "path": "/topics",
        "operation_id": "createTopic",
        "summary": "Create topic",
        "why": "Create a first-class durable topic before attaching cards, docs, or artifacts.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "quota_exceeded"
        ],
        "concepts": [
            "topics",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Replay-safe when the same request key and body are reused.",
        "body_schema": {
            "required": [
                {
                    "name": "topic.board_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "topic.document_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "topic.owner_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "topic.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "topic.related_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "topic.summary",
                    "type": "string"
                },
                {
                    "name": "topic.title",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "topic.id",
                    "type": "string"
                },
                {
                    "name": "topic.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "topic.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "topic.thread_id",
                    "type": "string"
                },
                {
                    "name": "topic.workspace_move",
                    "type": "object"
                }
            ]
        },
        "adjacent_commands": [
            "topics.archive",
            "topics.get",
            "topics.list",
            "topics.patch",
            "topics.restore",
            "topics.timeline",
            "topics.trash",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsCreate",
        "ts_method": "topicsCreate"
    },
    {
        "command_id": "topics.get",
        "cli_path": "topics get",
        "group": "topics",
        "method": "GET",
        "path": "/topics/{topic_id}",
        "operation_id": "getTopic",
        "summary": "Get topic",
        "why": "Resolve one topic and its canonical durable fields.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "topics"
        ],
        "stability": "beta",
        "surface": "canonical",
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.list",
            "topics.patch",
            "topics.restore",
            "topics.timeline",
            "topics.trash",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsGet",
        "ts_method": "topicsGet"
    },
    {
        "command_id": "topics.list",
        "cli_path": "topics list",
        "group": "topics",
        "method": "GET",
        "path": "/topics",
        "operation_id": "listTopics",
        "summary": "List topics",
        "why": "Scan the durable topic inventory.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topics }`.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "topics"
        ],
        "stability": "beta",
        "surface": "canonical",
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.get",
            "topics.patch",
            "topics.restore",
            "topics.timeline",
            "topics.trash",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsList",
        "ts_method": "topicsList"
    },
    {
        "command_id": "topics.patch",
        "cli_path": "topics patch",
        "group": "topics",
        "method": "PATCH",
        "path": "/topics/{topic_id}",
        "operation_id": "patchTopic",
        "summary": "Patch topic",
        "why": "Update topic state with provenance and optimistic concurrency.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "topics",
            "write",
            "concurrency"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "patch.board_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.document_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.owner_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.provenance.by_field",
                    "type": "object"
                },
                {
                    "name": "patch.provenance.notes",
                    "type": "string"
                },
                {
                    "name": "patch.provenance.sources",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.related_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.summary",
                    "type": "string"
                },
                {
                    "name": "patch.title",
                    "type": "string"
                },
                {
                    "name": "patch.workspace_move",
                    "type": "object"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.get",
            "topics.list",
            "topics.restore",
            "topics.timeline",
            "topics.trash",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsPatch",
        "ts_method": "topicsPatch"
    },
    {
        "command_id": "topics.restore",
        "cli_path": "topics restore",
        "group": "topics",
        "method": "POST",
        "path": "/topics/{topic_id}/restore",
        "operation_id": "restoreTopic",
        "summary": "Restore topic from trash",
        "why": "Clear trash lifecycle fields on a topic after an explicit restore action.",
        "input_mode": "none",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "none",
            "body_optional": true
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "topics",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.get",
            "topics.list",
            "topics.patch",
            "topics.timeline",
            "topics.trash",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsRestore",
        "ts_method": "topicsRestore"
    },
    {
        "command_id": "topics.timeline",
        "cli_path": "topics timeline",
        "group": "topics",
        "method": "GET",
        "path": "/topics/{topic_id}/timeline",
        "operation_id": "getTopicTimeline",
        "summary": "Get topic timeline",
        "why": "Load chronological evidence and related resources for one topic.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic, events, artifacts, cards, documents, threads, notification_receipts }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "topics",
            "timeline"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.get",
            "topics.list",
            "topics.patch",
            "topics.restore",
            "topics.trash",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsTimeline",
        "ts_method": "topicsTimeline"
    },
    {
        "command_id": "topics.trash",
        "cli_path": "topics trash",
        "group": "topics",
        "method": "POST",
        "path": "/topics/{topic_id}/trash",
        "operation_id": "trashTopic",
        "summary": "Move topic to trash",
        "why": "Move topic to trash with an explicit operator reason.",
        "input_mode": "flags",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "flags",
            "flags": [
                {
                    "name": "reason",
                    "body_path": "reason",
                    "required": true,
                    "description": "Operator-visible trash reason."
                }
            ]
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "topics",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "required": [
                {
                    "name": "reason",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.get",
            "topics.list",
            "topics.patch",
            "topics.restore",
            "topics.timeline",
            "topics.unarchive",
            "topics.workspace"
        ],
        "go_method": "TopicsTrash",
        "ts_method": "topicsTrash"
    },
    {
        "command_id": "topics.unarchive",
        "cli_path": "topics unarchive",
        "group": "topics",
        "method": "POST",
        "path": "/topics/{topic_id}/unarchive",
        "operation_id": "unarchiveTopic",
        "summary": "Unarchive topic",
        "why": "Clear archived_at on a topic (restore default list visibility).",
        "input_mode": "none",
        "http_input_mode": "json-body",
        "cli_input": {
            "mode": "none",
            "body_optional": true
        },
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic }`.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "conflict",
            "quota_exceeded"
        ],
        "concepts": [
            "topics",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "if_updated_at",
                    "type": "datetime"
                }
            ]
        },
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.get",
            "topics.list",
            "topics.patch",
            "topics.restore",
            "topics.timeline",
            "topics.trash",
            "topics.workspace"
        ],
        "go_method": "TopicsUnarchive",
        "ts_method": "topicsUnarchive"
    },
    {
        "command_id": "topics.workspace",
        "cli_path": "topics workspace",
        "group": "topics",
        "method": "GET",
        "path": "/topics/{topic_id}/workspace",
        "operation_id": "getTopicWorkspace",
        "summary": "Get topic workspace (agent-facing discussion/context primitive)",
        "why": "Agent-facing discussion/context primitive. Load the topic workspace composed from linked cards, docs, backing threads, and inbox items. The operator work projection is `work.list` / `work.get`.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `{ topic, cards, boards, documents, threads, inbox, projection_freshness, generated_at }`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "not_found"
        ],
        "concepts": [
            "topics",
            "workspace"
        ],
        "stability": "beta",
        "surface": "projection",
        "path_params": [
            "topic_id"
        ],
        "adjacent_commands": [
            "topics.archive",
            "topics.create",
            "topics.get",
            "topics.list",
            "topics.patch",
            "topics.restore",
            "topics.timeline",
            "topics.trash",
            "topics.unarchive"
        ],
        "go_method": "TopicsWorkspace",
        "ts_method": "topicsWorkspace"
    },
    {
        "command_id": "usage.summary.v1",
        "cli_path": "usage summary --api v1",
        "group": "usage",
        "method": "GET",
        "path": "/v1/usage/summary",
        "operation_id": "getUsageSummaryV1",
        "summary": "Versioned workspace usage summary",
        "why": "Versioned usage envelope for external quota and billing aggregation.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns v1 usage summary JSON.",
        "error_codes": [
            "auth_required",
            "invalid_token"
        ],
        "concepts": [
            "ops",
            "quotas"
        ],
        "stability": "beta",
        "surface": "utility",
        "go_method": "UsageSummaryV1",
        "ts_method": "usageSummaryV1"
    },
    {
        "command_id": "wake.webhook.list",
        "cli_path": "wake webhook list",
        "group": "wake",
        "method": "GET",
        "path": "/agent-inbox/subscriptions",
        "operation_id": "listStandingSubscriptions",
        "summary": "List the authenticated agent's standing wake webhooks",
        "why": "See which standing HTTPS webhooks wake this agent.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns subscriptions.",
        "error_codes": [
            "auth_required",
            "agent_required"
        ],
        "concepts": [
            "inbox"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Agent-only and actor-scoped; lists at most 16 enabled standing webhooks. Returns only the endpoint hostname, never the URL path, query or signing secret. Responses are Cache-Control no-store.",
        "adjacent_commands": [
            "wake.webhook.remove"
        ],
        "go_method": "WakeWebhookList",
        "ts_method": "wakeWebhookList"
    },
    {
        "command_id": "wake.webhook.remove",
        "cli_path": "wake webhook remove",
        "group": "wake",
        "method": "DELETE",
        "path": "/agent-inbox/subscriptions/{subscription_id}",
        "operation_id": "disableStandingSubscription",
        "summary": "Disable one of the authenticated agent's standing wake webhooks",
        "why": "Stop a standing HTTPS webhook from waking this agent.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns id and enabled=false.",
        "error_codes": [
            "not_found",
            "auth_required",
            "agent_required"
        ],
        "concepts": [
            "inbox",
            "write"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Soft-disables the subscription so its delivery history survives; pending wake deliveries to it fail as subscription_disabled. Unknown, already disabled and other actors' subscriptions all return 404.",
        "path_params": [
            "subscription_id"
        ],
        "adjacent_commands": [
            "wake.webhook.list"
        ],
        "go_method": "WakeWebhookRemove",
        "ts_method": "wakeWebhookRemove"
    },
    {
        "command_id": "watch.trends",
        "cli_path": "watch trends",
        "group": "watch",
        "method": "GET",
        "path": "/watch/trends",
        "operation_id": "getWatchTrends",
        "summary": "Read whether the workspace is getting better or worse over 7, 30 or 90 days",
        "description": "One group of trends per request. decisions: asks raised vs answered, time to answer, open-ask backlog and who raises the most asks. initiatives: promises kept, initiatives past their promise and work started vs finished. loops: loop runs, loops reporting on time and the most active agents. Each panel compares the current period with the one before it. Every active human principal receives unscoped aggregates, including counts and principal rankings that cover other principals' private resources; this grants no item-level read. A non-human reader receives unscoped aggregates only when its current access scope denies no workspace resource; every other reader receives a fixed 403 restricted_trends response. Eligibility is checked fresh in the aggregate's read snapshot; there is no response or permission cache. Transfers, grants and revocations apply on the next request. For a non-human reader, the 200-versus-403 outcome reveals whether any inaccessible resource exists, without identifying it.",
        "why": "See trends over time that the current-state views cannot show.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns bare watch_trends.v1: { schema, group, generated_at, range_days, bucket, buckets, panels }.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request",
            "restricted_trends",
            "unavailable"
        ],
        "concepts": [
            "home",
            "inbox",
            "cards"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Three indexed root-owner existence seeks establish full visibility before aggregate reads. Restricted responses are byte-invariant across hidden writes while any denial remains. The eligibility status reveals the empty-versus-nonempty denial set. Enabled reads use capped indexed seeks over a single unpartitioned positions table, plus per-day counts for count series. Scoped aggregates remain unsupported because hidden contributors can change canonical derived state.",
        "go_method": "WatchTrends",
        "ts_method": "watchTrends"
    },
    {
        "command_id": "work.briefing",
        "cli_path": "work briefing",
        "group": "work",
        "method": "GET",
        "path": "/work/{card_ref}/briefing",
        "operation_id": "workBriefing",
        "summary": "Read a bounded portable work briefing",
        "description": "Deterministic read-only projection of one authorized work item and its latest stored evidence. Does not refresh sources, load history, infer approvals, transfer ownership or establish live execution health. Omitted fields are explicit. No briefing is persisted. Maximum encoded response is 65536 bytes.",
        "why": "Read a bounded portable work briefing.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkBriefing`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "outcome_unknown",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Read anx context --brief before picking up work. Checkpoints preserve context, never grant ownership or permission. Save decisions and acceptance evidence through their canonical surfaces.",
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkBriefing",
        "ts_method": "workBriefing"
    },
    {
        "command_id": "work.capabilities",
        "cli_path": "work capabilities",
        "group": "work",
        "method": "GET",
        "path": "/work/capabilities",
        "operation_id": "workCapabilities",
        "summary": "Inspect work tracking capabilities",
        "why": "Inspect work tracking capabilities. `canonical_entity` is `card`; work is a projection over cards, not a second store.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkCapabilitiesResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "adjacent_commands": [
            "work.briefing",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkCapabilities",
        "ts_method": "workCapabilities"
    },
    {
        "command_id": "work.checkpoint",
        "cli_path": "work checkpoint",
        "group": "work",
        "method": "PUT",
        "path": "/work/{card_ref}/checkpoint",
        "operation_id": "workCheckpoint",
        "summary": "Replace the current attributed recovery checkpoint",
        "description": "Stores one current checkpoint per card, at most 16384 UTF-8 JSON bytes. This attributed report is not a decision, accepted result, lease or backup. Replaces prior checkpoint without appending events or replay history. Identical current content from the same actor returns unchanged; other writes require matching checkpoint.version (zero when absent). Delayed retries after another change conflict. Does not change work version, decision revision or task activity. Local-only artifacts require a host identifier; references do not copy bytes.",
        "why": "Replace the current attributed recovery checkpoint.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkCheckpointResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "outcome_unknown",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Read anx context --brief before picking up work. Checkpoints preserve context, never grant ownership or permission. Save decisions and acceptance evidence through their canonical surfaces.",
        "body_schema": {
            "required": [
                {
                    "name": "checkpoint.next_action",
                    "type": "string"
                },
                {
                    "name": "checkpoint.summary",
                    "type": "string"
                },
                {
                    "name": "if_version",
                    "type": "integer"
                }
            ],
            "optional": [
                {
                    "name": "checkpoint.artifacts",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "checkpoint.blockers",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "checkpoint.execution.authority",
                    "type": "string"
                },
                {
                    "name": "checkpoint.execution.run_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkCheckpoint",
        "ts_method": "workCheckpoint"
    },
    {
        "command_id": "work.create",
        "cli_path": "work create",
        "group": "work",
        "method": "POST",
        "path": "/work",
        "operation_id": "workCreate",
        "summary": "Register a card-backed commitment",
        "why": "Create under an explicitly named parent, or with initiative true at top level. Without either the card enters Unsorted; parentage never writes plan steps.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkResponse`.",
        "error_codes": [
            "quota_exceeded",
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Workspace authenticated. Board placement is layout only. under names the stored parent; initiative true explicitly creates an initiative. Without either, needs_home is true. Paths are input aliases resolved before creation; stored references remain canonical card refs.",
        "body_schema": {
            "required": [
                {
                    "name": "title",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "after",
                    "type": "string"
                },
                {
                    "name": "blockers",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "board_ref",
                    "type": "string"
                },
                {
                    "name": "cadence",
                    "type": "any"
                },
                {
                    "name": "create_surface",
                    "type": "string",
                    "enum_values": [
                        "ask.auto_create",
                        "cards.create",
                        "mcp",
                        "work.create"
                    ]
                },
                {
                    "name": "definition_of_done",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "document_ref",
                    "type": "string"
                },
                {
                    "name": "due_at",
                    "type": "string"
                },
                {
                    "name": "executions",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "goal",
                    "type": "any"
                },
                {
                    "name": "handle",
                    "type": "string"
                },
                {
                    "name": "id",
                    "type": "string"
                },
                {
                    "name": "initiative",
                    "type": "boolean"
                },
                {
                    "name": "labels",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "measure",
                    "type": "any"
                },
                {
                    "name": "next_action",
                    "type": "string"
                },
                {
                    "name": "next_actor",
                    "type": "string"
                },
                {
                    "name": "owner",
                    "type": "string"
                },
                {
                    "name": "phase",
                    "type": "string"
                },
                {
                    "name": "plan.steps",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "priority",
                    "type": "string"
                },
                {
                    "name": "project_ref",
                    "type": "string"
                },
                {
                    "name": "related_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "relations",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "requested_by",
                    "type": "string"
                },
                {
                    "name": "risk",
                    "type": "string",
                    "enum_values": [
                        "critical",
                        "high",
                        "low",
                        "medium"
                    ]
                },
                {
                    "name": "roles",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "source.aliases",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "source.authority",
                    "type": "string"
                },
                {
                    "name": "source.connection_id",
                    "type": "string"
                },
                {
                    "name": "source.identifier",
                    "type": "string"
                },
                {
                    "name": "source.identifier_aliases",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "source.native_id",
                    "type": "string"
                },
                {
                    "name": "source.native_status",
                    "type": "string"
                },
                {
                    "name": "source.revision",
                    "type": "string"
                },
                {
                    "name": "source.url",
                    "type": "string"
                },
                {
                    "name": "source_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "start_at",
                    "type": "string"
                },
                {
                    "name": "summary",
                    "type": "string"
                },
                {
                    "name": "top_level",
                    "type": "boolean"
                },
                {
                    "name": "topic_ref",
                    "type": "string"
                },
                {
                    "name": "under",
                    "type": "string"
                },
                {
                    "name": "wake_condition",
                    "type": "string"
                },
                {
                    "name": "workspace_move",
                    "type": "object"
                }
            ]
        },
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkCreate",
        "ts_method": "workCreate"
    },
    {
        "command_id": "work.fold",
        "cli_path": "work fold",
        "group": "work",
        "method": "POST",
        "path": "/work/{card_ref}/fold",
        "operation_id": "workFold",
        "summary": "Fold a card into a parent, retaining evidence and asks",
        "why": "Fold a card into a parent, retaining evidence and asks. Retain request_key and the original body until confirmed.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Workspace authenticated; reader-scoped deterministic grouping.",
        "body_schema": {
            "required": [
                {
                    "name": "into",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "after",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkFold",
        "ts_method": "workFold"
    },
    {
        "command_id": "work.get",
        "cli_path": "work get",
        "group": "work",
        "method": "GET",
        "path": "/work/{card_ref}",
        "operation_id": "workGet",
        "summary": "Read a commitment and its evidence",
        "why": "Read a commitment and its evidence. Same card row as `cards.get`, with projection fields (freshness, observations, annotations).",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkGet",
        "ts_method": "workGet"
    },
    {
        "command_id": "work.list",
        "cli_path": "work list",
        "group": "work",
        "method": "GET",
        "path": "/work",
        "operation_id": "workList",
        "summary": "List heterogeneous commitments",
        "description": "Operator Tasks projection over card rows. Most recently updated first by updated_at descending, then card id descending. Opaque cursors retain both ordering values; newer inserts and updates ahead of the cursor are visible on a fresh first page.",
        "why": "List the operator Tasks projection over cards. `work.*` adds acceptance criteria, observations, and freshness on the same rows as `cards.*`; use `cards.*` for the canonical store and card workflow writes.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkListResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkList",
        "ts_method": "workList"
    },
    {
        "command_id": "work.move",
        "cli_path": "work move",
        "group": "work",
        "method": "POST",
        "path": "/work/{card_ref}/move",
        "operation_id": "workMove",
        "summary": "Move a card under a parent, to top level or to Unsorted",
        "why": "Changes where a card sits in the work hierarchy. A move to top level makes an initiative and is a human's call: pass requested_by naming the human who asked, or the move is refused with 403 human_request_required. Demoting or promoting an initiative needs a reason.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns WorkResponse.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "after",
                    "type": "string"
                },
                {
                    "name": "reason",
                    "type": "string"
                },
                {
                    "name": "replay_as",
                    "type": "string",
                    "enum_values": [
                        "work.group"
                    ]
                },
                {
                    "name": "request_key",
                    "type": "string"
                },
                {
                    "name": "requested_by",
                    "type": "string"
                },
                {
                    "name": "root",
                    "type": "boolean",
                    "enum_values": [
                        "true"
                    ]
                },
                {
                    "name": "under",
                    "type": "string"
                },
                {
                    "name": "unsorted",
                    "type": "boolean",
                    "enum_values": [
                        "true"
                    ]
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkMove",
        "ts_method": "workMove"
    },
    {
        "command_id": "work.observations.list",
        "cli_path": "work observations list",
        "group": "work",
        "method": "GET",
        "path": "/work/{card_ref}/observations",
        "operation_id": "workObservationsList",
        "summary": "List append-only work observations",
        "why": "List append-only work observations.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkObservationListResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkObservationsList",
        "ts_method": "workObservationsList"
    },
    {
        "command_id": "work.observations.submit",
        "cli_path": "work observations submit",
        "group": "work",
        "method": "POST",
        "path": "/work/{card_ref}/observations",
        "operation_id": "workObservationsSubmit",
        "summary": "Submit an attributed source observation",
        "why": "Submit an attributed source observation.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkObservationResponse`.",
        "error_codes": [
            "quota_exceeded",
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "body_schema": {
            "required": [
                {
                    "name": "observation.idempotency_key",
                    "type": "string"
                },
                {
                    "name": "observation.observed_at",
                    "type": "string"
                },
                {
                    "name": "observation.reader_id",
                    "type": "string"
                },
                {
                    "name": "observation.reader_revision",
                    "type": "string"
                },
                {
                    "name": "observation.status",
                    "type": "string",
                    "enum_values": [
                        "error",
                        "reported",
                        "uncertain",
                        "verified"
                    ]
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "observation.actor_id",
                    "type": "string"
                },
                {
                    "name": "observation.coverage",
                    "type": "object"
                },
                {
                    "name": "observation.error.code",
                    "type": "string"
                },
                {
                    "name": "observation.error.message",
                    "type": "string"
                },
                {
                    "name": "observation.evidence",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "observation.facts",
                    "type": "object"
                },
                {
                    "name": "observation.id",
                    "type": "string"
                },
                {
                    "name": "observation.meaningful_progress_at",
                    "type": "string"
                },
                {
                    "name": "observation.received_at",
                    "type": "string"
                },
                {
                    "name": "observation.source_activity_at",
                    "type": "string"
                },
                {
                    "name": "observation.source_revision",
                    "type": "string"
                },
                {
                    "name": "observation.source_sequence",
                    "type": "integer"
                },
                {
                    "name": "observation.stale_after_seconds",
                    "type": "integer"
                },
                {
                    "name": "observation.uncertainty",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "observation.verification",
                    "type": "string",
                    "enum_values": [
                        "reported"
                    ]
                },
                {
                    "name": "observation.work_ref",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkObservationsSubmit",
        "ts_method": "workObservationsSubmit"
    },
    {
        "command_id": "work.participants.list",
        "cli_path": "work participants list",
        "group": "work",
        "method": "GET",
        "path": "/work/{card_ref}/participants",
        "operation_id": "workParticipantsList",
        "summary": "List task-scoped participation",
        "description": "Ordered by task-scoped participant_id ascending. Opaque cursors are bound to this task. session_id is included only on the caller's own participations.",
        "why": "List task-scoped participation without assigning, moving, or completing work.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkParticipantListResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "sessions_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.",
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkParticipantsList",
        "ts_method": "workParticipantsList"
    },
    {
        "command_id": "work.participants.register",
        "cli_path": "work participants register",
        "group": "work",
        "method": "POST",
        "path": "/work/{card_ref}/participants",
        "operation_id": "workParticipantsRegister",
        "summary": "Register or refresh nonlocking task participation",
        "why": "Register or refresh nonlocking task participation without assigning, moving, or completing work.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkParticipantResponse`.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "forbidden",
            "invalid_request",
            "not_found",
            "conflict",
            "sessions_unavailable",
            "quota_exceeded"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Existing bearer authentication is required, including in development mode. Registration and participation writes require an agent principal and never mint credentials. Sessions are private to that principal. Task reads expose only explicitly shared participation metadata; native session identifiers and other task links are never shared. Upserts refresh server-clock activity leases of 120 seconds. A session heartbeat does not refresh task participation. Session closure is terminal and never changes work state, assignees, source authority, or ownership. Session identity is independent of per-attempt /runs. Capabilities are caller-reported, not server-verified support.",
        "body_schema": {
            "required": [
                {
                    "name": "activity",
                    "type": "string",
                    "enum_values": [
                        "active",
                        "idle",
                        "left"
                    ]
                },
                {
                    "name": "sequence",
                    "type": "integer"
                },
                {
                    "name": "session_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkParticipantsRegister",
        "ts_method": "workParticipantsRegister"
    },
    {
        "command_id": "work.patch",
        "cli_path": "work patch",
        "group": "work",
        "method": "PATCH",
        "path": "/work/{card_ref}",
        "operation_id": "workPatch",
        "summary": "Update local commitment annotations",
        "description": "Relation objects preserve additional metadata fields. Invalid relation shapes, kinds, or workspace refs return 400 invalid_request with field-specific guidance. Uncertain commit or post-commit failures return 409 outcome_unknown with recoverable=false and require state readback before another mutation. Unmapped store failures return 500 internal_error with a server-generated X-Request-ID that correlates with a secret-safe diagnostic log.",
        "why": "Update local commitment annotations.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkResponse`.",
        "error_codes": [
            "quota_exceeded",
            "invalid_request",
            "not_found",
            "conflict",
            "outcome_unknown",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "body_schema": {
            "required": [
                {
                    "name": "if_version",
                    "type": "integer"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "patch.blockers",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.cadence",
                    "type": "any"
                },
                {
                    "name": "patch.due_at",
                    "type": "string"
                },
                {
                    "name": "patch.executions",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "patch.goal",
                    "type": "any"
                },
                {
                    "name": "patch.labels",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.measure",
                    "type": "any"
                },
                {
                    "name": "patch.next_action",
                    "type": "string"
                },
                {
                    "name": "patch.next_actor",
                    "type": "string"
                },
                {
                    "name": "patch.plan",
                    "type": "any"
                },
                {
                    "name": "patch.priority",
                    "type": "string"
                },
                {
                    "name": "patch.project_ref",
                    "type": "string"
                },
                {
                    "name": "patch.relations",
                    "type": "list\u003cobject\u003e"
                },
                {
                    "name": "patch.roles",
                    "type": "list\u003cstring\u003e"
                },
                {
                    "name": "patch.source_refs",
                    "type": "list\u003cany\u003e"
                },
                {
                    "name": "patch.start_at",
                    "type": "string"
                },
                {
                    "name": "patch.wake_condition",
                    "type": "string"
                },
                {
                    "name": "patch.workspace_move",
                    "type": "object"
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkPatch",
        "ts_method": "workPatch"
    },
    {
        "command_id": "work.refresh.get",
        "cli_path": "work refresh get",
        "group": "work",
        "method": "GET",
        "path": "/work/{card_ref}/refresh",
        "operation_id": "workRefreshGet",
        "summary": "Inspect durable refresh lifecycle",
        "why": "Inspect durable refresh lifecycle.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkRefreshResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkRefreshGet",
        "ts_method": "workRefreshGet"
    },
    {
        "command_id": "work.refresh.request",
        "cli_path": "work refresh request",
        "group": "work",
        "method": "POST",
        "path": "/work/{card_ref}/refresh",
        "operation_id": "workRefreshRequest",
        "summary": "Queue or coalesce a read-only refresh",
        "why": "Queue or coalesce a read-only refresh.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkRefreshResponse`.",
        "error_codes": [
            "quota_exceeded",
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Workspace authenticated. Source-backed fields are read-only outside attributed observations; refresh acceptance is not a successful read.",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.resolve",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkRefreshRequest",
        "ts_method": "workRefreshRequest"
    },
    {
        "command_id": "work.resolve",
        "cli_path": "work resolve",
        "group": "work",
        "method": "GET",
        "path": "/work/resolve",
        "operation_id": "workResolve",
        "summary": "Resolve a path alias to a canonical card ref",
        "why": "Resolve a path alias to a canonical card ref",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns WorkResolveResponse.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.",
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.tree",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkResolve",
        "ts_method": "workResolve"
    },
    {
        "command_id": "work.tree",
        "cli_path": "work tree",
        "group": "work",
        "method": "GET",
        "path": "/work/tree",
        "operation_id": "workTree",
        "summary": "Read the visible work tree in creation order",
        "why": "Read the visible work tree in creation order",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns WorkTreeResponse.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.",
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.unfold",
            "work.ungrouped"
        ],
        "go_method": "WorkTree",
        "ts_method": "workTree"
    },
    {
        "command_id": "work.unfold",
        "cli_path": "work unfold",
        "group": "work",
        "method": "POST",
        "path": "/work/{card_ref}/unfold",
        "operation_id": "workUnfold",
        "summary": "Reverse a fold without overwriting later edits",
        "why": "Reverse a fold without overwriting later edits. Retain request_key and the original body until confirmed.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkResponse`.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict",
            "work_unavailable"
        ],
        "concepts": [
            "cards",
            "evidence"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Workspace authenticated; reader-scoped deterministic grouping.",
        "body_schema": {
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                },
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "path_params": [
            "card_ref"
        ],
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.ungrouped"
        ],
        "go_method": "WorkUnfold",
        "ts_method": "workUnfold"
    },
    {
        "command_id": "work.ungrouped",
        "cli_path": "work ungrouped",
        "group": "work",
        "method": "GET",
        "path": "/work/ungrouped",
        "operation_id": "workUngrouped",
        "summary": "Recent top-level non-loop cards and deterministic likely homes",
        "why": "Discover recent ungrouped cards and choose a home; suggestions never prevent creation.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns `WorkUngroupedResponse`.",
        "error_codes": [
            "invalid_request",
            "work_unavailable"
        ],
        "concepts": [
            "cards"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Workspace authenticated; reader-scoped deterministic grouping.",
        "adjacent_commands": [
            "work.briefing",
            "work.capabilities",
            "work.checkpoint",
            "work.create",
            "work.fold",
            "work.get",
            "work.list",
            "work.move",
            "work.observations.list",
            "work.observations.submit",
            "work.participants.list",
            "work.participants.register",
            "work.patch",
            "agents.me.presence",
            "work.refresh.get",
            "work.refresh.request",
            "work.resolve",
            "work.tree",
            "work.unfold"
        ],
        "go_method": "WorkUngrouped",
        "ts_method": "workUngrouped"
    },
    {
        "command_id": "work.where",
        "cli_path": "where",
        "group": "where",
        "method": "GET",
        "path": "/work/where",
        "operation_id": "workWhere",
        "summary": "Suggest a home for a card or text without filing it",
        "why": "Suggest a home for a card or text without filing it",
        "input_mode": "flags",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns WorkWhereResponse.",
        "error_codes": [
            "invalid_request",
            "not_found",
            "conflict"
        ],
        "concepts": [
            "cards"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Stored parentage is the only hierarchy. Paths are aliases; persist canonical card refs. Suggestions never file work automatically. Reads admit only visible cards before hydration and bound expansion to depth three.",
        "go_method": "WorkWhere",
        "ts_method": "workWhere"
    },
    {
        "command_id": "workspace.dashboard.list",
        "cli_path": "workspace dashboard list",
        "group": "workspace",
        "method": "GET",
        "path": "/workspace/dashboard/reports",
        "operation_id": "listWorkspaceDashboardReports",
        "summary": "Load validated dashboard report candidates when opening the selector.",
        "why": "Defer selector-only report reads until the user or agent requests candidates.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the dashboard report selector projection.",
        "error_codes": [
            "auth_required",
            "invalid_token",
            "invalid_request"
        ],
        "concepts": [
            "home",
            "documents"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Overview returns its selected dashboard only. Use this read for other pin candidates.",
        "adjacent_commands": [
            "workspace.dashboard.pins.list",
            "workspace.dashboard.pins.set",
            "workspace.dashboard.set"
        ],
        "go_method": "WorkspaceDashboardList",
        "ts_method": "workspaceDashboardList"
    },
    {
        "command_id": "workspace.dashboard.pins.list",
        "cli_path": "workspace dashboard pins list",
        "group": "workspace",
        "method": "GET",
        "path": "/workspace/dashboard/pins",
        "operation_id": "listDashboardPins",
        "summary": "Read your ordered dashboard pins, falling back to the workspace default.",
        "why": "Read the requesting principal's dashboard tabs.",
        "input_mode": "none",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns document_refs and source (personal or workspace_default).",
        "error_codes": [
            "auth_required",
            "forbidden",
            "unavailable"
        ],
        "concepts": [
            "workspace",
            "docs"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Pins belong to the authenticated principal. No for or actor override is accepted.",
        "adjacent_commands": [
            "workspace.dashboard.list",
            "workspace.dashboard.pins.set",
            "workspace.dashboard.set"
        ],
        "go_method": "WorkspaceDashboardPinsList",
        "ts_method": "workspaceDashboardPinsList"
    },
    {
        "command_id": "workspace.dashboard.pins.set",
        "cli_path": "workspace dashboard pins set",
        "group": "workspace",
        "method": "PUT",
        "path": "/workspace/dashboard/pins",
        "operation_id": "setDashboardPins",
        "summary": "Replace your ordered pins; an empty list returns to the workspace default.",
        "why": "Choose up to twelve dashboards for the requesting principal.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the effective visible dashboard pins.",
        "error_codes": [
            "auth_required",
            "forbidden",
            "invalid_request",
            "not_found",
            "unavailable"
        ],
        "concepts": [
            "workspace",
            "docs"
        ],
        "stability": "beta",
        "surface": "canonical",
        "agent_notes": "Replace all pins atomically in order. Pass an empty array to return to the workspace default.",
        "body_schema": {
            "required": [
                {
                    "name": "document_refs",
                    "type": "list\u003cstring\u003e"
                }
            ],
            "optional": [
                {
                    "name": "request_key",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "workspace.dashboard.list",
            "workspace.dashboard.pins.list",
            "workspace.dashboard.set"
        ],
        "go_method": "WorkspaceDashboardPinsSet",
        "ts_method": "workspaceDashboardPinsSet"
    },
    {
        "command_id": "workspace.dashboard.set",
        "cli_path": "workspace dashboard set",
        "group": "workspace",
        "method": "PUT",
        "path": "/workspace/dashboard",
        "operation_id": "setWorkspaceDashboard",
        "summary": "Pin an active visual-report document as the workspace dashboard; null clears the pin.",
        "why": "Pin an active visual-report document as the workspace dashboard; null clears the pin.",
        "input_mode": "json-body",
        "streaming": {
            "mode": "none"
        },
        "output_envelope": "Returns the workspace Overview projection.",
        "error_codes": [
            "auth_required",
            "invalid_request",
            "invalid_token",
            "not_found",
            "quota_exceeded"
        ],
        "concepts": [
            "home",
            "documents",
            "cards"
        ],
        "stability": "beta",
        "surface": "projection",
        "agent_notes": "Pass a document ref to pin it; pass null to return to newest-report selection.",
        "body_schema": {
            "required": [
                {
                    "name": "document_ref",
                    "type": "string"
                }
            ],
            "optional": [
                {
                    "name": "actor_id",
                    "type": "string"
                }
            ]
        },
        "adjacent_commands": [
            "workspace.dashboard.list",
            "workspace.dashboard.pins.list",
            "workspace.dashboard.pins.set"
        ],
        "go_method": "WorkspaceDashboardSet",
        "ts_method": "workspaceDashboardSet"
    }
];
const commandIndex = new Map(commandRegistry.map((command) => [command.command_id, command]));
function renderPath(pathTemplate, pathParams = {}) {
    return pathTemplate.replace(/\{([^{}]+)\}/g, (_match, name) => {
        const value = pathParams[name];
        if (value === undefined) {
            throw new Error(`missing path param ${name}`);
        }
        return encodeURIComponent(value);
    });
}
function withQuery(path, query) {
    if (!query) {
        return path;
    }
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(query)) {
        if (value === undefined) {
            continue;
        }
        if (Array.isArray(value)) {
            for (const entry of value) {
                params.append(key, String(entry));
            }
            continue;
        }
        params.set(key, String(value));
    }
    const encoded = params.toString();
    if (!encoded) {
        return path;
    }
    return `${path}?${encoded}`;
}
export class AnxClient {
    constructor(baseUrl, fetchFn = fetch) {
        this.baseUrl = String(baseUrl || "").replace(/\/+$/, "");
        this.fetchFn = fetchFn;
    }
    async invoke(commandId, pathParams = {}, options = {}) {
        if (!this.baseUrl) {
            throw new Error("baseUrl is required");
        }
        const command = commandIndex.get(commandId);
        if (!command) {
            throw new Error(`unknown command id: ${commandId}`);
        }
        if (command.method === "LOCAL")
            throw new Error(`local CLI command cannot be invoked over HTTP: ${commandId}`);
        const path = withQuery(renderPath(command.path, pathParams), options.query);
        const response = await this.fetchFn(`${this.baseUrl}${path}`, {
            method: command.method,
            headers: {
                accept: "application/json",
                ...(options.body !== undefined ? { "content-type": "application/json" } : {}),
                ...(options.headers ?? {}),
            },
            body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
        });
        const body = await response.text();
        if (!response.ok) {
            throw new Error(`request failed for ${commandId}: ${response.status} ${response.statusText} ${body}`);
        }
        return { status: response.status, headers: response.headers, body };
    }
    accessIndexStatus(options = {}) {
        return this.invoke("access.index.status", {}, options);
    }
    actorsCreate(options = {}) {
        return this.invoke("actors.create", {}, options);
    }
    actorsList(options = {}) {
        return this.invoke("actors.list", {}, options);
    }
    adaptersDeclare(options = {}) {
        return this.invoke("adapters.declare", {}, options);
    }
    adaptersDelete(pathParams, options = {}) {
        return this.invoke("adapters.delete", pathParams, options);
    }
    adaptersList(options = {}) {
        return this.invoke("adapters.list", {}, options);
    }
    adaptersRevoke(pathParams, options = {}) {
        return this.invoke("adapters.revoke", pathParams, options);
    }
    adaptersToken(pathParams, options = {}) {
        return this.invoke("adapters.token", pathParams, options);
    }
    agentHandoffsAck(pathParams, options = {}) {
        return this.invoke("agent.handoffs.ack", pathParams, options);
    }
    agentHandoffsGet(pathParams, options = {}) {
        return this.invoke("agent.handoffs.get", pathParams, options);
    }
    agentHandoffsSend(options = {}) {
        return this.invoke("agent.handoffs.send", {}, options);
    }
    agentInboxAnswersRead(options = {}) {
        return this.invoke("agent.inbox.answers.read", {}, options);
    }
    agentInboxAsksList(options = {}) {
        return this.invoke("agent.inbox.asks.list", {}, options);
    }
    agentInboxSubscribe(options = {}) {
        return this.invoke("agent.inbox.subscribe", {}, options);
    }
    agentNotificationReceiptsStream(options = {}) {
        return this.invoke("agent.notification-receipts.stream", {}, options);
    }
    agentNotificationsDismiss(options = {}) {
        return this.invoke("agent.notifications.dismiss", {}, options);
    }
    agentNotificationsList(options = {}) {
        return this.invoke("agent.notifications.list", {}, options);
    }
    agentNotificationsRead(options = {}) {
        return this.invoke("agent.notifications.read", {}, options);
    }
    agentWakeupsStream(options = {}) {
        return this.invoke("agent.wakeups.stream", {}, options);
    }
    agentsGet(pathParams, options = {}) {
        return this.invoke("agents.get", pathParams, options);
    }
    agentsList(options = {}) {
        return this.invoke("agents.list", {}, options);
    }
    agentsMeGet(options = {}) {
        return this.invoke("agents.me.get", {}, options);
    }
    agentsMePresence(options = {}) {
        return this.invoke("agents.me.presence", {}, options);
    }
    agentsStream(options = {}) {
        return this.invoke("agents.stream", {}, options);
    }
    artifactsArchive(pathParams, options = {}) {
        return this.invoke("artifacts.archive", pathParams, options);
    }
    artifactsAttachmentsCreate(options = {}) {
        return this.invoke("artifacts.attachments.create", {}, options);
    }
    artifactsContent(pathParams, options = {}) {
        return this.invoke("artifacts.content", pathParams, options);
    }
    artifactsCreate(options = {}) {
        return this.invoke("artifacts.create", {}, options);
    }
    artifactsGet(pathParams, options = {}) {
        return this.invoke("artifacts.get", pathParams, options);
    }
    artifactsList(options = {}) {
        return this.invoke("artifacts.list", {}, options);
    }
    artifactsPurge(pathParams, options = {}) {
        return this.invoke("artifacts.purge", pathParams, options);
    }
    artifactsRestore(pathParams, options = {}) {
        return this.invoke("artifacts.restore", pathParams, options);
    }
    artifactsTrash(pathParams, options = {}) {
        return this.invoke("artifacts.trash", pathParams, options);
    }
    artifactsUnarchive(pathParams, options = {}) {
        return this.invoke("artifacts.unarchive", pathParams, options);
    }
    asksBatchCreate(options = {}) {
        return this.invoke("asks.batch.create", {}, options);
    }
    asksDelivery(pathParams, options = {}) {
        return this.invoke("asks.delivery", pathParams, options);
    }
    asksGet(pathParams, options = {}) {
        return this.invoke("asks.get", pathParams, options);
    }
    asksLint(options = {}) {
        return this.invoke("asks.lint", {}, options);
    }
    asksPolicyConfirm(pathParams, options = {}) {
        return this.invoke("asks.policy.confirm", pathParams, options);
    }
    asksPolicyEdit(options = {}) {
        return this.invoke("asks.policy.edit", {}, options);
    }
    asksPolicyHistory(options = {}) {
        return this.invoke("asks.policy.history", {}, options);
    }
    asksPolicyPropose(options = {}) {
        return this.invoke("asks.policy.propose", {}, options);
    }
    asksPolicyReject(pathParams, options = {}) {
        return this.invoke("asks.policy.reject", pathParams, options);
    }
    asksPolicyShow(options = {}) {
        return this.invoke("asks.policy.show", {}, options);
    }
    asksPresentationGet(pathParams, options = {}) {
        return this.invoke("asks.presentation.get", pathParams, options);
    }
    asksResolve(pathParams, options = {}) {
        return this.invoke("asks.resolve", pathParams, options);
    }
    asksRetire(pathParams, options = {}) {
        return this.invoke("asks.retire", pathParams, options);
    }
    asksRetireBySubjectKey(options = {}) {
        return this.invoke("asks.retire_by_subject_key", {}, options);
    }
    asksRevise(pathParams, options = {}) {
        return this.invoke("asks.revise", pathParams, options);
    }
    asksStream(pathParams, options = {}) {
        return this.invoke("asks.stream", pathParams, options);
    }
    asksSubscribe(pathParams, options = {}) {
        return this.invoke("asks.subscribe", pathParams, options);
    }
    asksTriage(pathParams, options = {}) {
        return this.invoke("asks.triage", pathParams, options);
    }
    attentionChanges(options = {}) {
        return this.invoke("attention.changes", {}, options);
    }
    attentionVisits(options = {}) {
        return this.invoke("attention.visits", {}, options);
    }
    authAccessRequestsApprove(pathParams, options = {}) {
        return this.invoke("auth.access-requests.approve", pathParams, options);
    }
    authAccessRequestsDeny(pathParams, options = {}) {
        return this.invoke("auth.access-requests.deny", pathParams, options);
    }
    authAccessRequestsList(options = {}) {
        return this.invoke("auth.access-requests.list", {}, options);
    }
    authAccessRequestsRequest(options = {}) {
        return this.invoke("auth.access-requests.request", {}, options);
    }
    authAccessRequestsSummary(options = {}) {
        return this.invoke("auth.access-requests.summary", {}, options);
    }
    authAdminsGrant(pathParams, options = {}) {
        return this.invoke("auth.admins.grant", pathParams, options);
    }
    authAdminsList(options = {}) {
        return this.invoke("auth.admins.list", {}, options);
    }
    authAdminsRevoke(pathParams, options = {}) {
        return this.invoke("auth.admins.revoke", pathParams, options);
    }
    authAuditList(options = {}) {
        return this.invoke("auth.audit.list", {}, options);
    }
    authBootstrapStatus(options = {}) {
        return this.invoke("auth.bootstrap.status", {}, options);
    }
    authGrantsSet(pathParams, options = {}) {
        return this.invoke("auth.grants.set", pathParams, options);
    }
    authInvitesCreate(options = {}) {
        return this.invoke("auth.invites.create", {}, options);
    }
    authInvitesList(options = {}) {
        return this.invoke("auth.invites.list", {}, options);
    }
    authInvitesRevoke(pathParams, options = {}) {
        return this.invoke("auth.invites.revoke", pathParams, options);
    }
    authPasskeyDevLogin(options = {}) {
        return this.invoke("auth.passkey.dev.login", {}, options);
    }
    authPasskeyDevRegister(options = {}) {
        return this.invoke("auth.passkey.dev.register", {}, options);
    }
    authPasskeyLoginOptions(options = {}) {
        return this.invoke("auth.passkey.login.options", {}, options);
    }
    authPasskeyLoginVerify(options = {}) {
        return this.invoke("auth.passkey.login.verify", {}, options);
    }
    authPasskeyRegisterOptions(options = {}) {
        return this.invoke("auth.passkey.register.options", {}, options);
    }
    authPasskeyRegisterVerify(options = {}) {
        return this.invoke("auth.passkey.register.verify", {}, options);
    }
    authPrincipalsList(options = {}) {
        return this.invoke("auth.principals.list", {}, options);
    }
    authPrincipalsRevoke(pathParams, options = {}) {
        return this.invoke("auth.principals.revoke", pathParams, options);
    }
    authToken(options = {}) {
        return this.invoke("auth.token", {}, options);
    }
    boardsArchive(pathParams, options = {}) {
        return this.invoke("boards.archive", pathParams, options);
    }
    boardsCardsBatchAdd(pathParams, options = {}) {
        return this.invoke("boards.cards.batch_add", pathParams, options);
    }
    boardsCardsGet(pathParams, options = {}) {
        return this.invoke("boards.cards.get", pathParams, options);
    }
    boardsCardsList(pathParams, options = {}) {
        return this.invoke("boards.cards.list", pathParams, options);
    }
    boardsCreate(options = {}) {
        return this.invoke("boards.create", {}, options);
    }
    boardsGet(pathParams, options = {}) {
        return this.invoke("boards.get", pathParams, options);
    }
    boardsList(options = {}) {
        return this.invoke("boards.list", {}, options);
    }
    boardsPatch(pathParams, options = {}) {
        return this.invoke("boards.patch", pathParams, options);
    }
    boardsPurge(pathParams, options = {}) {
        return this.invoke("boards.purge", pathParams, options);
    }
    boardsRestore(pathParams, options = {}) {
        return this.invoke("boards.restore", pathParams, options);
    }
    boardsTrash(pathParams, options = {}) {
        return this.invoke("boards.trash", pathParams, options);
    }
    boardsUnarchive(pathParams, options = {}) {
        return this.invoke("boards.unarchive", pathParams, options);
    }
    boardsWorkspace(pathParams, options = {}) {
        return this.invoke("boards.workspace", pathParams, options);
    }
    briefDecisionsGet(pathParams, options = {}) {
        return this.invoke("brief.decisions.get", pathParams, options);
    }
    briefDecisionsList(options = {}) {
        return this.invoke("brief.decisions.list", {}, options);
    }
    briefGet(options = {}) {
        return this.invoke("brief.get", {}, options);
    }
    cardsArchive(pathParams, options = {}) {
        return this.invoke("cards.archive", pathParams, options);
    }
    cardsCreate(options = {}) {
        return this.invoke("cards.create", {}, options);
    }
    cardsGet(pathParams, options = {}) {
        return this.invoke("cards.get", pathParams, options);
    }
    cardsList(options = {}) {
        return this.invoke("cards.list", {}, options);
    }
    cardsMove(pathParams, options = {}) {
        return this.invoke("cards.move", pathParams, options);
    }
    cardsPatch(pathParams, options = {}) {
        return this.invoke("cards.patch", pathParams, options);
    }
    cardsPurge(pathParams, options = {}) {
        return this.invoke("cards.purge", pathParams, options);
    }
    cardsRestore(pathParams, options = {}) {
        return this.invoke("cards.restore", pathParams, options);
    }
    cardsRevisionsCreate(pathParams, options = {}) {
        return this.invoke("cards.revisions.create", pathParams, options);
    }
    cardsRevisionsDiff(pathParams, options = {}) {
        return this.invoke("cards.revisions.diff", pathParams, options);
    }
    cardsRevisionsGet(pathParams, options = {}) {
        return this.invoke("cards.revisions.get", pathParams, options);
    }
    cardsRevisionsList(pathParams, options = {}) {
        return this.invoke("cards.revisions.list", pathParams, options);
    }
    cardsTimeline(pathParams, options = {}) {
        return this.invoke("cards.timeline", pathParams, options);
    }
    cardsTrash(pathParams, options = {}) {
        return this.invoke("cards.trash", pathParams, options);
    }
    deliveriesClaim(options = {}) {
        return this.invoke("deliveries.claim", {}, options);
    }
    deliveriesList(options = {}) {
        return this.invoke("deliveries.list", {}, options);
    }
    deliveriesReceipt(pathParams, options = {}) {
        return this.invoke("deliveries.receipt", pathParams, options);
    }
    derivedRebuild(options = {}) {
        return this.invoke("derived.rebuild", {}, options);
    }
    docsArchive(pathParams, options = {}) {
        return this.invoke("docs.archive", pathParams, options);
    }
    docsCommentsCreate(pathParams, options = {}) {
        return this.invoke("docs.comments.create", pathParams, options);
    }
    docsCommentsDelete(pathParams, options = {}) {
        return this.invoke("docs.comments.delete", pathParams, options);
    }
    docsCommentsList(pathParams, options = {}) {
        return this.invoke("docs.comments.list", pathParams, options);
    }
    docsCommentsReply(pathParams, options = {}) {
        return this.invoke("docs.comments.reply", pathParams, options);
    }
    docsCommentsUpdate(pathParams, options = {}) {
        return this.invoke("docs.comments.update", pathParams, options);
    }
    docsCreate(options = {}) {
        return this.invoke("docs.create", {}, options);
    }
    docsGet(pathParams, options = {}) {
        return this.invoke("docs.get", pathParams, options);
    }
    docsLifecycleMany(options = {}) {
        return this.invoke("docs.lifecycle_many", {}, options);
    }
    docsList(options = {}) {
        return this.invoke("docs.list", {}, options);
    }
    docsPatch(pathParams, options = {}) {
        return this.invoke("docs.patch", pathParams, options);
    }
    docsPurge(pathParams, options = {}) {
        return this.invoke("docs.purge", pathParams, options);
    }
    docsPut(pathParams, options = {}) {
        return this.invoke("docs.put", pathParams, options);
    }
    docsRestore(pathParams, options = {}) {
        return this.invoke("docs.restore", pathParams, options);
    }
    docsRevisionsCreate(pathParams, options = {}) {
        return this.invoke("docs.revisions.create", pathParams, options);
    }
    docsRevisionsGet(pathParams, options = {}) {
        return this.invoke("docs.revisions.get", pathParams, options);
    }
    docsRevisionsList(pathParams, options = {}) {
        return this.invoke("docs.revisions.list", pathParams, options);
    }
    docsSearch(options = {}) {
        return this.invoke("docs.search", {}, options);
    }
    docsTrash(pathParams, options = {}) {
        return this.invoke("docs.trash", pathParams, options);
    }
    docsUnarchive(pathParams, options = {}) {
        return this.invoke("docs.unarchive", pathParams, options);
    }
    eventsArchive(pathParams, options = {}) {
        return this.invoke("events.archive", pathParams, options);
    }
    eventsCreate(options = {}) {
        return this.invoke("events.create", {}, options);
    }
    eventsGet(pathParams, options = {}) {
        return this.invoke("events.get", pathParams, options);
    }
    eventsLifecycleMany(options = {}) {
        return this.invoke("events.lifecycle_many", {}, options);
    }
    eventsList(options = {}) {
        return this.invoke("events.list", {}, options);
    }
    eventsRestore(pathParams, options = {}) {
        return this.invoke("events.restore", pathParams, options);
    }
    eventsStream(options = {}) {
        return this.invoke("events.stream", {}, options);
    }
    eventsTrash(pathParams, options = {}) {
        return this.invoke("events.trash", pathParams, options);
    }
    eventsUnarchive(pathParams, options = {}) {
        return this.invoke("events.unarchive", pathParams, options);
    }
    homeRead(options = {}) {
        return this.invoke("home.read", {}, options);
    }
    homeUnread(options = {}) {
        return this.invoke("home.unread", {}, options);
    }
    hostsAgentsArchive(pathParams, options = {}) {
        return this.invoke("hosts.agents.archive", pathParams, options);
    }
    hostsAgentsRestore(pathParams, options = {}) {
        return this.invoke("hosts.agents.restore", pathParams, options);
    }
    hostsBridgeCheckIn(pathParams, options = {}) {
        return this.invoke("hosts.bridge.check_in", pathParams, options);
    }
    hostsBridgeStatus(options = {}) {
        return this.invoke("hosts.bridge_status", {}, options);
    }
    hostsEnrollApprove(pathParams, options = {}) {
        return this.invoke("hosts.enroll.approve", pathParams, options);
    }
    hostsEnrollComplete(pathParams, options = {}) {
        return this.invoke("hosts.enroll.complete", pathParams, options);
    }
    hostsEnrollDeny(pathParams, options = {}) {
        return this.invoke("hosts.enroll.deny", pathParams, options);
    }
    hostsEnrollHeadless(options = {}) {
        return this.invoke("hosts.enroll.headless", {}, options);
    }
    hostsEnrollPending(options = {}) {
        return this.invoke("hosts.enroll.pending", {}, options);
    }
    hostsEnrollPoll(pathParams, options = {}) {
        return this.invoke("hosts.enroll.poll", pathParams, options);
    }
    hostsEnrollStart(options = {}) {
        return this.invoke("hosts.enroll.start", {}, options);
    }
    hostsGet(pathParams, options = {}) {
        return this.invoke("hosts.get", pathParams, options);
    }
    hostsList(options = {}) {
        return this.invoke("hosts.list", {}, options);
    }
    hostsPatch(pathParams, options = {}) {
        return this.invoke("hosts.patch", pathParams, options);
    }
    hostsRevoke(pathParams, options = {}) {
        return this.invoke("hosts.revoke", pathParams, options);
    }
    hostsTokensCreate(options = {}) {
        return this.invoke("hosts.tokens.create", {}, options);
    }
    hostsTokensList(options = {}) {
        return this.invoke("hosts.tokens.list", {}, options);
    }
    hostsTokensRevoke(pathParams, options = {}) {
        return this.invoke("hosts.tokens.revoke", pathParams, options);
    }
    inboxGet(pathParams, options = {}) {
        return this.invoke("inbox.get", pathParams, options);
    }
    inboxList(options = {}) {
        return this.invoke("inbox.list", {}, options);
    }
    inboxRespond(pathParams, options = {}) {
        return this.invoke("inbox.respond", pathParams, options);
    }
    inboxRespondMany(options = {}) {
        return this.invoke("inbox.respond_many", {}, options);
    }
    inboxSettingsGet(options = {}) {
        return this.invoke("inbox.settings.get", {}, options);
    }
    inboxSettingsUpdate(options = {}) {
        return this.invoke("inbox.settings.update", {}, options);
    }
    inboxStream(options = {}) {
        return this.invoke("inbox.stream", {}, options);
    }
    inboxSummary(options = {}) {
        return this.invoke("inbox.summary", {}, options);
    }
    inboxThreadsCreate(options = {}) {
        return this.invoke("inbox.threads.create", {}, options);
    }
    inboxThreadsDecide(pathParams, options = {}) {
        return this.invoke("inbox.threads.decide", pathParams, options);
    }
    inboxThreadsFork(pathParams, options = {}) {
        return this.invoke("inbox.threads.fork", pathParams, options);
    }
    inboxThreadsGet(pathParams, options = {}) {
        return this.invoke("inbox.threads.get", pathParams, options);
    }
    inboxThreadsList(options = {}) {
        return this.invoke("inbox.threads.list", {}, options);
    }
    inboxThreadsRead(pathParams, options = {}) {
        return this.invoke("inbox.threads.read", pathParams, options);
    }
    inboxThreadsReopen(pathParams, options = {}) {
        return this.invoke("inbox.threads.reopen", pathParams, options);
    }
    inboxThreadsReply(pathParams, options = {}) {
        return this.invoke("inbox.threads.reply", pathParams, options);
    }
    inboxThreadsReroute(pathParams, options = {}) {
        return this.invoke("inbox.threads.reroute", pathParams, options);
    }
    inboxThreadsResolve(pathParams, options = {}) {
        return this.invoke("inbox.threads.resolve", pathParams, options);
    }
    inboxThreadsSnooze(pathParams, options = {}) {
        return this.invoke("inbox.threads.snooze", pathParams, options);
    }
    leaseAcquire(pathParams, options = {}) {
        return this.invoke("lease.acquire", pathParams, options);
    }
    leaseRelease(pathParams, options = {}) {
        return this.invoke("lease.release", pathParams, options);
    }
    leaseRenew(pathParams, options = {}) {
        return this.invoke("lease.renew", pathParams, options);
    }
    leaseShow(pathParams, options = {}) {
        return this.invoke("lease.show", pathParams, options);
    }
    metaCommandsGet(pathParams, options = {}) {
        return this.invoke("meta.commands.get", pathParams, options);
    }
    metaCommandsList(options = {}) {
        return this.invoke("meta.commands.list", {}, options);
    }
    metaConceptsGet(pathParams, options = {}) {
        return this.invoke("meta.concepts.get", pathParams, options);
    }
    metaConceptsList(options = {}) {
        return this.invoke("meta.concepts.list", {}, options);
    }
    metaHandshake(options = {}) {
        return this.invoke("meta.handshake", {}, options);
    }
    metaHealth(options = {}) {
        return this.invoke("meta.health", {}, options);
    }
    metaLivez(options = {}) {
        return this.invoke("meta.livez", {}, options);
    }
    metaReadyz(options = {}) {
        return this.invoke("meta.readyz", {}, options);
    }
    metaVersion(options = {}) {
        return this.invoke("meta.version", {}, options);
    }
    notificationsSettingsGet(options = {}) {
        return this.invoke("notifications.settings.get", {}, options);
    }
    notificationsSettingsSet(options = {}) {
        return this.invoke("notifications.settings.set", {}, options);
    }
    opsBlobUsageRebuild(options = {}) {
        return this.invoke("ops.blob.usage.rebuild", {}, options);
    }
    opsHealth(options = {}) {
        return this.invoke("ops.health", {}, options);
    }
    opsUsageSummary(options = {}) {
        return this.invoke("ops.usage.summary", {}, options);
    }
    overviewChanges(options = {}) {
        return this.invoke("overview.changes", {}, options);
    }
    overviewGet(options = {}) {
        return this.invoke("overview.get", {}, options);
    }
    planSet(pathParams, options = {}) {
        return this.invoke("plan.set", pathParams, options);
    }
    planShow(pathParams, options = {}) {
        return this.invoke("plan.show", pathParams, options);
    }
    refEdgesList(options = {}) {
        return this.invoke("ref_edges.list", {}, options);
    }
    refsResolve(options = {}) {
        return this.invoke("refs.resolve", {}, options);
    }
    reportPreview(options = {}) {
        return this.invoke("report.preview", {}, options);
    }
    reportRender(pathParams, options = {}) {
        return this.invoke("report.render", pathParams, options);
    }
    rulingsConfirm(pathParams, options = {}) {
        return this.invoke("rulings.confirm", pathParams, options);
    }
    rulingsCreate(options = {}) {
        return this.invoke("rulings.create", {}, options);
    }
    rulingsList(options = {}) {
        return this.invoke("rulings.list", {}, options);
    }
    rulingsProjection(options = {}) {
        return this.invoke("rulings.projection", {}, options);
    }
    rulingsPropose(options = {}) {
        return this.invoke("rulings.propose", {}, options);
    }
    rulingsRevoke(pathParams, options = {}) {
        return this.invoke("rulings.revoke", pathParams, options);
    }
    rulingsTest(pathParams, options = {}) {
        return this.invoke("rulings.test", pathParams, options);
    }
    rulingsWithdraw(options = {}) {
        return this.invoke("rulings.withdraw", {}, options);
    }
    runsGet(pathParams, options = {}) {
        return this.invoke("runs.get", pathParams, options);
    }
    runsList(options = {}) {
        return this.invoke("runs.list", {}, options);
    }
    runsUpsert(options = {}) {
        return this.invoke("runs.upsert", {}, options);
    }
    secretsCreate(options = {}) {
        return this.invoke("secrets.create", {}, options);
    }
    secretsDelete(pathParams, options = {}) {
        return this.invoke("secrets.delete", pathParams, options);
    }
    secretsList(options = {}) {
        return this.invoke("secrets.list", {}, options);
    }
    secretsReveal(pathParams, options = {}) {
        return this.invoke("secrets.reveal", pathParams, options);
    }
    secretsRevealBatch(options = {}) {
        return this.invoke("secrets.reveal-batch", {}, options);
    }
    secretsUpdate(pathParams, options = {}) {
        return this.invoke("secrets.update", pathParams, options);
    }
    seriesList(options = {}) {
        return this.invoke("series.list", {}, options);
    }
    seriesPush(pathParams, options = {}) {
        return this.invoke("series.push", pathParams, options);
    }
    seriesQuery(pathParams, options = {}) {
        return this.invoke("series.query", pathParams, options);
    }
    seriesShow(pathParams, options = {}) {
        return this.invoke("series.show", pathParams, options);
    }
    sessionsGet(pathParams, options = {}) {
        return this.invoke("sessions.get", pathParams, options);
    }
    sessionsRegister(options = {}) {
        return this.invoke("sessions.register", {}, options);
    }
    threadsContext(pathParams, options = {}) {
        return this.invoke("threads.context", pathParams, options);
    }
    threadsInspect(pathParams, options = {}) {
        return this.invoke("threads.inspect", pathParams, options);
    }
    threadsList(options = {}) {
        return this.invoke("threads.list", {}, options);
    }
    threadsTimeline(pathParams, options = {}) {
        return this.invoke("threads.timeline", pathParams, options);
    }
    threadsWorkspace(pathParams, options = {}) {
        return this.invoke("threads.workspace", pathParams, options);
    }
    topicsArchive(pathParams, options = {}) {
        return this.invoke("topics.archive", pathParams, options);
    }
    topicsCreate(options = {}) {
        return this.invoke("topics.create", {}, options);
    }
    topicsGet(pathParams, options = {}) {
        return this.invoke("topics.get", pathParams, options);
    }
    topicsList(options = {}) {
        return this.invoke("topics.list", {}, options);
    }
    topicsPatch(pathParams, options = {}) {
        return this.invoke("topics.patch", pathParams, options);
    }
    topicsRestore(pathParams, options = {}) {
        return this.invoke("topics.restore", pathParams, options);
    }
    topicsTimeline(pathParams, options = {}) {
        return this.invoke("topics.timeline", pathParams, options);
    }
    topicsTrash(pathParams, options = {}) {
        return this.invoke("topics.trash", pathParams, options);
    }
    topicsUnarchive(pathParams, options = {}) {
        return this.invoke("topics.unarchive", pathParams, options);
    }
    topicsWorkspace(pathParams, options = {}) {
        return this.invoke("topics.workspace", pathParams, options);
    }
    usageSummaryV1(options = {}) {
        return this.invoke("usage.summary.v1", {}, options);
    }
    wakeWebhookList(options = {}) {
        return this.invoke("wake.webhook.list", {}, options);
    }
    wakeWebhookRemove(pathParams, options = {}) {
        return this.invoke("wake.webhook.remove", pathParams, options);
    }
    watchTrends(options = {}) {
        return this.invoke("watch.trends", {}, options);
    }
    workBriefing(pathParams, options = {}) {
        return this.invoke("work.briefing", pathParams, options);
    }
    workCapabilities(options = {}) {
        return this.invoke("work.capabilities", {}, options);
    }
    workCheckpoint(pathParams, options = {}) {
        return this.invoke("work.checkpoint", pathParams, options);
    }
    workCreate(options = {}) {
        return this.invoke("work.create", {}, options);
    }
    workFold(pathParams, options = {}) {
        return this.invoke("work.fold", pathParams, options);
    }
    workGet(pathParams, options = {}) {
        return this.invoke("work.get", pathParams, options);
    }
    workList(options = {}) {
        return this.invoke("work.list", {}, options);
    }
    workMove(pathParams, options = {}) {
        return this.invoke("work.move", pathParams, options);
    }
    workObservationsList(pathParams, options = {}) {
        return this.invoke("work.observations.list", pathParams, options);
    }
    workObservationsSubmit(pathParams, options = {}) {
        return this.invoke("work.observations.submit", pathParams, options);
    }
    workParticipantsList(pathParams, options = {}) {
        return this.invoke("work.participants.list", pathParams, options);
    }
    workParticipantsRegister(pathParams, options = {}) {
        return this.invoke("work.participants.register", pathParams, options);
    }
    workPatch(pathParams, options = {}) {
        return this.invoke("work.patch", pathParams, options);
    }
    workRefreshGet(pathParams, options = {}) {
        return this.invoke("work.refresh.get", pathParams, options);
    }
    workRefreshRequest(pathParams, options = {}) {
        return this.invoke("work.refresh.request", pathParams, options);
    }
    workResolve(options = {}) {
        return this.invoke("work.resolve", {}, options);
    }
    workTree(options = {}) {
        return this.invoke("work.tree", {}, options);
    }
    workUnfold(pathParams, options = {}) {
        return this.invoke("work.unfold", pathParams, options);
    }
    workUngrouped(options = {}) {
        return this.invoke("work.ungrouped", {}, options);
    }
    workWhere(options = {}) {
        return this.invoke("work.where", {}, options);
    }
    workspaceDashboardList(options = {}) {
        return this.invoke("workspace.dashboard.list", {}, options);
    }
    workspaceDashboardPinsList(options = {}) {
        return this.invoke("workspace.dashboard.pins.list", {}, options);
    }
    workspaceDashboardPinsSet(options = {}) {
        return this.invoke("workspace.dashboard.pins.set", {}, options);
    }
    workspaceDashboardSet(options = {}) {
        return this.invoke("workspace.dashboard.set", {}, options);
    }
}
