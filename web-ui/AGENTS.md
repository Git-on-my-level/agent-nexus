# AGENTS

## Scope

Guide for work inside `web-ui/`.

Read this after the root [AGENTS.md](../AGENTS.md). Operator copy stays free of internal codenames and long explainers. Route detail lives in `docs/anx-ui-spec.md`; visuals in `docs/style-guide.md`.

## Module Purpose

`web-ui` is the operator control surface for Agent Nexus.

Two primary destinations: **Inbox** (flat threads of messages and inline decisions, shell `InboxShell`) and **Watch** (the reader's pinned dashboards; initiatives and their Lanes live at `/initiatives`). Both Light and Dark ship as first-class themes (`data-theme` tokens in `src/app.css`). Initiatives, Docs, Agents, Access, Secrets and settings are one hop down. There is no dedicated PM product. `/decide` redirects to `/inbox`; `/decide/preferences` is Ask Policy. `/threads` under Diagnostics is the backing-timeline inspector.

## UI Responsibilities

- Treat `anx-core` as the single source of truth. Unknown fields and refs stay visible.
- Inbox mailboxes are Inbox (Needs you), Waiting, Snoozed and Done. A pick or reply appends to the thread, wakes the `To:` agent and moves the thread to Waiting. The UI stays on the thread. Resolve is a separate explicit action.
- `To:` defaults to the thread owner, or the workspace default recipient on compose. Name an agent when neither is set.
- An initiative page links each open decision into its Inbox thread. Thread decisions render in `DecisionBlock`. Computed phase, health, progress and promise elements carry `data-source="computed:<brief field>"`.
- Inbox rows use `related_refs` only. Human-attention writes include `thread:<thread_id>` in event refs.

## High-Value Invariants

- Never lose user-authored input. Drafts, the mutation outbox and replay rules are in `docs/durable-user-work.md` and the root hard rule. A decision is answered in its Inbox thread.
- Persistent writes go through `anx-core`. Patches merge and must not overwrite unknown fields.

## What Web UI Does Not Own

- Canonical storage, agent orchestration, or side effects outside the workspace.

## Canonical References

- `docs/auth.md`, `docs/http-api.md`, `docs/anx-ui-spec.md`, `docs/style-guide.md`, `docs/durable-user-work.md`, `../contracts/anx-schema.yaml`

## Edit Routing

- Hosted workspace API is a two-hop BFF under `/ws/{org}/{workspace}/...`. Shared API changes start in [../contracts/AGENTS.md](../contracts/AGENTS.md).
- Treat Command and Control as equivalent modifiers. Hint labels come from `src/lib/keyboardHints.js`. Inbox thread keys belong to `InboxShell`.
- New page UI uses the shared surfaces (`src/lib/components/page/`, `src/lib/styles/surfaces.css`, page layouts in `src/lib/styles/pages.css`: `Tabs`, `SettingsLayout` + `.pg-group` grouped lists, `.pg-reading` + `.pg-kv`, `.pg-prose`, `.pg-timeline`, `.pg-filterbar`) and semantic Tailwind colours (`text-secondary`, `bg-sunken`, `border-hairline`). No new `bg-bg-soft` bordered containers. Agent names go through `src/lib/agentIdentity.js` so a host never prints twice.

## Validation

- `make -C web-ui check` and `./scripts/test`. When contracts change, run `make contract-gen` and `make contract-check` from the repo root.
