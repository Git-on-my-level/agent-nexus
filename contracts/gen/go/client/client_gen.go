package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type Example struct {
	Title       string `json:"title"`
	Command     string `json:"command"`
	Description string `json:"description,omitempty"`
}

type CommandSpec struct {
	CommandID  string    `json:"command_id"`
	CLIPath    string    `json:"cli_path"`
	Group      string    `json:"group,omitempty"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	PathParams []string  `json:"path_params,omitempty"`
	InputMode  string    `json:"input_mode,omitempty"`
	Stability  string    `json:"stability,omitempty"`
	Concepts   []string  `json:"concepts,omitempty"`
	Adjacent   []string  `json:"adjacent_commands,omitempty"`
	Examples   []Example `json:"examples,omitempty"`
}

var CommandRegistry = []CommandSpec{
	{
		CommandID: "access.index.status",
		CLIPath:   "access index status",
		Group:     "access",
		Method:    "GET",
		Path:      "/auth/access/index",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth"},
	},
	{
		CommandID: "actors.create",
		CLIPath:   "actors create",
		Group:     "actors",
		Method:    "POST",
		Path:      "/actors",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"actors", "auth"},
		Adjacent:  []string{"actors.list"},
	},
	{
		CommandID: "actors.list",
		CLIPath:   "actors list",
		Group:     "actors",
		Method:    "GET",
		Path:      "/actors",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"actors", "auth"},
		Adjacent:  []string{"actors.create"},
	},
	{
		CommandID: "adapters.declare",
		CLIPath:   "adapters declare",
		Group:     "adapters",
		Method:    "POST",
		Path:      "/adapters",
		InputMode: "file-and-body",
		Stability: "beta",
		Concepts:  []string{"documents"},
		Adjacent:  []string{"adapters.delete", "adapters.list", "adapters.revoke", "adapters.token"},
		Examples: []Example{
			{
				Title:   "Declare before pushing",
				Command: "anx adapters declare --body-file adapter.json",
			},
		},
	},
	{
		CommandID:  "adapters.delete",
		CLIPath:    "adapters delete",
		Group:      "adapters",
		Method:     "DELETE",
		Path:       "/adapters/{name}",
		PathParams: []string{"name"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"documents"},
		Adjacent:   []string{"adapters.declare", "adapters.list", "adapters.revoke", "adapters.token"},
	},
	{
		CommandID: "adapters.list",
		CLIPath:   "adapters list",
		Group:     "adapters",
		Method:    "GET",
		Path:      "/adapters",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"documents"},
		Adjacent:  []string{"adapters.declare", "adapters.delete", "adapters.revoke", "adapters.token"},
	},
	{
		CommandID:  "adapters.revoke",
		CLIPath:    "adapters revoke",
		Group:      "adapters",
		Method:     "POST",
		Path:       "/adapters/{name}/revoke",
		PathParams: []string{"name"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"documents"},
		Adjacent:   []string{"adapters.declare", "adapters.delete", "adapters.list", "adapters.token"},
	},
	{
		CommandID:  "adapters.token",
		CLIPath:    "adapters token",
		Group:      "adapters",
		Method:     "POST",
		Path:       "/adapters/{name}/token",
		PathParams: []string{"name"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"documents"},
		Adjacent:   []string{"adapters.declare", "adapters.delete", "adapters.list", "adapters.revoke"},
	},
	{
		CommandID:  "agent.handoffs.ack",
		CLIPath:    "agent handoffs ack",
		Group:      "agent",
		Method:     "POST",
		Path:       "/agent-handoffs/{handoff_id}/ack",
		PathParams: []string{"handoff_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"agents"},
		Adjacent:   []string{"agent.handoffs.get", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.list", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID:  "agent.handoffs.get",
		CLIPath:    "agent handoffs get",
		Group:      "agent",
		Method:     "GET",
		Path:       "/agent-handoffs/{handoff_id}",
		PathParams: []string{"handoff_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"agents"},
		Adjacent:   []string{"agent.handoffs.ack", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.list", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.handoffs.send",
		CLIPath:   "agent handoffs send",
		Group:     "agent",
		Method:    "POST",
		Path:      "/agent-handoffs",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"agents"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.list", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.inbox.answers.read",
		CLIPath:   "agent inbox answers read",
		Group:     "agent",
		Method:    "POST",
		Path:      "/agent-inbox/answers/read",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"agents", "inbox", "write"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.handoffs.send", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.list", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.inbox.asks.list",
		CLIPath:   "agent inbox asks list",
		Group:     "agent",
		Method:    "GET",
		Path:      "/agent-inbox/asks",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"agents", "inbox"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.list", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.inbox.subscribe",
		CLIPath:   "agent inbox subscribe",
		Group:     "agent",
		Method:    "POST",
		Path:      "/agent-inbox/subscriptions",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.notifications.dismiss", "agent.notifications.list", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.notification-receipts.stream",
		CLIPath:   "",
		Method:    "GET",
		Path:      "/stream/agent-notification-receipts",
		InputMode: "query",
		Stability: "beta",
		Concepts:  []string{"agents", "notifications"},
	},
	{
		CommandID: "agent.notifications.dismiss",
		CLIPath:   "agent notifications dismiss",
		Group:     "agent",
		Method:    "POST",
		Path:      "/agent-notifications/dismiss",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"agents", "notifications", "write"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.list", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.notifications.list",
		CLIPath:   "agent notifications list",
		Group:     "agent",
		Method:    "GET",
		Path:      "/agent-notifications",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"agents", "notifications"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.read", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.notifications.read",
		CLIPath:   "agent notifications read",
		Group:     "agent",
		Method:    "POST",
		Path:      "/agent-notifications/read",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"agents", "notifications", "write"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.list", "agent.wakeups.stream"},
	},
	{
		CommandID: "agent.wakeups.stream",
		CLIPath:   "agent wakeups stream",
		Group:     "agent",
		Method:    "GET",
		Path:      "/stream/agent-wakeups",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"agent.handoffs.ack", "agent.handoffs.get", "agent.handoffs.send", "agent.inbox.answers.read", "agent.inbox.asks.list", "agent.inbox.subscribe", "agent.notifications.dismiss", "agent.notifications.list", "agent.notifications.read"},
	},
	{
		CommandID:  "agents.get",
		CLIPath:    "agents get",
		Group:      "agents",
		Method:     "GET",
		Path:       "/agents/{agent_id}",
		PathParams: []string{"agent_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"agents", "runs", "cards", "inbox"},
		Adjacent:   []string{"agents.list", "agents.me.get", "agents.stream"},
	},
	{
		CommandID: "agents.list",
		CLIPath:   "agents list",
		Group:     "agents",
		Method:    "GET",
		Path:      "/agents",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"agents", "runs", "inbox"},
		Adjacent:  []string{"agents.get", "agents.me.get", "agents.stream"},
	},
	{
		CommandID: "agents.me.get",
		CLIPath:   "agents me",
		Group:     "agents",
		Method:    "GET",
		Path:      "/agents/me",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth", "agents"},
		Adjacent:  []string{"agents.get", "agents.list", "agents.stream"},
	},
	{
		CommandID: "agents.me.presence",
		CLIPath:   "work presence",
		Group:     "work",
		Method:    "PATCH",
		Path:      "/agents/me/presence",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"agents", "cards", "runs"},
		Adjacent:  []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID: "agents.stream",
		CLIPath:   "agents stream",
		Group:     "agents",
		Method:    "GET",
		Path:      "/stream/agents",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"agents"},
		Adjacent:  []string{"agents.get", "agents.list", "agents.me.get"},
	},
	{
		CommandID:  "artifacts.archive",
		CLIPath:    "artifacts archive",
		Group:      "artifacts",
		Method:     "POST",
		Path:       "/artifacts/{artifact_id}/archive",
		PathParams: []string{"artifact_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"artifacts", "write"},
		Adjacent:   []string{"artifacts.attachments.create", "artifacts.content", "artifacts.create", "artifacts.get", "artifacts.list", "artifacts.purge", "artifacts.restore", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID: "artifacts.attachments.create",
		CLIPath:   "artifacts attachments create",
		Group:     "artifacts",
		Method:    "POST",
		Path:      "/artifacts/attachments",
		InputMode: "multipart-form",
		Stability: "beta",
		Concepts:  []string{"artifacts", "write"},
		Adjacent:  []string{"artifacts.archive", "artifacts.content", "artifacts.create", "artifacts.get", "artifacts.list", "artifacts.purge", "artifacts.restore", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID:  "artifacts.content",
		CLIPath:    "artifacts content",
		Group:      "artifacts",
		Method:     "GET",
		Path:       "/artifacts/{artifact_id}/content",
		PathParams: []string{"artifact_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"artifacts"},
		Adjacent:   []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.create", "artifacts.get", "artifacts.list", "artifacts.purge", "artifacts.restore", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID: "artifacts.create",
		CLIPath:   "artifacts create",
		Group:     "artifacts",
		Method:    "POST",
		Path:      "/artifacts",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"artifacts", "write"},
		Adjacent:  []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.content", "artifacts.get", "artifacts.list", "artifacts.purge", "artifacts.restore", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID:  "artifacts.get",
		CLIPath:    "artifacts get",
		Group:      "artifacts",
		Method:     "GET",
		Path:       "/artifacts/{artifact_id}",
		PathParams: []string{"artifact_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"artifacts"},
		Adjacent:   []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.content", "artifacts.create", "artifacts.list", "artifacts.purge", "artifacts.restore", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID: "artifacts.list",
		CLIPath:   "artifacts list",
		Group:     "artifacts",
		Method:    "GET",
		Path:      "/artifacts",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"artifacts"},
		Adjacent:  []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.content", "artifacts.create", "artifacts.get", "artifacts.purge", "artifacts.restore", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID:  "artifacts.purge",
		CLIPath:    "artifacts purge",
		Group:      "artifacts",
		Method:     "POST",
		Path:       "/artifacts/{artifact_id}/purge",
		PathParams: []string{"artifact_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"artifacts", "write"},
		Adjacent:   []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.content", "artifacts.create", "artifacts.get", "artifacts.list", "artifacts.restore", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID:  "artifacts.restore",
		CLIPath:    "artifacts restore",
		Group:      "artifacts",
		Method:     "POST",
		Path:       "/artifacts/{artifact_id}/restore",
		PathParams: []string{"artifact_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"artifacts", "write"},
		Adjacent:   []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.content", "artifacts.create", "artifacts.get", "artifacts.list", "artifacts.purge", "artifacts.trash", "artifacts.unarchive"},
	},
	{
		CommandID:  "artifacts.trash",
		CLIPath:    "artifacts trash",
		Group:      "artifacts",
		Method:     "POST",
		Path:       "/artifacts/{artifact_id}/trash",
		PathParams: []string{"artifact_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"artifacts", "write"},
		Adjacent:   []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.content", "artifacts.create", "artifacts.get", "artifacts.list", "artifacts.purge", "artifacts.restore", "artifacts.unarchive"},
	},
	{
		CommandID:  "artifacts.unarchive",
		CLIPath:    "artifacts unarchive",
		Group:      "artifacts",
		Method:     "POST",
		Path:       "/artifacts/{artifact_id}/unarchive",
		PathParams: []string{"artifact_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"artifacts", "write"},
		Adjacent:   []string{"artifacts.archive", "artifacts.attachments.create", "artifacts.content", "artifacts.create", "artifacts.get", "artifacts.list", "artifacts.purge", "artifacts.restore", "artifacts.trash"},
	},
	{
		CommandID: "asks.batch.create",
		CLIPath:   "ask batch",
		Group:     "ask",
		Method:    "POST",
		Path:      "/asks/batch",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"asks.lint", "asks.presentation.get", "asks.resolve", "asks.retire", "asks.revise", "asks.triage"},
	},
	{
		CommandID:  "asks.delivery",
		CLIPath:    "asks delivery",
		Group:      "asks",
		Method:     "POST",
		Path:       "/asks/{ask_id}/delivery",
		PathParams: []string{"ask_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"asks.get", "asks.stream", "asks.subscribe"},
	},
	{
		CommandID:  "asks.get",
		CLIPath:    "asks get",
		Group:      "asks",
		Method:     "GET",
		Path:       "/asks/{ask_id}",
		PathParams: []string{"ask_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"asks.delivery", "asks.stream", "asks.subscribe"},
	},
	{
		CommandID: "asks.lint",
		CLIPath:   "ask lint",
		Group:     "ask",
		Method:    "POST",
		Path:      "/ask-lint",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"asks.batch.create", "asks.presentation.get", "asks.resolve", "asks.retire", "asks.revise", "asks.triage"},
	},
	{
		CommandID:  "asks.policy.confirm",
		CLIPath:    "policy confirm",
		Group:      "policy",
		Method:     "POST",
		Path:       "/ask-policy/{version}/confirm",
		PathParams: []string{"version"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"asks.policy.edit", "asks.policy.history", "asks.policy.propose", "asks.policy.reject", "asks.policy.show"},
	},
	{
		CommandID: "asks.policy.edit",
		CLIPath:   "policy edit",
		Group:     "policy",
		Method:    "PUT",
		Path:      "/ask-policy",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"asks.policy.confirm", "asks.policy.history", "asks.policy.propose", "asks.policy.reject", "asks.policy.show"},
	},
	{
		CommandID: "asks.policy.history",
		CLIPath:   "policy history",
		Group:     "policy",
		Method:    "GET",
		Path:      "/ask-policy/versions",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"asks.policy.confirm", "asks.policy.edit", "asks.policy.propose", "asks.policy.reject", "asks.policy.show"},
	},
	{
		CommandID: "asks.policy.propose",
		CLIPath:   "policy propose",
		Group:     "policy",
		Method:    "POST",
		Path:      "/ask-policy/propose",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"asks.policy.confirm", "asks.policy.edit", "asks.policy.history", "asks.policy.reject", "asks.policy.show"},
	},
	{
		CommandID:  "asks.policy.reject",
		CLIPath:    "policy reject",
		Group:      "policy",
		Method:     "POST",
		Path:       "/ask-policy/{version}/reject",
		PathParams: []string{"version"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"asks.policy.confirm", "asks.policy.edit", "asks.policy.history", "asks.policy.propose", "asks.policy.show"},
	},
	{
		CommandID: "asks.policy.show",
		CLIPath:   "policy show",
		Group:     "policy",
		Method:    "GET",
		Path:      "/ask-policy",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"asks.policy.confirm", "asks.policy.edit", "asks.policy.history", "asks.policy.propose", "asks.policy.reject"},
	},
	{
		CommandID:  "asks.presentation.get",
		CLIPath:    "ask presentation",
		Group:      "ask",
		Method:     "GET",
		Path:       "/asks/{ask_id}/presentation",
		PathParams: []string{"ask_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"inbox", "read"},
		Adjacent:   []string{"asks.batch.create", "asks.lint", "asks.resolve", "asks.retire", "asks.revise", "asks.triage"},
	},
	{
		CommandID:  "asks.resolve",
		CLIPath:    "ask resolve",
		Group:      "ask",
		Method:     "POST",
		Path:       "/asks/{ask_id}/resolve",
		PathParams: []string{"ask_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"asks"},
		Adjacent:   []string{"asks.batch.create", "asks.lint", "asks.presentation.get", "asks.retire", "asks.revise", "asks.triage"},
	},
	{
		CommandID:  "asks.retire",
		CLIPath:    "ask retire",
		Group:      "ask",
		Method:     "POST",
		Path:       "/asks/{ask_id}/retire",
		PathParams: []string{"ask_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"asks.batch.create", "asks.lint", "asks.presentation.get", "asks.resolve", "asks.revise", "asks.triage"},
	},
	{
		CommandID: "asks.retire_by_subject_key",
		CLIPath:   "",
		Method:    "POST",
		Path:      "/asks/retire",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
	},
	{
		CommandID:  "asks.revise",
		CLIPath:    "ask revise",
		Group:      "ask",
		Method:     "POST",
		Path:       "/asks/{ask_id}/revise",
		PathParams: []string{"ask_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"asks.batch.create", "asks.lint", "asks.presentation.get", "asks.resolve", "asks.retire", "asks.triage"},
	},
	{
		CommandID:  "asks.stream",
		CLIPath:    "asks stream",
		Group:      "asks",
		Method:     "GET",
		Path:       "/stream/asks/{ask_id}",
		PathParams: []string{"ask_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"asks.delivery", "asks.get", "asks.subscribe"},
	},
	{
		CommandID:  "asks.subscribe",
		CLIPath:    "asks subscribe",
		Group:      "asks",
		Method:     "POST",
		Path:       "/asks/{ask_id}/subscriptions",
		PathParams: []string{"ask_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"asks.delivery", "asks.get", "asks.stream"},
	},
	{
		CommandID:  "asks.triage",
		CLIPath:    "ask triage",
		Group:      "ask",
		Method:     "POST",
		Path:       "/asks/{ask_id}/triage",
		PathParams: []string{"ask_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"asks"},
		Adjacent:   []string{"asks.batch.create", "asks.lint", "asks.presentation.get", "asks.resolve", "asks.retire", "asks.revise"},
	},
	{
		CommandID: "attention.changes",
		CLIPath:   "attention changes",
		Group:     "attention",
		Method:    "GET",
		Path:      "/attention/changes",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"attention", "cards"},
		Adjacent:  []string{"attention.visits"},
	},
	{
		CommandID: "attention.visits",
		CLIPath:   "attention visits",
		Group:     "attention",
		Method:    "POST",
		Path:      "/attention/visits",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"attention", "cards"},
		Adjacent:  []string{"attention.changes"},
	},
	{
		CommandID:  "auth.access-requests.approve",
		CLIPath:    "auth access-requests approve",
		Group:      "auth",
		Method:     "POST",
		Path:       "/auth/access-requests/{request_id}/approve",
		PathParams: []string{"request_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"auth"},
		Adjacent:   []string{"auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID:  "auth.access-requests.deny",
		CLIPath:    "auth access-requests deny",
		Group:      "auth",
		Method:     "POST",
		Path:       "/auth/access-requests/{request_id}/deny",
		PathParams: []string{"request_id"},
		InputMode:  "flags",
		Stability:  "beta",
		Concepts:   []string{"auth"},
		Adjacent:   []string{"auth.access-requests.approve", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.access-requests.list",
		CLIPath:   "auth access-requests list",
		Group:     "auth",
		Method:    "GET",
		Path:      "/auth/access-requests",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.access-requests.request",
		CLIPath:   "auth access-requests request",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/access-requests",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.access-requests.summary",
		CLIPath:   "auth access-requests summary",
		Group:     "auth",
		Method:    "GET",
		Path:      "/auth/access/summary",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID:  "auth.admins.grant",
		CLIPath:    "auth admins grant",
		Group:      "auth",
		Method:     "POST",
		Path:       "/auth/admins/{principal_id}/grant",
		PathParams: []string{"principal_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"auth"},
		Adjacent:   []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.admins.list",
		CLIPath:   "auth admins list",
		Group:     "auth",
		Method:    "GET",
		Path:      "/auth/admins",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID:  "auth.admins.revoke",
		CLIPath:    "auth admins revoke",
		Group:      "auth",
		Method:     "POST",
		Path:       "/auth/admins/{principal_id}/revoke",
		PathParams: []string{"principal_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"auth"},
		Adjacent:   []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.audit.list",
		CLIPath:   "auth audit list",
		Group:     "auth",
		Method:    "GET",
		Path:      "/auth/audit",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth", "audit"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.bootstrap.status",
		CLIPath:   "auth bootstrap status",
		Group:     "auth",
		Method:    "GET",
		Path:      "/auth/bootstrap/status",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID:  "auth.grants.set",
		CLIPath:    "auth grants set",
		Group:      "auth",
		Method:     "PUT",
		Path:       "/auth/principals/{principal_id}/grants",
		PathParams: []string{"principal_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"auth"},
		Adjacent:   []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.invites.create",
		CLIPath:   "auth invites create",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/invites",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.invites.list",
		CLIPath:   "auth invites list",
		Group:     "auth",
		Method:    "GET",
		Path:      "/auth/invites",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID:  "auth.invites.revoke",
		CLIPath:    "auth invites revoke",
		Group:      "auth",
		Method:     "POST",
		Path:       "/auth/invites/{invite_id}/revoke",
		PathParams: []string{"invite_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"auth"},
		Adjacent:   []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.passkey.dev.login",
		CLIPath:   "auth passkey dev login",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/passkey/dev/login",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "passkeys"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.passkey.dev.register",
		CLIPath:   "auth passkey dev register",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/passkey/dev/register",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "passkeys"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.passkey.login.options",
		CLIPath:   "auth passkey login options",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/passkey/login/options",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "passkeys"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.passkey.login.verify",
		CLIPath:   "auth passkey login verify",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/passkey/login/verify",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "passkeys"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.passkey.register.options",
		CLIPath:   "auth passkey register options",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/passkey/register/options",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "passkeys"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.passkey.register.verify",
		CLIPath:   "auth passkey register verify",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/passkey/register/verify",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "passkeys"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.principals.list", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID: "auth.principals.list",
		CLIPath:   "auth principals list",
		Group:     "auth",
		Method:    "GET",
		Path:      "/auth/principals",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.revoke", "auth.token"},
	},
	{
		CommandID:  "auth.principals.revoke",
		CLIPath:    "auth principals revoke",
		Group:      "auth",
		Method:     "POST",
		Path:       "/auth/principals/{principal_id}/revoke",
		PathParams: []string{"principal_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"auth"},
		Adjacent:   []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.token"},
	},
	{
		CommandID: "auth.token",
		CLIPath:   "auth token",
		Group:     "auth",
		Method:    "POST",
		Path:      "/auth/token",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth"},
		Adjacent:  []string{"auth.access-requests.approve", "auth.access-requests.deny", "auth.access-requests.list", "auth.access-requests.request", "auth.access-requests.summary", "auth.admins.grant", "auth.admins.list", "auth.admins.revoke", "auth.audit.list", "auth.bootstrap.status", "auth.grants.set", "auth.invites.create", "auth.invites.list", "auth.invites.revoke", "auth.passkey.dev.login", "auth.passkey.dev.register", "auth.passkey.login.options", "auth.passkey.login.verify", "auth.passkey.register.options", "auth.passkey.register.verify", "auth.principals.list", "auth.principals.revoke"},
	},
	{
		CommandID:  "boards.archive",
		CLIPath:    "boards archive",
		Group:      "boards",
		Method:     "POST",
		Path:       "/boards/{board_id}/archive",
		PathParams: []string{"board_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"boards", "write"},
		Adjacent:   []string{"boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.cards.batch_add",
		CLIPath:    "boards cards create-batch",
		Group:      "boards",
		Method:     "POST",
		Path:       "/boards/{board_id}/cards/batch",
		PathParams: []string{"board_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"boards", "cards", "write"},
		Adjacent:   []string{"boards.archive", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.cards.get",
		CLIPath:    "boards cards get",
		Group:      "boards",
		Method:     "GET",
		Path:       "/boards/{board_id}/cards/{card_id}",
		PathParams: []string{"board_id", "card_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"boards", "cards"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.cards.list",
		CLIPath:    "boards cards list",
		Group:      "boards",
		Method:     "GET",
		Path:       "/boards/{board_id}/cards",
		PathParams: []string{"board_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"boards", "cards"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID: "boards.create",
		CLIPath:   "boards create",
		Group:     "boards",
		Method:    "POST",
		Path:      "/boards",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"boards", "write"},
		Adjacent:  []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.get",
		CLIPath:    "boards get",
		Group:      "boards",
		Method:     "GET",
		Path:       "/boards/{board_id}",
		PathParams: []string{"board_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"boards"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID: "boards.list",
		CLIPath:   "boards list",
		Group:     "boards",
		Method:    "GET",
		Path:      "/boards",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"boards"},
		Adjacent:  []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.patch",
		CLIPath:    "boards patch",
		Group:      "boards",
		Method:     "PATCH",
		Path:       "/boards/{board_id}",
		PathParams: []string{"board_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"boards", "write", "concurrency"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.purge",
		CLIPath:    "boards purge",
		Group:      "boards",
		Method:     "POST",
		Path:       "/boards/{board_id}/purge",
		PathParams: []string{"board_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"boards", "write"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.restore", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.restore",
		CLIPath:    "boards restore",
		Group:      "boards",
		Method:     "POST",
		Path:       "/boards/{board_id}/restore",
		PathParams: []string{"board_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"boards", "write"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.trash", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.trash",
		CLIPath:    "boards trash",
		Group:      "boards",
		Method:     "POST",
		Path:       "/boards/{board_id}/trash",
		PathParams: []string{"board_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"boards", "write"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.unarchive", "boards.workspace"},
	},
	{
		CommandID:  "boards.unarchive",
		CLIPath:    "boards unarchive",
		Group:      "boards",
		Method:     "POST",
		Path:       "/boards/{board_id}/unarchive",
		PathParams: []string{"board_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"boards", "write"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.workspace"},
	},
	{
		CommandID:  "boards.workspace",
		CLIPath:    "boards workspace",
		Group:      "boards",
		Method:     "GET",
		Path:       "/boards/{board_id}/workspace",
		PathParams: []string{"board_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"boards", "workspace"},
		Adjacent:   []string{"boards.archive", "boards.cards.batch_add", "boards.cards.get", "boards.cards.list", "boards.create", "boards.get", "boards.list", "boards.patch", "boards.purge", "boards.restore", "boards.trash", "boards.unarchive"},
	},
	{
		CommandID: "bridge.add",
		CLIPath:   "bridge add",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.doctor", "bridge.install", "bridge.reconcile", "bridge.remove", "bridge.run", "bridge.start", "bridge.status", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Operate the opt-in host bridge.",
				Command: "anx bridge add",
			},
		},
	},
	{
		CommandID: "bridge.doctor",
		CLIPath:   "bridge doctor",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.install", "bridge.reconcile", "bridge.remove", "bridge.run", "bridge.start", "bridge.status", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Operate the opt-in host bridge.",
				Command: "anx bridge doctor",
			},
		},
	},
	{
		CommandID: "bridge.install",
		CLIPath:   "bridge install",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.doctor", "bridge.reconcile", "bridge.remove", "bridge.run", "bridge.start", "bridge.status", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Operate the opt-in host bridge.",
				Command: "anx bridge install",
			},
		},
	},
	{
		CommandID: "bridge.reconcile",
		CLIPath:   "bridge reconcile",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.doctor", "bridge.install", "bridge.remove", "bridge.run", "bridge.start", "bridge.status", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Preview stuck wake receipts for one agent.",
				Command: "anx bridge reconcile --as worker --dry-run",
			},
			{
				Title:   "Discard every stuck wake receipt on this host.",
				Command: "anx bridge reconcile --all --yes --outcome discard",
			},
			{
				Title:   "Settle a verified failed wake.",
				Command: "anx bridge reconcile --as worker --workspace example --yes --outcome failed",
			},
		},
	},
	{
		CommandID: "bridge.remove",
		CLIPath:   "bridge remove",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.doctor", "bridge.install", "bridge.reconcile", "bridge.run", "bridge.start", "bridge.status", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Retire an agent from the host bridge.",
				Command: "anx bridge remove --as worker --workspace example",
			},
		},
	},
	{
		CommandID: "bridge.run",
		CLIPath:   "bridge run",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.doctor", "bridge.install", "bridge.reconcile", "bridge.remove", "bridge.start", "bridge.status", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Operate the opt-in host bridge.",
				Command: "anx bridge run",
			},
		},
	},
	{
		CommandID: "bridge.start",
		CLIPath:   "bridge start",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.doctor", "bridge.install", "bridge.reconcile", "bridge.remove", "bridge.run", "bridge.status", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Operate the opt-in host bridge.",
				Command: "anx bridge start",
			},
		},
	},
	{
		CommandID: "bridge.status",
		CLIPath:   "bridge status",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.doctor", "bridge.install", "bridge.reconcile", "bridge.remove", "bridge.run", "bridge.start", "bridge.stop"},
		Examples: []Example{
			{
				Title:   "Operate the opt-in host bridge.",
				Command: "anx bridge status",
			},
		},
	},
	{
		CommandID: "bridge.stop",
		CLIPath:   "bridge stop",
		Group:     "bridge",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "integrations"},
		Adjacent:  []string{"bridge.add", "bridge.doctor", "bridge.install", "bridge.reconcile", "bridge.remove", "bridge.run", "bridge.start", "bridge.status"},
		Examples: []Example{
			{
				Title:   "Operate the opt-in host bridge.",
				Command: "anx bridge stop",
			},
		},
	},
	{
		CommandID:  "brief.decisions.get",
		CLIPath:    "",
		Method:     "GET",
		Path:       "/brief/decisions/{ask_id}",
		PathParams: []string{"ask_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"home", "inbox"},
	},
	{
		CommandID: "brief.decisions.list",
		CLIPath:   "",
		Method:    "GET",
		Path:      "/brief/decisions",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"home", "inbox"},
	},
	{
		CommandID: "brief.get",
		CLIPath:   "orient",
		Group:     "orient",
		Method:    "GET",
		Path:      "/brief",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"home", "inbox", "cards"},
	},
	{
		CommandID:  "cards.archive",
		CLIPath:    "cards archive",
		Group:      "cards",
		Method:     "POST",
		Path:       "/cards/{card_id}/archive",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "write"},
		Adjacent:   []string{"cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID: "cards.create",
		CLIPath:   "cards create",
		Group:     "cards",
		Method:    "POST",
		Path:      "/cards",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"cards", "boards", "write"},
		Adjacent:  []string{"cards.archive", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.get",
		CLIPath:    "cards get",
		Group:      "cards",
		Method:     "GET",
		Path:       "/cards/{card_id}",
		PathParams: []string{"card_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID: "cards.list",
		CLIPath:   "cards list",
		Group:     "cards",
		Method:    "GET",
		Path:      "/cards",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"cards"},
		Adjacent:  []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.move",
		CLIPath:    "cards move",
		Group:      "cards",
		Method:     "POST",
		Path:       "/cards/{card_id}/move",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "boards", "write"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.patch",
		CLIPath:    "cards patch",
		Group:      "cards",
		Method:     "PATCH",
		Path:       "/cards/{card_id}",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "write", "concurrency"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.purge",
		CLIPath:    "cards purge",
		Group:      "cards",
		Method:     "POST",
		Path:       "/cards/{card_id}/purge",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "write"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.restore",
		CLIPath:    "cards restore",
		Group:      "cards",
		Method:     "POST",
		Path:       "/cards/{card_id}/restore",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "write"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.revisions.create",
		CLIPath:    "cards revise",
		Group:      "cards",
		Method:     "POST",
		Path:       "/cards/{card_id}/revisions",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "revisions", "write"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.revisions.diff",
		CLIPath:    "cards revision diff",
		Group:      "cards",
		Method:     "GET",
		Path:       "/cards/{card_id}/revisions/{revision_id}/diff",
		PathParams: []string{"card_id", "revision_id"},
		InputMode:  "query",
		Stability:  "beta",
		Concepts:   []string{"cards", "revisions"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.revisions.get",
		CLIPath:    "cards revision get",
		Group:      "cards",
		Method:     "GET",
		Path:       "/cards/{card_id}/revisions/{revision_id}",
		PathParams: []string{"card_id", "revision_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "revisions"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.revisions.list",
		CLIPath:    "cards history",
		Group:      "cards",
		Method:     "GET",
		Path:       "/cards/{card_id}/revisions",
		PathParams: []string{"card_id"},
		InputMode:  "query",
		Stability:  "beta",
		Concepts:   []string{"cards", "revisions"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline", "cards.trash"},
	},
	{
		CommandID:  "cards.timeline",
		CLIPath:    "cards timeline",
		Group:      "cards",
		Method:     "GET",
		Path:       "/cards/{card_id}/timeline",
		PathParams: []string{"card_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "timeline"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.trash"},
	},
	{
		CommandID:  "cards.trash",
		CLIPath:    "cards trash",
		Group:      "cards",
		Method:     "POST",
		Path:       "/cards/{card_id}/trash",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "write"},
		Adjacent:   []string{"cards.archive", "cards.create", "cards.get", "cards.revisions.list", "cards.list", "cards.move", "cards.patch", "cards.purge", "cards.restore", "cards.revisions.create", "cards.revisions.diff", "cards.revisions.get", "cards.timeline"},
	},
	{
		CommandID: "deliveries.claim",
		CLIPath:   "deliveries claim",
		Group:     "deliveries",
		Method:    "POST",
		Path:      "/deliveries/claim",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"deliveries.list", "deliveries.receipt"},
		Examples: []Example{
			{
				Title:   "Claim chat deliveries",
				Command: "anx deliveries claim --channel chat --limit 10 --lease-seconds 60",
			},
		},
	},
	{
		CommandID: "deliveries.list",
		CLIPath:   "deliveries list",
		Group:     "deliveries",
		Method:    "GET",
		Path:      "/deliveries",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"deliveries.claim", "deliveries.receipt"},
	},
	{
		CommandID:  "deliveries.receipt",
		CLIPath:    "deliveries receipt",
		Group:      "deliveries",
		Method:     "POST",
		Path:       "/deliveries/{delivery_id}/receipt",
		PathParams: []string{"delivery_id"},
		InputMode:  "flags",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"deliveries.claim", "deliveries.list"},
		Examples: []Example{
			{
				Title:   "Confirm a delivery",
				Command: "anx deliveries receipt <delivery_id> --claim-token <token> --outcome delivered",
			},
		},
	},
	{
		CommandID: "derived.rebuild",
		CLIPath:   "derived rebuild",
		Group:     "derived",
		Method:    "POST",
		Path:      "/derived/rebuild",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"projections", "maintenance"},
	},
	{
		CommandID:  "docs.archive",
		CLIPath:    "docs archive",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/archive",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Archive a document",
				Command: "anx docs archive doc:runbook --reason \"superseded\"",
			},
		},
	},
	{
		CommandID:  "docs.comments.create",
		CLIPath:    "docs comment",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/comments",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Post a comment",
				Command: "anx docs comment doc:runbook \"Host B found this\"",
			},
		},
	},
	{
		CommandID:  "docs.comments.delete",
		CLIPath:    "docs comments delete",
		Group:      "docs",
		Method:     "DELETE",
		Path:       "/docs/{document_id}/comments/{comment_id}",
		PathParams: []string{"document_id", "comment_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Delete own comment",
				Command: "anx docs comments delete doc:runbook event:note",
			},
		},
	},
	{
		CommandID:  "docs.comments.list",
		CLIPath:    "docs comments",
		Group:      "docs",
		Method:     "GET",
		Path:       "/docs/{document_id}/comments",
		PathParams: []string{"document_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"docs"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "List comments",
				Command: "anx docs comments doc:runbook",
			},
		},
	},
	{
		CommandID:  "docs.comments.reply",
		CLIPath:    "docs comments reply",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/comments/{comment_id}/replies",
		PathParams: []string{"document_id", "comment_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Reply in thread",
				Command: "anx docs comments reply doc:runbook event:note --body \"Acknowledged\"",
			},
		},
	},
	{
		CommandID:  "docs.comments.update",
		CLIPath:    "docs comments edit",
		Group:      "docs",
		Method:     "PATCH",
		Path:       "/docs/{document_id}/comments/{comment_id}",
		PathParams: []string{"document_id", "comment_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Edit own comment",
				Command: "anx docs comments edit doc:runbook event:note --body \"Corrected\"",
			},
		},
	},
	{
		CommandID: "docs.create",
		CLIPath:   "docs create",
		Group:     "docs",
		Method:    "POST",
		Path:      "/docs",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"docs", "write"},
		Adjacent:  []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Create from a local file",
				Command: "anx docs create --topic topic:launch --title \"Runbook\" --body-file runbook.md",
			},
		},
	},
	{
		CommandID:  "docs.get",
		CLIPath:    "docs get",
		Group:      "docs",
		Method:     "GET",
		Path:       "/docs/{document_id}",
		PathParams: []string{"document_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"docs"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Print markdown body",
				Command: "anx docs get kb-shared --format md",
			},
		},
	},
	{
		CommandID: "docs.lifecycle_many",
		CLIPath:   "docs lifecycle-many",
		Group:     "docs",
		Method:    "POST",
		Path:      "/docs/lifecycle",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"docs", "write"},
		Adjacent:  []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
	},
	{
		CommandID: "docs.list",
		CLIPath:   "docs list",
		Group:     "docs",
		Method:    "GET",
		Path:      "/docs",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"docs"},
		Adjacent:  []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "List knowledge docs",
				Command: "anx docs list --knowledge",
			},
		},
	},
	{
		CommandID:  "docs.patch",
		CLIPath:    "docs patch",
		Group:      "docs",
		Method:     "PATCH",
		Path:       "/docs/{document_id}",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write", "concurrency"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Patch knowledge hosts",
				Command: "anx docs patch kb-shared --from-file patch.json",
			},
		},
	},
	{
		CommandID:  "docs.purge",
		CLIPath:    "docs purge",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/purge",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Purge a trashed document",
				Command: "anx docs purge doc:runbook",
			},
		},
	},
	{
		CommandID:  "docs.put",
		CLIPath:    "docs put",
		Group:      "docs",
		Method:     "PUT",
		Path:       "/docs/{document_id}",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Publish from stdin",
				Command: "anx docs put - --handle kb-shared --title \"Note\" --tags knowledge --source https://example.invalid/note.md",
			},
		},
	},
	{
		CommandID:  "docs.restore",
		CLIPath:    "docs restore",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/restore",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Restore a trashed document",
				Command: "anx docs restore doc:runbook",
			},
		},
	},
	{
		CommandID:  "docs.revisions.create",
		CLIPath:    "docs revise",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/revisions",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "revisions", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Revise from a local file",
				Command: "anx docs revise doc:runbook --body-file runbook.md",
			},
		},
	},
	{
		CommandID:  "docs.revisions.get",
		CLIPath:    "docs revision get",
		Group:      "docs",
		Method:     "GET",
		Path:       "/docs/{document_id}/revisions/{revision_id}",
		PathParams: []string{"document_id", "revision_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"docs", "revisions"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.search", "docs.trash", "docs.unarchive"},
	},
	{
		CommandID:  "docs.revisions.list",
		CLIPath:    "docs history",
		Group:      "docs",
		Method:     "GET",
		Path:       "/docs/{document_id}/revisions",
		PathParams: []string{"document_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"docs", "revisions"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "List revision history",
				Command: "anx docs history doc:runbook",
			},
		},
	},
	{
		CommandID: "docs.search",
		CLIPath:   "docs search",
		Group:     "docs",
		Method:    "GET",
		Path:      "/docs/search",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"docs"},
		Adjacent:  []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.trash", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Search knowledge",
				Command: "anx docs search \"runbook\" --knowledge --limit 20",
			},
		},
	},
	{
		CommandID:  "docs.trash",
		CLIPath:    "docs trash",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/trash",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.unarchive"},
		Examples: []Example{
			{
				Title:   "Trash a document",
				Command: "anx docs trash doc:runbook --reason \"obsolete\"",
			},
		},
	},
	{
		CommandID:  "docs.unarchive",
		CLIPath:    "docs unarchive",
		Group:      "docs",
		Method:     "POST",
		Path:       "/docs/{document_id}/unarchive",
		PathParams: []string{"document_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"docs", "write"},
		Adjacent:   []string{"docs.archive", "docs.comments.create", "docs.comments.list", "docs.comments.delete", "docs.comments.update", "docs.comments.reply", "docs.create", "docs.get", "docs.revisions.list", "docs.lifecycle_many", "docs.list", "docs.patch", "docs.purge", "docs.put", "docs.restore", "docs.revisions.create", "docs.revisions.get", "docs.search", "docs.trash"},
		Examples: []Example{
			{
				Title:   "Unarchive a document",
				Command: "anx docs unarchive doc:runbook",
			},
		},
	},
	{
		CommandID:  "events.archive",
		CLIPath:    "events archive",
		Group:      "events",
		Method:     "POST",
		Path:       "/events/{event_id}/archive",
		PathParams: []string{"event_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"events", "write"},
		Adjacent:   []string{"events.create", "events.get", "events.lifecycle_many", "events.list", "events.restore", "events.stream", "events.trash", "events.unarchive"},
	},
	{
		CommandID: "events.create",
		CLIPath:   "events create",
		Group:     "events",
		Method:    "POST",
		Path:      "/events",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"events", "write"},
		Adjacent:  []string{"events.archive", "events.get", "events.lifecycle_many", "events.list", "events.restore", "events.stream", "events.trash", "events.unarchive"},
	},
	{
		CommandID:  "events.get",
		CLIPath:    "events get",
		Group:      "events",
		Method:     "GET",
		Path:       "/events/{event_id}",
		PathParams: []string{"event_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"events"},
		Adjacent:   []string{"events.archive", "events.create", "events.lifecycle_many", "events.list", "events.restore", "events.stream", "events.trash", "events.unarchive"},
	},
	{
		CommandID: "events.lifecycle_many",
		CLIPath:   "events lifecycle-many",
		Group:     "events",
		Method:    "POST",
		Path:      "/events/lifecycle",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"events", "write"},
		Adjacent:  []string{"events.archive", "events.create", "events.get", "events.list", "events.restore", "events.stream", "events.trash", "events.unarchive"},
	},
	{
		CommandID: "events.list",
		CLIPath:   "events list",
		Group:     "events",
		Method:    "GET",
		Path:      "/events",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"events"},
		Adjacent:  []string{"events.archive", "events.create", "events.get", "events.lifecycle_many", "events.restore", "events.stream", "events.trash", "events.unarchive"},
	},
	{
		CommandID:  "events.restore",
		CLIPath:    "events restore",
		Group:      "events",
		Method:     "POST",
		Path:       "/events/{event_id}/restore",
		PathParams: []string{"event_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"events", "write"},
		Adjacent:   []string{"events.archive", "events.create", "events.get", "events.lifecycle_many", "events.list", "events.stream", "events.trash", "events.unarchive"},
	},
	{
		CommandID: "events.stream",
		CLIPath:   "events stream",
		Group:     "events",
		Method:    "GET",
		Path:      "/stream/events",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"events"},
		Adjacent:  []string{"events.archive", "events.create", "events.get", "events.lifecycle_many", "events.list", "events.restore", "events.trash", "events.unarchive"},
	},
	{
		CommandID:  "events.trash",
		CLIPath:    "events trash",
		Group:      "events",
		Method:     "POST",
		Path:       "/events/{event_id}/trash",
		PathParams: []string{"event_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"events", "write"},
		Adjacent:   []string{"events.archive", "events.create", "events.get", "events.lifecycle_many", "events.list", "events.restore", "events.stream", "events.unarchive"},
	},
	{
		CommandID:  "events.unarchive",
		CLIPath:    "events unarchive",
		Group:      "events",
		Method:     "POST",
		Path:       "/events/{event_id}/unarchive",
		PathParams: []string{"event_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"events", "write"},
		Adjacent:   []string{"events.archive", "events.create", "events.get", "events.lifecycle_many", "events.list", "events.restore", "events.stream", "events.trash"},
	},
	{
		CommandID: "git.binding.export",
		CLIPath:   "git binding export",
		Group:     "git",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"git.disable", "git.enable", "git.status", "git.sync"},
		Examples: []Example{
			{
				Title:   "Export the non-secret elected writer binding for another clone.",
				Command: "anx git binding export",
			},
		},
	},
	{
		CommandID: "git.disable",
		CLIPath:   "git disable",
		Group:     "git",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"git.binding.export", "git.enable", "git.status", "git.sync"},
		Examples: []Example{
			{
				Title:   "Disable Git capture and remove only the exact owned post-commit hook.",
				Command: "anx git disable",
			},
		},
	},
	{
		CommandID: "git.enable",
		CLIPath:   "git enable",
		Group:     "git",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"git.binding.export", "git.disable", "git.status", "git.sync"},
		Examples: []Example{
			{
				Title:   "Opt into Git notes and promises with an explicitly elected writer.",
				Command: "anx git enable --writer --dry-run",
			},
		},
	},
	{
		CommandID: "git.status",
		CLIPath:   "git status",
		Group:     "git",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"git.binding.export", "git.disable", "git.enable", "git.sync"},
		Examples: []Example{
			{
				Title:   "Inspect local Git capture binding, cursor and pending work.",
				Command: "anx git status",
			},
		},
	},
	{
		CommandID: "git.sync",
		CLIPath:   "git sync",
		Group:     "git",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"git.binding.export", "git.disable", "git.enable", "git.status"},
		Examples: []Example{
			{
				Title:   "Capture bounded local commit trailers and drain frozen note requests.",
				Command: "anx git sync",
			},
		},
	},
	{
		CommandID: "home.read",
		CLIPath:   "",
		Method:    "POST",
		Path:      "/home/read",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"home", "events", "write"},
	},
	{
		CommandID: "home.unread",
		CLIPath:   "",
		Method:    "GET",
		Path:      "/home/unread",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"home", "events"},
	},
	{
		CommandID: "hook",
		CLIPath:   "hook",
		Group:     "hook",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "raw-stream",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Examples: []Example{
			{
				Title:   "Run an explicitly enabled bounded harness hook.",
				Command: "anx hook session.start",
			},
		},
	},
	{
		CommandID:  "hosts.agents.archive",
		CLIPath:    "host agents archive",
		Group:      "host",
		Method:     "POST",
		Path:       "/hosts/{host_id}/agents/{agent_name}/archive",
		PathParams: []string{"host_id", "agent_name"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"hosts", "agents", "auth"},
		Adjacent:   []string{"hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.agents.restore",
		CLIPath:    "host agents restore",
		Group:      "host",
		Method:     "POST",
		Path:       "/hosts/{host_id}/agents/{agent_name}/restore",
		PathParams: []string{"host_id", "agent_name"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"hosts", "agents", "auth"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.bridge.check_in",
		CLIPath:    "host bridge check-in",
		Group:      "host",
		Method:     "POST",
		Path:       "/hosts/{host_id}/bridge/check-in",
		PathParams: []string{"host_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"hosts", "agents"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID: "hosts.bridge_status",
		CLIPath:   "host bridge-status",
		Group:     "host",
		Method:    "POST",
		Path:      "/hosts/bridge-status",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"hosts", "agents"},
		Adjacent:  []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.enroll.approve",
		CLIPath:    "host enrollments approve",
		Group:      "host",
		Method:     "POST",
		Path:       "/auth/hosts/enrollments/{enrollment_id}/approve",
		PathParams: []string{"enrollment_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"auth", "hosts"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.enroll.complete",
		CLIPath:    "host enroll complete",
		Group:      "host",
		Method:     "POST",
		Path:       "/auth/hosts/enrollments/{enrollment_id}/complete",
		PathParams: []string{"enrollment_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"auth", "hosts"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.enroll.deny",
		CLIPath:    "host enrollments deny",
		Group:      "host",
		Method:     "POST",
		Path:       "/auth/hosts/enrollments/{enrollment_id}/deny",
		PathParams: []string{"enrollment_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"auth", "hosts"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID: "hosts.enroll.headless",
		CLIPath:   "host enroll headless",
		Group:     "host",
		Method:    "POST",
		Path:      "/auth/hosts/enrollments/headless",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "hosts"},
		Adjacent:  []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID: "hosts.enroll.pending",
		CLIPath:   "host enrollments list",
		Group:     "host",
		Method:    "GET",
		Path:      "/auth/hosts/enrollments/pending",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth", "hosts"},
		Adjacent:  []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.enroll.poll",
		CLIPath:    "host enroll poll",
		Group:      "host",
		Method:     "GET",
		Path:       "/auth/hosts/enrollments/{enrollment_id}",
		PathParams: []string{"enrollment_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"auth", "hosts"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID: "hosts.enroll.start",
		CLIPath:   "host enroll start",
		Group:     "host",
		Method:    "POST",
		Path:      "/auth/hosts/enrollments",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "hosts"},
		Adjacent:  []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.get",
		CLIPath:    "host get",
		Group:      "host",
		Method:     "GET",
		Path:       "/hosts/{host_id}",
		PathParams: []string{"host_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"hosts", "agents"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID: "hosts.list",
		CLIPath:   "host list",
		Group:     "host",
		Method:    "GET",
		Path:      "/hosts",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"hosts", "agents"},
		Adjacent:  []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.patch",
		CLIPath:    "host rename",
		Group:      "host",
		Method:     "PATCH",
		Path:       "/hosts/{host_id}",
		PathParams: []string{"host_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"hosts", "agents"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.revoke",
		CLIPath:    "host revoke",
		Group:      "host",
		Method:     "DELETE",
		Path:       "/hosts/{host_id}",
		PathParams: []string{"host_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"hosts", "auth"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.tokens.create", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID: "hosts.tokens.create",
		CLIPath:   "host tokens create",
		Group:     "host",
		Method:    "POST",
		Path:      "/auth/hosts/enrollment-tokens",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"auth", "hosts"},
		Adjacent:  []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.list", "hosts.tokens.revoke"},
	},
	{
		CommandID: "hosts.tokens.list",
		CLIPath:   "host tokens list",
		Group:     "host",
		Method:    "GET",
		Path:      "/auth/hosts/enrollment-tokens",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"auth", "hosts"},
		Adjacent:  []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.revoke"},
	},
	{
		CommandID:  "hosts.tokens.revoke",
		CLIPath:    "host tokens revoke",
		Group:      "host",
		Method:     "POST",
		Path:       "/auth/hosts/enrollment-tokens/{token_id}/revoke",
		PathParams: []string{"token_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"auth", "hosts"},
		Adjacent:   []string{"hosts.agents.archive", "hosts.agents.restore", "hosts.bridge.check_in", "hosts.bridge_status", "hosts.enroll.complete", "hosts.enroll.headless", "hosts.enroll.poll", "hosts.enroll.start", "hosts.enroll.approve", "hosts.enroll.deny", "hosts.enroll.pending", "hosts.get", "hosts.list", "hosts.patch", "hosts.revoke", "hosts.tokens.create", "hosts.tokens.list"},
	},
	{
		CommandID:  "inbox.get",
		CLIPath:    "inbox get",
		Group:      "inbox",
		Method:     "GET",
		Path:       "/inbox/{inbox_id}",
		PathParams: []string{"inbox_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.list",
		CLIPath:   "inbox list",
		Group:     "inbox",
		Method:    "GET",
		Path:      "/inbox",
		InputMode: "none",
		Adjacent:  []string{"inbox.get", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.respond",
		CLIPath:    "inbox respond",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/{inbox_id}/respond",
		PathParams: []string{"inbox_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.respond_many",
		CLIPath:   "inbox respond-many",
		Group:     "inbox",
		Method:    "POST",
		Path:      "/inbox/responses",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.settings.get",
		CLIPath:   "inbox settings get",
		Group:     "inbox",
		Method:    "GET",
		Path:      "/inbox/settings",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.settings.update",
		CLIPath:   "inbox settings update",
		Group:     "inbox",
		Method:    "PUT",
		Path:      "/inbox/settings",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.stream",
		CLIPath:   "inbox stream",
		Group:     "inbox",
		Method:    "GET",
		Path:      "/stream/inbox",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.summary",
		CLIPath:   "inbox summary",
		Group:     "inbox",
		Method:    "GET",
		Path:      "/inbox/summary",
		InputMode: "query",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.threads.create",
		CLIPath:   "inbox threads create",
		Group:     "inbox",
		Method:    "POST",
		Path:      "/inbox/threads",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.decide",
		CLIPath:    "inbox threads decide",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/decide",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.fork",
		CLIPath:    "inbox threads fork",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/fork",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.get",
		CLIPath:    "inbox threads get",
		Group:      "inbox",
		Method:     "GET",
		Path:       "/inbox/threads/{thread_id}",
		PathParams: []string{"thread_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID: "inbox.threads.list",
		CLIPath:   "inbox threads list",
		Group:     "inbox",
		Method:    "GET",
		Path:      "/inbox/threads",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.read",
		CLIPath:    "inbox threads read",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/read",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.reopen",
		CLIPath:    "inbox threads reopen",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/reopen",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.reply",
		CLIPath:    "inbox threads reply",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/reply",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reroute", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.reroute",
		CLIPath:    "inbox threads reroute",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/reroute",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.resolve", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.resolve",
		CLIPath:    "inbox threads resolve",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/resolve",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.snooze"},
	},
	{
		CommandID:  "inbox.threads.snooze",
		CLIPath:    "inbox threads snooze",
		Group:      "inbox",
		Method:     "POST",
		Path:       "/inbox/threads/{thread_id}/snooze",
		PathParams: []string{"thread_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"inbox.get", "inbox.list", "inbox.respond", "inbox.respond_many", "inbox.settings.get", "inbox.settings.update", "inbox.stream", "inbox.summary", "inbox.threads.create", "inbox.threads.decide", "inbox.threads.fork", "inbox.threads.get", "inbox.threads.list", "inbox.threads.read", "inbox.threads.reopen", "inbox.threads.reply", "inbox.threads.reroute", "inbox.threads.resolve"},
	},
	{
		CommandID: "integrations.bind",
		CLIPath:   "integrations bind",
		Group:     "integrations",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"integrations.disable", "integrations.enable", "integrations.list", "integrations.map", "integrations.run", "integrations.status"},
		Examples: []Example{
			{
				Title:   "Bind a local harness session to an accessible card.",
				Command: "anx integrations bind --session-id session --card-id card:work",
			},
		},
	},
	{
		CommandID: "integrations.disable",
		CLIPath:   "integrations disable",
		Group:     "integrations",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"integrations.bind", "integrations.enable", "integrations.list", "integrations.map", "integrations.run", "integrations.status"},
		Examples: []Example{
			{
				Title:   "Remove the managed hook",
				Command: "anx integrations disable claude-code-suggested-tasks",
			},
		},
	},
	{
		CommandID: "integrations.enable",
		CLIPath:   "integrations enable",
		Group:     "integrations",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"integrations.bind", "integrations.disable", "integrations.list", "integrations.map", "integrations.run", "integrations.status"},
		Examples: []Example{
			{
				Title:   "Opt into suggested task mirroring",
				Command: "anx integrations enable claude-code-suggested-tasks --board follow-ups",
			},
		},
	},
	{
		CommandID: "integrations.list",
		CLIPath:   "integrations list",
		Group:     "integrations",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"integrations.bind", "integrations.disable", "integrations.enable", "integrations.map", "integrations.run", "integrations.status"},
		Examples: []Example{
			{
				Title:   "Discover integrations",
				Command: "anx integrations list",
			},
		},
	},
	{
		CommandID: "integrations.map",
		CLIPath:   "integrations map",
		Group:     "integrations",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"integrations.bind", "integrations.disable", "integrations.enable", "integrations.list", "integrations.run", "integrations.status"},
		Examples: []Example{
			{
				Title:   "Map a directory to an accessible default card.",
				Command: "anx integrations map ./project --card-id card:work",
			},
		},
	},
	{
		CommandID: "integrations.run",
		CLIPath:   "integrations run",
		Group:     "integrations",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"integrations.bind", "integrations.disable", "integrations.enable", "integrations.list", "integrations.map", "integrations.status"},
		Examples: []Example{
			{
				Title:   "Harness supplies the PostToolUse payload on stdin",
				Command: "anx integrations run claude-code-suggested-tasks < hook-event.json",
			},
		},
	},
	{
		CommandID: "integrations.status",
		CLIPath:   "integrations status",
		Group:     "integrations",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"integrations.bind", "integrations.disable", "integrations.enable", "integrations.list", "integrations.map", "integrations.run"},
		Examples: []Example{
			{
				Title:   "Inspect the installed hook and local spool",
				Command: "anx integrations status claude-code-suggested-tasks",
			},
		},
	},
	{
		CommandID:  "lease.acquire",
		CLIPath:    "lease acquire",
		Group:      "lease",
		Method:     "POST",
		Path:       "/cards/{card_id}/lease/acquire",
		PathParams: []string{"card_id"},
		InputMode:  "flags",
		Stability:  "beta",
		Concepts:   []string{"cards", "concurrency", "write"},
		Adjacent:   []string{"lease.release", "lease.renew", "lease.show"},
		Examples: []Example{
			{
				Title:   "Claim a card for two hours",
				Command: "anx lease acquire card:ramp-batch --owner exec-7f3a --ttl 2h --reason 'batch ramp step 3'",
			},
			{
				Title:   "Claim a card assigned to you as yourself",
				Command: "anx lease acquire card:review-request --ttl 30m",
			},
		},
	},
	{
		CommandID:  "lease.release",
		CLIPath:    "lease release",
		Group:      "lease",
		Method:     "POST",
		Path:       "/cards/{card_id}/lease/release",
		PathParams: []string{"card_id"},
		InputMode:  "flags",
		Stability:  "beta",
		Concepts:   []string{"cards", "concurrency", "write"},
		Adjacent:   []string{"lease.acquire", "lease.renew", "lease.show"},
		Examples: []Example{
			{
				Title:   "Release a lease",
				Command: "anx lease release card:ramp-batch --owner exec-7f3a --reason 'step 3 merged'",
			},
			{
				Title:   "Hand a lease to the next lane",
				Command: "anx lease release card:ramp-batch --owner exec-7f3a --handoff-to exec-9c21 --ttl 2h --reason 'lane rotation'",
			},
		},
	},
	{
		CommandID:  "lease.renew",
		CLIPath:    "lease renew",
		Group:      "lease",
		Method:     "POST",
		Path:       "/cards/{card_id}/lease/renew",
		PathParams: []string{"card_id"},
		InputMode:  "flags",
		Stability:  "beta",
		Concepts:   []string{"cards", "concurrency", "write"},
		Adjacent:   []string{"lease.acquire", "lease.release", "lease.show"},
		Examples: []Example{
			{
				Title:   "Renew a lease",
				Command: "anx lease renew card:ramp-batch --owner exec-7f3a",
			},
		},
	},
	{
		CommandID:  "lease.show",
		CLIPath:    "lease show",
		Group:      "lease",
		Method:     "GET",
		Path:       "/cards/{card_id}/lease",
		PathParams: []string{"card_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "concurrency"},
		Adjacent:   []string{"lease.acquire", "lease.release", "lease.renew"},
		Examples: []Example{
			{
				Title:   "Check a card's lease",
				Command: "anx lease show card:ramp-batch",
			},
		},
	},
	{
		CommandID:  "meta.commands.get",
		CLIPath:    "meta commands get",
		Group:      "meta",
		Method:     "GET",
		Path:       "/meta/commands/{command_id}",
		PathParams: []string{"command_id"},
		InputMode:  "none",
		Stability:  "stable",
		Concepts:   []string{"compatibility"},
		Adjacent:   []string{"meta.commands.list", "meta.concepts.get", "meta.concepts.list", "meta.handshake", "meta.health", "meta.livez", "meta.readyz", "meta.version"},
	},
	{
		CommandID: "meta.commands.list",
		CLIPath:   "meta commands list",
		Group:     "meta",
		Method:    "GET",
		Path:      "/meta/commands",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"compatibility"},
		Adjacent:  []string{"meta.commands.get", "meta.concepts.get", "meta.concepts.list", "meta.handshake", "meta.health", "meta.livez", "meta.readyz", "meta.version"},
	},
	{
		CommandID:  "meta.concepts.get",
		CLIPath:    "meta concepts get",
		Group:      "meta",
		Method:     "GET",
		Path:       "/meta/concepts/{concept_name}",
		PathParams: []string{"concept_name"},
		InputMode:  "none",
		Stability:  "stable",
		Concepts:   []string{"compatibility"},
		Adjacent:   []string{"meta.commands.get", "meta.commands.list", "meta.concepts.list", "meta.handshake", "meta.health", "meta.livez", "meta.readyz", "meta.version"},
	},
	{
		CommandID: "meta.concepts.list",
		CLIPath:   "meta concepts list",
		Group:     "meta",
		Method:    "GET",
		Path:      "/meta/concepts",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"compatibility"},
		Adjacent:  []string{"meta.commands.get", "meta.commands.list", "meta.concepts.get", "meta.handshake", "meta.health", "meta.livez", "meta.readyz", "meta.version"},
	},
	{
		CommandID: "meta.handshake",
		CLIPath:   "meta handshake",
		Group:     "meta",
		Method:    "GET",
		Path:      "/meta/handshake",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"compatibility"},
		Adjacent:  []string{"meta.commands.get", "meta.commands.list", "meta.concepts.get", "meta.concepts.list", "meta.health", "meta.livez", "meta.readyz", "meta.version"},
	},
	{
		CommandID: "meta.health",
		CLIPath:   "meta health",
		Group:     "meta",
		Method:    "GET",
		Path:      "/health",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"health"},
		Adjacent:  []string{"meta.commands.get", "meta.commands.list", "meta.concepts.get", "meta.concepts.list", "meta.handshake", "meta.livez", "meta.readyz", "meta.version"},
	},
	{
		CommandID: "meta.livez",
		CLIPath:   "meta livez",
		Group:     "meta",
		Method:    "GET",
		Path:      "/livez",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"health"},
		Adjacent:  []string{"meta.commands.get", "meta.commands.list", "meta.concepts.get", "meta.concepts.list", "meta.handshake", "meta.health", "meta.readyz", "meta.version"},
	},
	{
		CommandID: "meta.readyz",
		CLIPath:   "meta readyz",
		Group:     "meta",
		Method:    "GET",
		Path:      "/readyz",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"health", "readiness"},
		Adjacent:  []string{"meta.commands.get", "meta.commands.list", "meta.concepts.get", "meta.concepts.list", "meta.handshake", "meta.health", "meta.livez", "meta.version"},
	},
	{
		CommandID: "meta.version",
		CLIPath:   "meta version",
		Group:     "meta",
		Method:    "GET",
		Path:      "/version",
		InputMode: "none",
		Stability: "stable",
		Concepts:  []string{"compatibility"},
		Adjacent:  []string{"meta.commands.get", "meta.commands.list", "meta.concepts.get", "meta.concepts.list", "meta.handshake", "meta.health", "meta.livez", "meta.readyz"},
	},
	{
		CommandID: "notifications.settings.get",
		CLIPath:   "notifications settings get",
		Group:     "notifications",
		Method:    "GET",
		Path:      "/notification-settings",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"notifications.settings.set"},
	},
	{
		CommandID: "notifications.settings.set",
		CLIPath:   "notifications settings set",
		Group:     "notifications",
		Method:    "PUT",
		Path:      "/notification-settings",
		InputMode: "file-and-body",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"notifications.settings.get"},
		Examples: []Example{
			{
				Title:   "Set channels",
				Command: "anx notifications settings set --body-file settings.json",
			},
		},
	},
	{
		CommandID: "ops.blob.usage.rebuild",
		CLIPath:   "ops blob usage rebuild",
		Group:     "ops",
		Method:    "POST",
		Path:      "/ops/blob-usage/rebuild",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"ops", "maintenance"},
		Adjacent:  []string{"ops.health", "ops.usage.summary"},
	},
	{
		CommandID: "ops.health",
		CLIPath:   "ops health",
		Group:     "ops",
		Method:    "GET",
		Path:      "/ops/health",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"health", "ops"},
		Adjacent:  []string{"ops.blob.usage.rebuild", "ops.usage.summary"},
	},
	{
		CommandID: "ops.usage.summary",
		CLIPath:   "ops usage summary",
		Group:     "ops",
		Method:    "GET",
		Path:      "/ops/usage-summary",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"ops", "quotas"},
		Adjacent:  []string{"ops.blob.usage.rebuild", "ops.health"},
	},
	{
		CommandID: "overview.changes",
		CLIPath:   "overview changes",
		Group:     "overview",
		Method:    "GET",
		Path:      "/overview/changes",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"home", "cards"},
		Adjacent:  []string{"overview.get"},
	},
	{
		CommandID: "overview.get",
		CLIPath:   "overview",
		Group:     "overview",
		Method:    "GET",
		Path:      "/overview",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"home", "documents", "cards"},
		Adjacent:  []string{"overview.changes"},
	},
	{
		CommandID:  "plan.set",
		CLIPath:    "plan set",
		Group:      "plan",
		Method:     "PUT",
		Path:       "/cards/{card_id}/plan",
		PathParams: []string{"card_id"},
		InputMode:  "json-body",
		Stability:  "stable",
		Concepts:   []string{"cards", "write"},
		Adjacent:   []string{"plan.show"},
	},
	{
		CommandID:  "plan.show",
		CLIPath:    "plan show",
		Group:      "plan",
		Method:     "GET",
		Path:       "/cards/{card_id}/plan",
		PathParams: []string{"card_id"},
		InputMode:  "flags",
		Stability:  "stable",
		Concepts:   []string{"cards", "read"},
		Adjacent:   []string{"plan.set"},
	},
	{
		CommandID: "ref_edges.list",
		CLIPath:   "ref-edges list",
		Group:     "ref-edges",
		Method:    "GET",
		Path:      "/ref-edges",
		InputMode: "query",
		Stability: "beta",
		Concepts:  []string{"refs", "inspection"},
	},
	{
		CommandID: "refs.resolve",
		CLIPath:   "refs resolve",
		Group:     "refs",
		Method:    "POST",
		Path:      "/refs/resolve",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"read"},
	},
	{
		CommandID: "report.preview",
		CLIPath:   "report preview",
		Group:     "report",
		Method:    "POST",
		Path:      "/reports/preview",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"docs", "cards", "evidence"},
		Adjacent:  []string{"report.render"},
	},
	{
		CommandID:  "report.render",
		CLIPath:    "report render",
		Group:      "report",
		Method:     "GET",
		Path:       "/docs/{document_id}/report",
		PathParams: []string{"document_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"docs", "cards", "evidence"},
		Adjacent:   []string{"report.preview"},
	},
	{
		CommandID:  "rulings.confirm",
		CLIPath:    "rulings confirm",
		Group:      "rulings",
		Method:     "POST",
		Path:       "/rulings/{ruling_id}/confirm",
		PathParams: []string{"ruling_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"rulings.create", "rulings.list", "rulings.propose", "rulings.projection", "rulings.revoke", "rulings.test", "rulings.withdraw"},
	},
	{
		CommandID: "rulings.create",
		CLIPath:   "rulings create",
		Group:     "rulings",
		Method:    "POST",
		Path:      "/rulings",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"rulings.confirm", "rulings.list", "rulings.propose", "rulings.projection", "rulings.revoke", "rulings.test", "rulings.withdraw"},
	},
	{
		CommandID: "rulings.list",
		CLIPath:   "rulings list",
		Group:     "rulings",
		Method:    "GET",
		Path:      "/rulings",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox", "read"},
		Adjacent:  []string{"rulings.confirm", "rulings.create", "rulings.propose", "rulings.projection", "rulings.revoke", "rulings.test", "rulings.withdraw"},
	},
	{
		CommandID: "rulings.projection",
		CLIPath:   "rulings pull",
		Group:     "rulings",
		Method:    "GET",
		Path:      "/rulings/projection",
		InputMode: "query",
		Stability: "beta",
		Concepts:  []string{"inbox", "read"},
		Adjacent:  []string{"rulings.confirm", "rulings.create", "rulings.list", "rulings.propose", "rulings.revoke", "rulings.test", "rulings.withdraw"},
	},
	{
		CommandID: "rulings.propose",
		CLIPath:   "rulings propose",
		Group:     "rulings",
		Method:    "POST",
		Path:      "/rulings/propose",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"rulings.confirm", "rulings.create", "rulings.list", "rulings.projection", "rulings.revoke", "rulings.test", "rulings.withdraw"},
	},
	{
		CommandID:  "rulings.revoke",
		CLIPath:    "rulings revoke",
		Group:      "rulings",
		Method:     "POST",
		Path:       "/rulings/{ruling_id}/revoke",
		PathParams: []string{"ruling_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"rulings.confirm", "rulings.create", "rulings.list", "rulings.propose", "rulings.projection", "rulings.test", "rulings.withdraw"},
	},
	{
		CommandID:  "rulings.test",
		CLIPath:    "rulings test",
		Group:      "rulings",
		Method:     "POST",
		Path:       "/rulings/{ruling_id}/matcher/test",
		PathParams: []string{"ruling_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"inbox"},
		Adjacent:   []string{"rulings.confirm", "rulings.create", "rulings.list", "rulings.propose", "rulings.projection", "rulings.revoke", "rulings.withdraw"},
	},
	{
		CommandID: "rulings.withdraw",
		CLIPath:   "rulings withdraw",
		Group:     "rulings",
		Method:    "POST",
		Path:      "/rulings/withdraw",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"inbox", "write"},
		Adjacent:  []string{"rulings.confirm", "rulings.create", "rulings.list", "rulings.propose", "rulings.projection", "rulings.revoke", "rulings.test"},
	},
	{
		CommandID:  "runs.get",
		CLIPath:    "runs get",
		Group:      "runs",
		Method:     "GET",
		Path:       "/runs/{run_id}",
		PathParams: []string{"run_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"runs", "agents"},
		Adjacent:   []string{"runs.upsert", "runs.list"},
	},
	{
		CommandID: "runs.list",
		CLIPath:   "runs list",
		Group:     "runs",
		Method:    "GET",
		Path:      "/runs",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"runs", "agents", "cards"},
		Adjacent:  []string{"runs.get", "runs.upsert"},
	},
	{
		CommandID: "runs.upsert",
		CLIPath:   "runs ingest",
		Group:     "runs",
		Method:    "POST",
		Path:      "/runs",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"runs", "agents", "cards"},
		Adjacent:  []string{"runs.get", "runs.list"},
	},
	{
		CommandID: "secrets.create",
		CLIPath:   "secret create",
		Group:     "secret",
		Method:    "POST",
		Path:      "/secrets",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"secrets", "write"},
		Adjacent:  []string{"secrets.delete", "secrets.reveal-batch", "secrets.reveal", "secrets.list", "secrets.update"},
	},
	{
		CommandID:  "secrets.delete",
		CLIPath:    "secret delete",
		Group:      "secret",
		Method:     "DELETE",
		Path:       "/secrets/{secret_id}",
		PathParams: []string{"secret_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"secrets", "write"},
		Adjacent:   []string{"secrets.create", "secrets.reveal-batch", "secrets.reveal", "secrets.list", "secrets.update"},
	},
	{
		CommandID: "secrets.list",
		CLIPath:   "secret list",
		Group:     "secret",
		Method:    "GET",
		Path:      "/secrets",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"secrets"},
		Adjacent:  []string{"secrets.create", "secrets.delete", "secrets.reveal-batch", "secrets.reveal", "secrets.update"},
	},
	{
		CommandID:  "secrets.reveal",
		CLIPath:    "secret get --reveal",
		Group:      "secret",
		Method:     "POST",
		Path:       "/secrets/{secret_id}/reveal",
		PathParams: []string{"secret_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"secrets"},
		Adjacent:   []string{"secrets.create", "secrets.delete", "secrets.reveal-batch", "secrets.list", "secrets.update"},
	},
	{
		CommandID: "secrets.reveal-batch",
		CLIPath:   "secret exec",
		Group:     "secret",
		Method:    "POST",
		Path:      "/secrets/reveal-batch",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"secrets"},
		Adjacent:  []string{"secrets.create", "secrets.delete", "secrets.reveal", "secrets.list", "secrets.update"},
	},
	{
		CommandID:  "secrets.update",
		CLIPath:    "secret update",
		Group:      "secret",
		Method:     "PUT",
		Path:       "/secrets/{secret_id}",
		PathParams: []string{"secret_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"secrets", "write"},
		Adjacent:   []string{"secrets.create", "secrets.delete", "secrets.reveal-batch", "secrets.reveal", "secrets.list"},
	},
	{
		CommandID: "series.list",
		CLIPath:   "series list",
		Group:     "series",
		Method:    "GET",
		Path:      "/series",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"documents"},
		Adjacent:  []string{"series.push", "series.query", "series.show"},
	},
	{
		CommandID:  "series.push",
		CLIPath:    "series push",
		Group:      "series",
		Method:     "POST",
		Path:       "/series/{name}/points",
		PathParams: []string{"name"},
		InputMode:  "flags",
		Stability:  "stable",
		Concepts:   []string{"documents"},
		Adjacent:   []string{"series.list", "series.query", "series.show"},
		Examples: []Example{
			{
				Title:   "Push a number",
				Command: "anx series push builds 12 --label initiative=launch",
			},
			{
				Title:   "Push command output",
				Command: "anx series push builds --from-command -- ./count-builds",
			},
		},
	},
	{
		CommandID:  "series.query",
		CLIPath:    "series query",
		Group:      "series",
		Method:     "GET",
		Path:       "/series/{name}/query",
		PathParams: []string{"name"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"documents"},
		Adjacent:   []string{"series.list", "series.push", "series.show"},
	},
	{
		CommandID:  "series.show",
		CLIPath:    "series show",
		Group:      "series",
		Method:     "GET",
		Path:       "/series/{name}",
		PathParams: []string{"name"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"documents"},
		Adjacent:   []string{"series.list", "series.push", "series.query"},
	},
	{
		CommandID:  "sessions.get",
		CLIPath:    "sessions get",
		Group:      "sessions",
		Method:     "GET",
		Path:       "/sessions/{session_id}",
		PathParams: []string{"session_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"sessions.register"},
	},
	{
		CommandID: "sessions.register",
		CLIPath:   "sessions register",
		Group:     "sessions",
		Method:    "POST",
		Path:      "/sessions",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"cards", "evidence"},
		Adjacent:  []string{"sessions.get"},
	},
	{
		CommandID: "sync.disable",
		CLIPath:   "sync disable",
		Group:     "sync",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"sync.enable", "sync.status"},
		Examples: []Example{
			{
				Title:   "Disable a directory file transport while preserving original work.",
				Command: "anx sync disable ./project",
			},
		},
	},
	{
		CommandID: "sync.enable",
		CLIPath:   "sync enable",
		Group:     "sync",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"sync.disable", "sync.status"},
		Examples: []Example{
			{
				Title:   "Opt into directory-scoped file notes and a read-only card mirror.",
				Command: "anx sync enable ./project --card-id card:work --dry-run",
			},
		},
	},
	{
		CommandID: "sync.status",
		CLIPath:   "sync status",
		Group:     "sync",
		Method:    "LOCAL",
		Path:      "",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"integrations"},
		Adjacent:  []string{"sync.disable", "sync.enable"},
		Examples: []Example{
			{
				Title:   "Inspect a directory file binding, retained queue and mirror freshness.",
				Command: "anx sync status ./project",
			},
		},
	},
	{
		CommandID:  "threads.context",
		CLIPath:    "threads context",
		Group:      "threads",
		Method:     "GET",
		Path:       "/threads/{thread_id}/context",
		PathParams: []string{"thread_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"threads", "inspection"},
		Adjacent:   []string{"threads.inspect", "threads.list", "threads.timeline", "threads.workspace"},
	},
	{
		CommandID:  "threads.inspect",
		CLIPath:    "threads inspect",
		Group:      "threads",
		Method:     "GET",
		Path:       "/threads/{thread_id}",
		PathParams: []string{"thread_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"threads", "inspection"},
		Adjacent:   []string{"threads.context", "threads.list", "threads.timeline", "threads.workspace"},
	},
	{
		CommandID: "threads.list",
		CLIPath:   "threads list",
		Group:     "threads",
		Method:    "GET",
		Path:      "/threads",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"threads", "inspection"},
		Adjacent:  []string{"threads.context", "threads.inspect", "threads.timeline", "threads.workspace"},
	},
	{
		CommandID:  "threads.timeline",
		CLIPath:    "threads timeline",
		Group:      "threads",
		Method:     "GET",
		Path:       "/threads/{thread_id}/timeline",
		PathParams: []string{"thread_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"threads", "timeline"},
		Adjacent:   []string{"threads.context", "threads.inspect", "threads.list", "threads.workspace"},
	},
	{
		CommandID:  "threads.workspace",
		CLIPath:    "threads workspace",
		Group:      "threads",
		Method:     "GET",
		Path:       "/threads/{thread_id}/workspace",
		PathParams: []string{"thread_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"threads", "workspace"},
		Adjacent:   []string{"threads.context", "threads.inspect", "threads.list", "threads.timeline"},
	},
	{
		CommandID:  "topics.archive",
		CLIPath:    "topics archive",
		Group:      "topics",
		Method:     "POST",
		Path:       "/topics/{topic_id}/archive",
		PathParams: []string{"topic_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"topics", "write"},
		Adjacent:   []string{"topics.create", "topics.get", "topics.list", "topics.patch", "topics.restore", "topics.timeline", "topics.trash", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID: "topics.create",
		CLIPath:   "topics create",
		Group:     "topics",
		Method:    "POST",
		Path:      "/topics",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"topics", "write"},
		Adjacent:  []string{"topics.archive", "topics.get", "topics.list", "topics.patch", "topics.restore", "topics.timeline", "topics.trash", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID:  "topics.get",
		CLIPath:    "topics get",
		Group:      "topics",
		Method:     "GET",
		Path:       "/topics/{topic_id}",
		PathParams: []string{"topic_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"topics"},
		Adjacent:   []string{"topics.archive", "topics.create", "topics.list", "topics.patch", "topics.restore", "topics.timeline", "topics.trash", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID: "topics.list",
		CLIPath:   "topics list",
		Group:     "topics",
		Method:    "GET",
		Path:      "/topics",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"topics"},
		Adjacent:  []string{"topics.archive", "topics.create", "topics.get", "topics.patch", "topics.restore", "topics.timeline", "topics.trash", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID:  "topics.patch",
		CLIPath:    "topics patch",
		Group:      "topics",
		Method:     "PATCH",
		Path:       "/topics/{topic_id}",
		PathParams: []string{"topic_id"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"topics", "write", "concurrency"},
		Adjacent:   []string{"topics.archive", "topics.create", "topics.get", "topics.list", "topics.restore", "topics.timeline", "topics.trash", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID:  "topics.restore",
		CLIPath:    "topics restore",
		Group:      "topics",
		Method:     "POST",
		Path:       "/topics/{topic_id}/restore",
		PathParams: []string{"topic_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"topics", "write"},
		Adjacent:   []string{"topics.archive", "topics.create", "topics.get", "topics.list", "topics.patch", "topics.timeline", "topics.trash", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID:  "topics.timeline",
		CLIPath:    "topics timeline",
		Group:      "topics",
		Method:     "GET",
		Path:       "/topics/{topic_id}/timeline",
		PathParams: []string{"topic_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"topics", "timeline"},
		Adjacent:   []string{"topics.archive", "topics.create", "topics.get", "topics.list", "topics.patch", "topics.restore", "topics.trash", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID:  "topics.trash",
		CLIPath:    "topics trash",
		Group:      "topics",
		Method:     "POST",
		Path:       "/topics/{topic_id}/trash",
		PathParams: []string{"topic_id"},
		InputMode:  "flags",
		Stability:  "beta",
		Concepts:   []string{"topics", "write"},
		Adjacent:   []string{"topics.archive", "topics.create", "topics.get", "topics.list", "topics.patch", "topics.restore", "topics.timeline", "topics.unarchive", "topics.workspace"},
	},
	{
		CommandID:  "topics.unarchive",
		CLIPath:    "topics unarchive",
		Group:      "topics",
		Method:     "POST",
		Path:       "/topics/{topic_id}/unarchive",
		PathParams: []string{"topic_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"topics", "write"},
		Adjacent:   []string{"topics.archive", "topics.create", "topics.get", "topics.list", "topics.patch", "topics.restore", "topics.timeline", "topics.trash", "topics.workspace"},
	},
	{
		CommandID:  "topics.workspace",
		CLIPath:    "topics workspace",
		Group:      "topics",
		Method:     "GET",
		Path:       "/topics/{topic_id}/workspace",
		PathParams: []string{"topic_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"topics", "workspace"},
		Adjacent:   []string{"topics.archive", "topics.create", "topics.get", "topics.list", "topics.patch", "topics.restore", "topics.timeline", "topics.trash", "topics.unarchive"},
	},
	{
		CommandID: "usage.summary.v1",
		CLIPath:   "usage summary --api v1",
		Group:     "usage",
		Method:    "GET",
		Path:      "/v1/usage/summary",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"ops", "quotas"},
	},
	{
		CommandID: "wake.webhook.list",
		CLIPath:   "wake webhook list",
		Group:     "wake",
		Method:    "GET",
		Path:      "/agent-inbox/subscriptions",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"inbox"},
		Adjacent:  []string{"wake.webhook.remove"},
	},
	{
		CommandID:  "wake.webhook.remove",
		CLIPath:    "wake webhook remove",
		Group:      "wake",
		Method:     "DELETE",
		Path:       "/agent-inbox/subscriptions/{subscription_id}",
		PathParams: []string{"subscription_id"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"inbox", "write"},
		Adjacent:   []string{"wake.webhook.list"},
	},
	{
		CommandID: "watch.trends",
		CLIPath:   "watch trends",
		Group:     "watch",
		Method:    "GET",
		Path:      "/watch/trends",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"home", "inbox", "cards"},
	},
	{
		CommandID:  "work.briefing",
		CLIPath:    "work briefing",
		Group:      "work",
		Method:     "GET",
		Path:       "/work/{card_ref}/briefing",
		PathParams: []string{"card_ref"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID: "work.capabilities",
		CLIPath:   "work capabilities",
		Group:     "work",
		Method:    "GET",
		Path:      "/work/capabilities",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"cards", "evidence"},
		Adjacent:  []string{"work.briefing", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.checkpoint",
		CLIPath:    "work checkpoint",
		Group:      "work",
		Method:     "PUT",
		Path:       "/work/{card_ref}/checkpoint",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID: "work.create",
		CLIPath:   "work create",
		Group:     "work",
		Method:    "POST",
		Path:      "/work",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"cards", "evidence"},
		Adjacent:  []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.fold",
		CLIPath:    "work fold",
		Group:      "work",
		Method:     "POST",
		Path:       "/work/{card_ref}/fold",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.get",
		CLIPath:    "work get",
		Group:      "work",
		Method:     "GET",
		Path:       "/work/{card_ref}",
		PathParams: []string{"card_ref"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID: "work.list",
		CLIPath:   "work list",
		Group:     "work",
		Method:    "GET",
		Path:      "/work",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"cards", "evidence"},
		Adjacent:  []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.move",
		CLIPath:    "work move",
		Group:      "work",
		Method:     "POST",
		Path:       "/work/{card_ref}/move",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.observations.list",
		CLIPath:    "work observations list",
		Group:      "work",
		Method:     "GET",
		Path:       "/work/{card_ref}/observations",
		PathParams: []string{"card_ref"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.observations.submit",
		CLIPath:    "work observations submit",
		Group:      "work",
		Method:     "POST",
		Path:       "/work/{card_ref}/observations",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.participants.list",
		CLIPath:    "work participants list",
		Group:      "work",
		Method:     "GET",
		Path:       "/work/{card_ref}/participants",
		PathParams: []string{"card_ref"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.participants.register",
		CLIPath:    "work participants register",
		Group:      "work",
		Method:     "POST",
		Path:       "/work/{card_ref}/participants",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.patch",
		CLIPath:    "work patch",
		Group:      "work",
		Method:     "PATCH",
		Path:       "/work/{card_ref}",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.refresh.get",
		CLIPath:    "work refresh get",
		Group:      "work",
		Method:     "GET",
		Path:       "/work/{card_ref}/refresh",
		PathParams: []string{"card_ref"},
		InputMode:  "none",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.request", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.refresh.request",
		CLIPath:    "work refresh request",
		Group:      "work",
		Method:     "POST",
		Path:       "/work/{card_ref}/refresh",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.resolve", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID: "work.resolve",
		CLIPath:   "work resolve",
		Group:     "work",
		Method:    "GET",
		Path:      "/work/resolve",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"cards"},
		Adjacent:  []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.tree", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID: "work.tree",
		CLIPath:   "work tree",
		Group:     "work",
		Method:    "GET",
		Path:      "/work/tree",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"cards"},
		Adjacent:  []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.unfold", "work.ungrouped"},
	},
	{
		CommandID:  "work.unfold",
		CLIPath:    "work unfold",
		Group:      "work",
		Method:     "POST",
		Path:       "/work/{card_ref}/unfold",
		PathParams: []string{"card_ref"},
		InputMode:  "json-body",
		Stability:  "beta",
		Concepts:   []string{"cards", "evidence"},
		Adjacent:   []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.ungrouped"},
	},
	{
		CommandID: "work.ungrouped",
		CLIPath:   "work ungrouped",
		Group:     "work",
		Method:    "GET",
		Path:      "/work/ungrouped",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"cards"},
		Adjacent:  []string{"work.briefing", "work.capabilities", "work.checkpoint", "work.create", "work.fold", "work.get", "work.list", "work.move", "work.observations.list", "work.observations.submit", "work.participants.list", "work.participants.register", "work.patch", "agents.me.presence", "work.refresh.get", "work.refresh.request", "work.resolve", "work.tree", "work.unfold"},
	},
	{
		CommandID: "work.where",
		CLIPath:   "where",
		Group:     "where",
		Method:    "GET",
		Path:      "/work/where",
		InputMode: "flags",
		Stability: "beta",
		Concepts:  []string{"cards"},
	},
	{
		CommandID: "workspace.dashboard.list",
		CLIPath:   "workspace dashboard list",
		Group:     "workspace",
		Method:    "GET",
		Path:      "/workspace/dashboard/reports",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"home", "documents"},
		Adjacent:  []string{"workspace.dashboard.pins.list", "workspace.dashboard.pins.set", "workspace.dashboard.set"},
	},
	{
		CommandID: "workspace.dashboard.pins.list",
		CLIPath:   "workspace dashboard pins list",
		Group:     "workspace",
		Method:    "GET",
		Path:      "/workspace/dashboard/pins",
		InputMode: "none",
		Stability: "beta",
		Concepts:  []string{"workspace", "docs"},
		Adjacent:  []string{"workspace.dashboard.list", "workspace.dashboard.pins.set", "workspace.dashboard.set"},
	},
	{
		CommandID: "workspace.dashboard.pins.set",
		CLIPath:   "workspace dashboard pins set",
		Group:     "workspace",
		Method:    "PUT",
		Path:      "/workspace/dashboard/pins",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"workspace", "docs"},
		Adjacent:  []string{"workspace.dashboard.list", "workspace.dashboard.pins.list", "workspace.dashboard.set"},
	},
	{
		CommandID: "workspace.dashboard.set",
		CLIPath:   "workspace dashboard set",
		Group:     "workspace",
		Method:    "PUT",
		Path:      "/workspace/dashboard",
		InputMode: "json-body",
		Stability: "beta",
		Concepts:  []string{"home", "documents", "cards"},
		Adjacent:  []string{"workspace.dashboard.list", "workspace.dashboard.pins.list", "workspace.dashboard.pins.set"},
	},
}

var commandIndex = func() map[string]CommandSpec {
	index := make(map[string]CommandSpec, len(CommandRegistry))
	for _, cmd := range CommandRegistry {
		index[cmd.CommandID] = cmd
	}
	return index
}()

type RequestOptions struct {
	Query            map[string][]string
	Headers          map[string]string
	Body             any
	MaxResponseBytes int64
}

var ErrResponseTooLarge = errors.New("workspace response exceeds max_response_bytes")

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func New(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), HTTPClient: httpClient}
}

func (c *Client) Invoke(ctx context.Context, commandID string, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	if c == nil {
		return nil, nil, fmt.Errorf("client is nil")
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		return nil, nil, fmt.Errorf("base url is required")
	}
	if c.HTTPClient == nil {
		return nil, nil, fmt.Errorf("http client is required")
	}
	cmd, ok := commandIndex[commandID]
	if !ok {
		return nil, nil, fmt.Errorf("unknown command id: %s", commandID)
	}
	if cmd.Method == "LOCAL" {
		return nil, nil, fmt.Errorf("local CLI command cannot be invoked over HTTP: %s", commandID)
	}
	path, err := renderPath(cmd.Path, pathParams)
	if err != nil {
		return nil, nil, err
	}
	urlString := c.BaseURL + path
	u, err := url.Parse(urlString)
	if err != nil {
		return nil, nil, fmt.Errorf("parse request url: %w", err)
	}
	if len(opts.Query) > 0 {
		q := u.Query()
		for key, values := range opts.Query {
			for _, value := range values {
				q.Add(key, value)
			}
		}
		u.RawQuery = q.Encode()
	}
	var body io.Reader
	if opts.Body != nil {
		encoded, err := json.Marshal(opts.Body)
		if err != nil {
			return nil, nil, fmt.Errorf("encode request body: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, cmd.Method, u.String(), body)
	if err != nil {
		return nil, nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if opts.Body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range opts.Headers {
		if strings.TrimSpace(key) == "" {
			continue
		}
		req.Header.Set(key, value)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("perform request: %w", err)
	}
	reader := resp.Body
	if opts.MaxResponseBytes > 0 {
		reader = io.NopCloser(io.LimitReader(resp.Body, opts.MaxResponseBytes+1))
	}
	bodyBytes, readErr := io.ReadAll(reader)
	_ = resp.Body.Close()
	if readErr != nil {
		return resp, nil, fmt.Errorf("read response: %w", readErr)
	}
	if opts.MaxResponseBytes > 0 && int64(len(bodyBytes)) > opts.MaxResponseBytes {
		return resp, nil, ErrResponseTooLarge
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return resp, bodyBytes, fmt.Errorf("request failed: status=%d body=%s", resp.StatusCode, string(bodyBytes))
	}
	return resp, bodyBytes, nil
}

func renderPath(template string, pathParams map[string]string) (string, error) {
	b := template
	for {
		start := strings.IndexByte(b, '{')
		if start < 0 {
			return b, nil
		}
		end := strings.IndexByte(b[start:], '}')
		if end < 0 {
			return "", fmt.Errorf("invalid path template: %s", template)
		}
		end += start
		name := b[start+1 : end]
		value, ok := pathParams[name]
		if !ok {
			return "", fmt.Errorf("missing path param %q", name)
		}
		b = b[:start] + url.PathEscape(value) + b[end+1:]
	}
}

func (c *Client) AccessIndexStatus(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "access.index.status", nil, opts)
}

func (c *Client) ActorsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "actors.create", nil, opts)
}

func (c *Client) ActorsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "actors.list", nil, opts)
}

func (c *Client) AdaptersDeclare(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "adapters.declare", nil, opts)
}

func (c *Client) AdaptersDelete(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "adapters.delete", pathParams, opts)
}

func (c *Client) AdaptersList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "adapters.list", nil, opts)
}

func (c *Client) AdaptersRevoke(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "adapters.revoke", pathParams, opts)
}

func (c *Client) AdaptersToken(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "adapters.token", pathParams, opts)
}

func (c *Client) AgentHandoffsAck(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.handoffs.ack", pathParams, opts)
}

func (c *Client) AgentHandoffsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.handoffs.get", pathParams, opts)
}

func (c *Client) AgentHandoffsSend(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.handoffs.send", nil, opts)
}

func (c *Client) AgentInboxAnswersRead(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.inbox.answers.read", nil, opts)
}

func (c *Client) AgentInboxAsksList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.inbox.asks.list", nil, opts)
}

func (c *Client) AgentInboxSubscribe(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.inbox.subscribe", nil, opts)
}

func (c *Client) AgentNotificationReceiptsStream(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.notification-receipts.stream", nil, opts)
}

func (c *Client) AgentNotificationsDismiss(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.notifications.dismiss", nil, opts)
}

func (c *Client) AgentNotificationsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.notifications.list", nil, opts)
}

func (c *Client) AgentNotificationsRead(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.notifications.read", nil, opts)
}

func (c *Client) AgentWakeupsStream(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agent.wakeups.stream", nil, opts)
}

func (c *Client) AgentsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agents.get", pathParams, opts)
}

func (c *Client) AgentsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agents.list", nil, opts)
}

func (c *Client) AgentsMeGet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agents.me.get", nil, opts)
}

func (c *Client) AgentsMePresence(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agents.me.presence", nil, opts)
}

func (c *Client) AgentsStream(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "agents.stream", nil, opts)
}

func (c *Client) ArtifactsArchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.archive", pathParams, opts)
}

func (c *Client) ArtifactsAttachmentsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.attachments.create", nil, opts)
}

func (c *Client) ArtifactsContent(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.content", pathParams, opts)
}

func (c *Client) ArtifactsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.create", nil, opts)
}

func (c *Client) ArtifactsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.get", pathParams, opts)
}

func (c *Client) ArtifactsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.list", nil, opts)
}

func (c *Client) ArtifactsPurge(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.purge", pathParams, opts)
}

func (c *Client) ArtifactsRestore(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.restore", pathParams, opts)
}

func (c *Client) ArtifactsTrash(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.trash", pathParams, opts)
}

func (c *Client) ArtifactsUnarchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "artifacts.unarchive", pathParams, opts)
}

func (c *Client) AsksBatchCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.batch.create", nil, opts)
}

func (c *Client) AsksDelivery(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.delivery", pathParams, opts)
}

func (c *Client) AsksGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.get", pathParams, opts)
}

func (c *Client) AsksLint(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.lint", nil, opts)
}

func (c *Client) AsksPolicyConfirm(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.policy.confirm", pathParams, opts)
}

func (c *Client) AsksPolicyEdit(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.policy.edit", nil, opts)
}

func (c *Client) AsksPolicyHistory(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.policy.history", nil, opts)
}

func (c *Client) AsksPolicyPropose(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.policy.propose", nil, opts)
}

func (c *Client) AsksPolicyReject(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.policy.reject", pathParams, opts)
}

func (c *Client) AsksPolicyShow(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.policy.show", nil, opts)
}

func (c *Client) AsksPresentationGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.presentation.get", pathParams, opts)
}

func (c *Client) AsksResolve(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.resolve", pathParams, opts)
}

func (c *Client) AsksRetire(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.retire", pathParams, opts)
}

func (c *Client) AsksRetireBySubjectKey(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.retire_by_subject_key", nil, opts)
}

func (c *Client) AsksRevise(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.revise", pathParams, opts)
}

func (c *Client) AsksStream(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.stream", pathParams, opts)
}

func (c *Client) AsksSubscribe(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.subscribe", pathParams, opts)
}

func (c *Client) AsksTriage(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "asks.triage", pathParams, opts)
}

func (c *Client) AttentionChanges(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "attention.changes", nil, opts)
}

func (c *Client) AttentionVisits(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "attention.visits", nil, opts)
}

func (c *Client) AuthAccessRequestsApprove(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.access-requests.approve", pathParams, opts)
}

func (c *Client) AuthAccessRequestsDeny(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.access-requests.deny", pathParams, opts)
}

func (c *Client) AuthAccessRequestsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.access-requests.list", nil, opts)
}

func (c *Client) AuthAccessRequestsRequest(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.access-requests.request", nil, opts)
}

func (c *Client) AuthAccessRequestsSummary(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.access-requests.summary", nil, opts)
}

func (c *Client) AuthAdminsGrant(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.admins.grant", pathParams, opts)
}

func (c *Client) AuthAdminsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.admins.list", nil, opts)
}

func (c *Client) AuthAdminsRevoke(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.admins.revoke", pathParams, opts)
}

func (c *Client) AuthAuditList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.audit.list", nil, opts)
}

func (c *Client) AuthBootstrapStatus(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.bootstrap.status", nil, opts)
}

func (c *Client) AuthGrantsSet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.grants.set", pathParams, opts)
}

func (c *Client) AuthInvitesCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.invites.create", nil, opts)
}

func (c *Client) AuthInvitesList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.invites.list", nil, opts)
}

func (c *Client) AuthInvitesRevoke(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.invites.revoke", pathParams, opts)
}

func (c *Client) AuthPasskeyDevLogin(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.passkey.dev.login", nil, opts)
}

func (c *Client) AuthPasskeyDevRegister(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.passkey.dev.register", nil, opts)
}

func (c *Client) AuthPasskeyLoginOptions(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.passkey.login.options", nil, opts)
}

func (c *Client) AuthPasskeyLoginVerify(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.passkey.login.verify", nil, opts)
}

func (c *Client) AuthPasskeyRegisterOptions(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.passkey.register.options", nil, opts)
}

func (c *Client) AuthPasskeyRegisterVerify(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.passkey.register.verify", nil, opts)
}

func (c *Client) AuthPrincipalsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.principals.list", nil, opts)
}

func (c *Client) AuthPrincipalsRevoke(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.principals.revoke", pathParams, opts)
}

func (c *Client) AuthToken(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "auth.token", nil, opts)
}

func (c *Client) BoardsArchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.archive", pathParams, opts)
}

func (c *Client) BoardsCardsBatchAdd(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.cards.batch_add", pathParams, opts)
}

func (c *Client) BoardsCardsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.cards.get", pathParams, opts)
}

func (c *Client) BoardsCardsList(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.cards.list", pathParams, opts)
}

func (c *Client) BoardsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.create", nil, opts)
}

func (c *Client) BoardsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.get", pathParams, opts)
}

func (c *Client) BoardsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.list", nil, opts)
}

func (c *Client) BoardsPatch(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.patch", pathParams, opts)
}

func (c *Client) BoardsPurge(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.purge", pathParams, opts)
}

func (c *Client) BoardsRestore(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.restore", pathParams, opts)
}

func (c *Client) BoardsTrash(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.trash", pathParams, opts)
}

func (c *Client) BoardsUnarchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.unarchive", pathParams, opts)
}

func (c *Client) BoardsWorkspace(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "boards.workspace", pathParams, opts)
}

func (c *Client) BriefDecisionsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "brief.decisions.get", pathParams, opts)
}

func (c *Client) BriefDecisionsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "brief.decisions.list", nil, opts)
}

func (c *Client) BriefGet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "brief.get", nil, opts)
}

func (c *Client) CardsArchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.archive", pathParams, opts)
}

func (c *Client) CardsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.create", nil, opts)
}

func (c *Client) CardsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.get", pathParams, opts)
}

func (c *Client) CardsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.list", nil, opts)
}

func (c *Client) CardsMove(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.move", pathParams, opts)
}

func (c *Client) CardsPatch(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.patch", pathParams, opts)
}

func (c *Client) CardsPurge(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.purge", pathParams, opts)
}

func (c *Client) CardsRestore(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.restore", pathParams, opts)
}

func (c *Client) CardsRevisionsCreate(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.revisions.create", pathParams, opts)
}

func (c *Client) CardsRevisionsDiff(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.revisions.diff", pathParams, opts)
}

func (c *Client) CardsRevisionsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.revisions.get", pathParams, opts)
}

func (c *Client) CardsRevisionsList(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.revisions.list", pathParams, opts)
}

func (c *Client) CardsTimeline(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.timeline", pathParams, opts)
}

func (c *Client) CardsTrash(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "cards.trash", pathParams, opts)
}

func (c *Client) DeliveriesClaim(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "deliveries.claim", nil, opts)
}

func (c *Client) DeliveriesList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "deliveries.list", nil, opts)
}

func (c *Client) DeliveriesReceipt(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "deliveries.receipt", pathParams, opts)
}

func (c *Client) DerivedRebuild(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "derived.rebuild", nil, opts)
}

func (c *Client) DocsArchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.archive", pathParams, opts)
}

func (c *Client) DocsCommentsCreate(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.comments.create", pathParams, opts)
}

func (c *Client) DocsCommentsDelete(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.comments.delete", pathParams, opts)
}

func (c *Client) DocsCommentsList(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.comments.list", pathParams, opts)
}

func (c *Client) DocsCommentsReply(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.comments.reply", pathParams, opts)
}

func (c *Client) DocsCommentsUpdate(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.comments.update", pathParams, opts)
}

func (c *Client) DocsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.create", nil, opts)
}

func (c *Client) DocsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.get", pathParams, opts)
}

func (c *Client) DocsLifecycleMany(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.lifecycle_many", nil, opts)
}

func (c *Client) DocsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.list", nil, opts)
}

func (c *Client) DocsPatch(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.patch", pathParams, opts)
}

func (c *Client) DocsPurge(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.purge", pathParams, opts)
}

func (c *Client) DocsPut(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.put", pathParams, opts)
}

func (c *Client) DocsRestore(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.restore", pathParams, opts)
}

func (c *Client) DocsRevisionsCreate(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.revisions.create", pathParams, opts)
}

func (c *Client) DocsRevisionsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.revisions.get", pathParams, opts)
}

func (c *Client) DocsRevisionsList(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.revisions.list", pathParams, opts)
}

func (c *Client) DocsSearch(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.search", nil, opts)
}

func (c *Client) DocsTrash(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.trash", pathParams, opts)
}

func (c *Client) DocsUnarchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "docs.unarchive", pathParams, opts)
}

func (c *Client) EventsArchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.archive", pathParams, opts)
}

func (c *Client) EventsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.create", nil, opts)
}

func (c *Client) EventsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.get", pathParams, opts)
}

func (c *Client) EventsLifecycleMany(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.lifecycle_many", nil, opts)
}

func (c *Client) EventsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.list", nil, opts)
}

func (c *Client) EventsRestore(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.restore", pathParams, opts)
}

func (c *Client) EventsStream(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.stream", nil, opts)
}

func (c *Client) EventsTrash(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.trash", pathParams, opts)
}

func (c *Client) EventsUnarchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "events.unarchive", pathParams, opts)
}

func (c *Client) HomeRead(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "home.read", nil, opts)
}

func (c *Client) HomeUnread(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "home.unread", nil, opts)
}

func (c *Client) HostsAgentsArchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.agents.archive", pathParams, opts)
}

func (c *Client) HostsAgentsRestore(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.agents.restore", pathParams, opts)
}

func (c *Client) HostsBridgeCheckIn(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.bridge.check_in", pathParams, opts)
}

func (c *Client) HostsBridgeStatus(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.bridge_status", nil, opts)
}

func (c *Client) HostsEnrollApprove(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.enroll.approve", pathParams, opts)
}

func (c *Client) HostsEnrollComplete(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.enroll.complete", pathParams, opts)
}

func (c *Client) HostsEnrollDeny(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.enroll.deny", pathParams, opts)
}

func (c *Client) HostsEnrollHeadless(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.enroll.headless", nil, opts)
}

func (c *Client) HostsEnrollPending(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.enroll.pending", nil, opts)
}

func (c *Client) HostsEnrollPoll(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.enroll.poll", pathParams, opts)
}

func (c *Client) HostsEnrollStart(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.enroll.start", nil, opts)
}

func (c *Client) HostsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.get", pathParams, opts)
}

func (c *Client) HostsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.list", nil, opts)
}

func (c *Client) HostsPatch(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.patch", pathParams, opts)
}

func (c *Client) HostsRevoke(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.revoke", pathParams, opts)
}

func (c *Client) HostsTokensCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.tokens.create", nil, opts)
}

func (c *Client) HostsTokensList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.tokens.list", nil, opts)
}

func (c *Client) HostsTokensRevoke(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "hosts.tokens.revoke", pathParams, opts)
}

func (c *Client) InboxGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.get", pathParams, opts)
}

func (c *Client) InboxList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.list", nil, opts)
}

func (c *Client) InboxRespond(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.respond", pathParams, opts)
}

func (c *Client) InboxRespondMany(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.respond_many", nil, opts)
}

func (c *Client) InboxSettingsGet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.settings.get", nil, opts)
}

func (c *Client) InboxSettingsUpdate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.settings.update", nil, opts)
}

func (c *Client) InboxStream(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.stream", nil, opts)
}

func (c *Client) InboxSummary(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.summary", nil, opts)
}

func (c *Client) InboxThreadsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.create", nil, opts)
}

func (c *Client) InboxThreadsDecide(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.decide", pathParams, opts)
}

func (c *Client) InboxThreadsFork(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.fork", pathParams, opts)
}

func (c *Client) InboxThreadsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.get", pathParams, opts)
}

func (c *Client) InboxThreadsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.list", nil, opts)
}

func (c *Client) InboxThreadsRead(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.read", pathParams, opts)
}

func (c *Client) InboxThreadsReopen(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.reopen", pathParams, opts)
}

func (c *Client) InboxThreadsReply(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.reply", pathParams, opts)
}

func (c *Client) InboxThreadsReroute(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.reroute", pathParams, opts)
}

func (c *Client) InboxThreadsResolve(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.resolve", pathParams, opts)
}

func (c *Client) InboxThreadsSnooze(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "inbox.threads.snooze", pathParams, opts)
}

func (c *Client) LeaseAcquire(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "lease.acquire", pathParams, opts)
}

func (c *Client) LeaseRelease(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "lease.release", pathParams, opts)
}

func (c *Client) LeaseRenew(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "lease.renew", pathParams, opts)
}

func (c *Client) LeaseShow(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "lease.show", pathParams, opts)
}

func (c *Client) MetaCommandsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.commands.get", pathParams, opts)
}

func (c *Client) MetaCommandsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.commands.list", nil, opts)
}

func (c *Client) MetaConceptsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.concepts.get", pathParams, opts)
}

func (c *Client) MetaConceptsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.concepts.list", nil, opts)
}

func (c *Client) MetaHandshake(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.handshake", nil, opts)
}

func (c *Client) MetaHealth(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.health", nil, opts)
}

func (c *Client) MetaLivez(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.livez", nil, opts)
}

func (c *Client) MetaReadyz(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.readyz", nil, opts)
}

func (c *Client) MetaVersion(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "meta.version", nil, opts)
}

func (c *Client) NotificationsSettingsGet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "notifications.settings.get", nil, opts)
}

func (c *Client) NotificationsSettingsSet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "notifications.settings.set", nil, opts)
}

func (c *Client) OpsBlobUsageRebuild(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "ops.blob.usage.rebuild", nil, opts)
}

func (c *Client) OpsHealth(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "ops.health", nil, opts)
}

func (c *Client) OpsUsageSummary(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "ops.usage.summary", nil, opts)
}

func (c *Client) OverviewChanges(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "overview.changes", nil, opts)
}

func (c *Client) OverviewGet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "overview.get", nil, opts)
}

func (c *Client) PlanSet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "plan.set", pathParams, opts)
}

func (c *Client) PlanShow(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "plan.show", pathParams, opts)
}

func (c *Client) RefEdgesList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "ref_edges.list", nil, opts)
}

func (c *Client) RefsResolve(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "refs.resolve", nil, opts)
}

func (c *Client) ReportPreview(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "report.preview", nil, opts)
}

func (c *Client) ReportRender(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "report.render", pathParams, opts)
}

func (c *Client) RulingsConfirm(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.confirm", pathParams, opts)
}

func (c *Client) RulingsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.create", nil, opts)
}

func (c *Client) RulingsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.list", nil, opts)
}

func (c *Client) RulingsProjection(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.projection", nil, opts)
}

func (c *Client) RulingsPropose(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.propose", nil, opts)
}

func (c *Client) RulingsRevoke(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.revoke", pathParams, opts)
}

func (c *Client) RulingsTest(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.test", pathParams, opts)
}

func (c *Client) RulingsWithdraw(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "rulings.withdraw", nil, opts)
}

func (c *Client) RunsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "runs.get", pathParams, opts)
}

func (c *Client) RunsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "runs.list", nil, opts)
}

func (c *Client) RunsUpsert(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "runs.upsert", nil, opts)
}

func (c *Client) SecretsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "secrets.create", nil, opts)
}

func (c *Client) SecretsDelete(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "secrets.delete", pathParams, opts)
}

func (c *Client) SecretsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "secrets.list", nil, opts)
}

func (c *Client) SecretsReveal(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "secrets.reveal", pathParams, opts)
}

func (c *Client) SecretsRevealBatch(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "secrets.reveal-batch", nil, opts)
}

func (c *Client) SecretsUpdate(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "secrets.update", pathParams, opts)
}

func (c *Client) SeriesList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "series.list", nil, opts)
}

func (c *Client) SeriesPush(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "series.push", pathParams, opts)
}

func (c *Client) SeriesQuery(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "series.query", pathParams, opts)
}

func (c *Client) SeriesShow(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "series.show", pathParams, opts)
}

func (c *Client) SessionsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "sessions.get", pathParams, opts)
}

func (c *Client) SessionsRegister(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "sessions.register", nil, opts)
}

func (c *Client) ThreadsContext(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "threads.context", pathParams, opts)
}

func (c *Client) ThreadsInspect(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "threads.inspect", pathParams, opts)
}

func (c *Client) ThreadsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "threads.list", nil, opts)
}

func (c *Client) ThreadsTimeline(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "threads.timeline", pathParams, opts)
}

func (c *Client) ThreadsWorkspace(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "threads.workspace", pathParams, opts)
}

func (c *Client) TopicsArchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.archive", pathParams, opts)
}

func (c *Client) TopicsCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.create", nil, opts)
}

func (c *Client) TopicsGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.get", pathParams, opts)
}

func (c *Client) TopicsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.list", nil, opts)
}

func (c *Client) TopicsPatch(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.patch", pathParams, opts)
}

func (c *Client) TopicsRestore(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.restore", pathParams, opts)
}

func (c *Client) TopicsTimeline(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.timeline", pathParams, opts)
}

func (c *Client) TopicsTrash(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.trash", pathParams, opts)
}

func (c *Client) TopicsUnarchive(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.unarchive", pathParams, opts)
}

func (c *Client) TopicsWorkspace(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "topics.workspace", pathParams, opts)
}

func (c *Client) UsageSummaryV1(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "usage.summary.v1", nil, opts)
}

func (c *Client) WakeWebhookList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "wake.webhook.list", nil, opts)
}

func (c *Client) WakeWebhookRemove(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "wake.webhook.remove", pathParams, opts)
}

func (c *Client) WatchTrends(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "watch.trends", nil, opts)
}

func (c *Client) WorkBriefing(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.briefing", pathParams, opts)
}

func (c *Client) WorkCapabilities(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.capabilities", nil, opts)
}

func (c *Client) WorkCheckpoint(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.checkpoint", pathParams, opts)
}

func (c *Client) WorkCreate(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.create", nil, opts)
}

func (c *Client) WorkFold(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.fold", pathParams, opts)
}

func (c *Client) WorkGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.get", pathParams, opts)
}

func (c *Client) WorkList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.list", nil, opts)
}

func (c *Client) WorkMove(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.move", pathParams, opts)
}

func (c *Client) WorkObservationsList(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.observations.list", pathParams, opts)
}

func (c *Client) WorkObservationsSubmit(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.observations.submit", pathParams, opts)
}

func (c *Client) WorkParticipantsList(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.participants.list", pathParams, opts)
}

func (c *Client) WorkParticipantsRegister(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.participants.register", pathParams, opts)
}

func (c *Client) WorkPatch(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.patch", pathParams, opts)
}

func (c *Client) WorkRefreshGet(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.refresh.get", pathParams, opts)
}

func (c *Client) WorkRefreshRequest(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.refresh.request", pathParams, opts)
}

func (c *Client) WorkResolve(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.resolve", nil, opts)
}

func (c *Client) WorkTree(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.tree", nil, opts)
}

func (c *Client) WorkUnfold(ctx context.Context, pathParams map[string]string, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.unfold", pathParams, opts)
}

func (c *Client) WorkUngrouped(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.ungrouped", nil, opts)
}

func (c *Client) WorkWhere(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "work.where", nil, opts)
}

func (c *Client) WorkspaceDashboardList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "workspace.dashboard.list", nil, opts)
}

func (c *Client) WorkspaceDashboardPinsList(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "workspace.dashboard.pins.list", nil, opts)
}

func (c *Client) WorkspaceDashboardPinsSet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "workspace.dashboard.pins.set", nil, opts)
}

func (c *Client) WorkspaceDashboardSet(ctx context.Context, opts RequestOptions) (*http.Response, []byte, error) {
	return c.Invoke(ctx, "workspace.dashboard.set", nil, opts)
}
