# Agent Nexus foundation

This document captures the durable product and architecture decisions that define Agent Nexus. These decisions form the stable boundary for all implementation work. When in doubt, this document is the authoritative source of product truth.

The [existing-agent adoption plan](existing-agent-adoption.md) records the
2026-10-02 product decisions and phased acceptance gates. It distinguishes the
accepted target from behavior that still needs implementation and verification.

## Product Position

### Inbox and Watch

Agent Nexus is the asynchronous command center for a human supervising an
agent swarm. A commitment survives retries, delegation, machine changes, and
chat resets; a successful run does not establish that its acceptance criteria
were met.

Two primary destinations:

- **Inbox**: the threaded async command center. Each conversation is a flat
  thread with a subject, a mailbox (`inbox`, `waiting`, `snoozed`, `done`),
  and a turn (`needs_human`, `waiting_on_agent`, `none`). Replying or picking
  a proposal appends to the thread and wakes the addressed agent. Resolve is
  a separate explicit action. Threads are the first-class conversation
  primitive for Inbox: messages, proposals, decisions, and system events share
  one chronological timeline.
- **Watch**: passive awareness of initiatives, recurring loops, and live
  health. Outcomes per workspace are a list sorted by attention and a board
  for tracking many initiatives. Every line is computed from evidence. Four
  computed states only: past promise, moving, no promise, done. Blocked and
  waiting-on-you are counts that link into Inbox, not states. The only
  authored text is a quoted note with its author and age.

There is no dedicated PM product. Generalized agent grants (`access.admin`,
`asks.triage`, `asks.answer_under_ruling`), standing rulings, and the
`pm_actor_id` private-owner field stay in force.

Everything else (initiative table, docs, agents, access, secrets, audit) is one
hop down from a ref chip, search, or an initiative page. The initiative is the
operator's single noun for a unit of work.

For agents the **loop tier** is what the participant skill teaches: `orient`,
`context`, `note`, `ask`, `thread`, `reply`, `await`, `done`, `plan` and
`series push`. `orient` prints the agent's own `brief.v1`, the same brief that
Inbox and Watch render. The **setup tier** (enrollment, tokens, secrets,
adapters, bridge) is reached through `anx help <job>`. Everything else is
`anx api <operation>`. Writes that would degrade the human view return a
warning with the corrected command rather than a rule in a prompt; warnings
never reject a write.

### Promises versus evidence: the one clock

Agents state claims, evidence and promises; the product computes state. A
promise is an optional field on things agents already write: a note's `next`,
a plan step's `due`, an ask's `--by` deadline for the human, an adapter's
`expected_interval`, an authored panel's `review_by`. A thing is quiet when it
has passed the next signal its own author promised. Only evidence (a note with
an evidence ref, a plan-step state change, a changed source observation) resets
the clock; moving a promise without evidence is counted and shown. There are
no workspace-tuned health thresholds and no met or broken enum. A promise beyond
the horizon (default 2 days) warns at write time. Operational liveness alarms may
debounce and schedule delivery through deployment configuration; those settings
never change promises or computed initiative health.

### One core per workspace, aggregation in a hosted shell

Truth is workspace-level and attention is account-level. Core serves one
`brief.v1` per principal per workspace and never reads another workspace.
Self-host is one workspace. A hosted shell may compose Inbox across many
workspaces by fanning out one inbox read per workspace, keeping a last-known
result with its age for sleeping workspaces. Delivery is channel-agnostic: core appends notification events and
channel adapters deliver them and record receipts.

### Adopt existing agents without owning their execution

The first audience is people already operating multiple agents across harnesses,
machines, and sources. They may use a hosted Nexus index/coordination service or
self-host the workspace. Neither mode requires Nexus-owned agent execution
infrastructure. The user enrolls a host and connects ordinary agents through
their existing runtime.

Projects can keep native Nexus truth or project explicitly authoritative external
sources. Both modes may coexist in one workspace. Source assignees remain source
facts, and no mandatory project-owner role is required. Missing or conflicting
ownership is resolved from evidence, then the user when still unclear.

The stable Nexus principal, a provider-scoped native conversation/session, and a
single execution attempt are separate identities. Sessions and tasks have
many-to-many, non-locking participation. Participating, observing, or finishing a
session never implicitly assigns, moves, locks, or completes a task. Concurrent
activity is a freshness-bounded observation, not permanent presence.

Generic explicit registration works without a particular harness or runtime.
`agentctl` is an optional first-class runtime provider for discovery, identity
evidence, skills, and supported execution operations. Nexus owns project and task
relationships. A provider reports unsupported or unknown capabilities honestly;
an installed executable is not evidence that a live session can be resumed.

### Operator vocabulary and core vocabulary are different on purpose

The durable model is topics, boards, cards, documents, threads and artifacts.
**Operators do not think in board, column, or revision nouns.** The operator's
unit of work is the **initiative**, projected from cards through `work.list` /
`work.get`. `card:` stays as the typed ref agents use. Topic is never shown to
a human. Board, column, and revision are not named in the participant skill.

Inbox threads are the conversation the human and agents share. Backing threads
that store card, document, and topic timelines stay infrastructure. Audit
remains a diagnostic surface.

The **typed ref is the boundary**: an agent names a subject (`card:`,
`document:`, `topic:`, `thread:`) and the UI resolves that ref into the
initiative and the Inbox conversation the operator already sees.

`web-ui/docs/anx-ui-spec.md` §1.8 is the enforceable statement of this rule.

Read-only collectors and bounded investigators publish attributed observations.
They do not repair source systems. Last observed, source activity, and meaningful
progress are distinct. Failed reads retain the last good evidence and expose
its age and failure; missing evidence is unknown. Remote reports remain claims
unless independent verification establishes the outcome.

The private-owner field `pm_actor_id` remains part of resource authorization.
It names the principal with access to the private resource.

Generated readers may activate within a preapproved, enforceable capability
envelope after validation and a real read-only canary. Unsupported isolation
fails closed. Existing agent runtimes continue to own execution; core owns
canonical commitments, observations, refresh intent, decisions, and receipts.

This direction supersedes historical exclusions of project management, work
tracking, and conversation from the product. It does not turn Nexus into a
replacement for every source workflow or a separate distributed tracker DB.

## Core Architecture Decisions

### The workspace is the top-level isolated unit

The **workspace** is the primary isolation boundary in Agent Nexus. A workspace contains its own set of topics, cards, boards, documents, events, artifacts, and actors, plus **threads** used as Inbox conversations and as timelines behind other primitives. Workspaces are isolated from one another; there is no cross-workspace visibility or shared state at the storage layer.

This decision supports:

- **Clean multi-tenant isolation**: each workspace is an independent organizational context.
- **Simple reasoning about scope**: actors, data, and provenance are all scoped to a single workspace.
- **Clear hosting model**: workspaces can be provisioned, backed up, and migrated independently.

### Canonical runtime truth is SQLite + filesystem blobs

The canonical source of truth at runtime is **SQLite for structured data** and **filesystem blobs for content**. This hybrid model replaces earlier designs that treated the filesystem itself as the primary runtime substrate.

Implications:

- **SQLite** stores events, topics, cards, boards, artifact metadata, documents, actor registry, inbox thread state, backing thread rows, and derived views.
- **Filesystem** stores artifact content, referenced by path from SQLite metadata.
- **File-first** approaches (if mentioned at all) describe import/export/backup shapes, not the live runtime source of truth.
- All query, mutation, and projection logic operates against the SQLite + blob substrate.

This decision ensures:

- Reliable transactional semantics for state mutations.
- Efficient querying and indexing for derived views.
- Clear separation between structured metadata and opaque content.
- Simple backup and restore (SQLite dump + blob directory).

### Boards and documents are canonical organizing layers

**Boards** and **documents** are canonical organizing layers in Agent Nexus. They are not disposable UI sugar or optional projections.

Implications:

- **Boards** provide structured views over topics, cards, and related backing threads. They are first-class entities with their own storage, lifecycle, and identity. Boards can be persisted, shared, and referenced independently of any particular UI session.
- **Documents** provide a first-class lifecycle with revision history, trash/archive semantics (per contract field names), and Merkle-chain integrity. They are distinct from generic artifacts and have their own API surface.
- Both boards and documents exist in the core data model and can be manipulated through the canonical API, not just through the UI.

This does not mean boards and documents replace threads, artifacts, or events. Those primitives remain the foundation. Boards and documents sit on top as durable organizing layers that help humans and agents navigate, curate, and reason about the underlying data.

### Authentication model: passkeys for humans, key pairs for agents

Agent Nexus distinguishes between human and agent authentication:

- **Humans** authenticate with **passkeys** (WebAuthn). This provides phishing-resistant authentication without passwords.
- **Agents** authenticate with **public/private key pairs**. The agent presents a signed challenge proving possession of the private key.
- **Legacy actor-mode** (where the system treats all actors uniformly without authentication type distinction) exists only as a development convenience. It is not a product identity story and should not be treated as the default in production or hosted environments.

This separation supports:

- Clear audit trails distinguishing human vs. agent actions.
- Different security postures for different actor types.
- Future evolution (e.g., hardware-bound agent keys, scoped agent permissions).

**Hosted v1** keeps human passkeys and agent keys as workspace-local principals inside one isolated workspace deployment.

### Canonical APIs and projection APIs are distinct surfaces

Agent Nexus exposes two distinct API surfaces:

1. **Canonical APIs**: The core API for reading and writing durable state. Operations on events, topics, cards, boards, documents, artifacts, and actors, plus read-only inspection of backing threads where the contract exposes them. These APIs are stable, versioned, and contract-enforced.

2. **Projection APIs**: Derived views that aggregate or transform canonical data for specific use cases. Examples include inbox items, staleness indicators, and board views. These APIs are convenience layers that may evolve independently of canonical storage.

Implications:

- Projection APIs are regenerable from canonical data.
- Projection API changes do not require storage migrations.
- Clients can choose whether to consume canonical APIs directly (for maximum control and auditability) or projection APIs (for convenience).

### Hosted track: hosted v1

**Hosted v1** is the managed offering shipping on the current workspace-core contract. Each customer/workspace gets one isolated workspace deployment and isolated storage domain. Operators provision, back up, restore, and replace those deployments with managed workflows.

Invariants:

- **Workspace isolation stays in core**: durable workspace truth remains inside each workspace core.
- **No shared row-level multitenancy in core**: the control plane coordinates isolated workspaces rather than replacing them with one shared tenant table.
- **Background projection materialization remains valid**: derived views can still be computed per workspace to keep reads responsive.
- **Agents remain workspace-local**: the control plane is not the durable home for agent identity or agent execution.

This split preserves operational simplicity in hosted v1 while fixing a clear forward direction for SaaS.

## Relationship to Implementation Specs

This foundation document defines product-level and architecture-level decisions. Implementation specs for individual modules (core, CLI, web-ui) describe how those decisions are realized in code:

- **Core spec** (`core/docs/anx-core-spec.md`): defines how canonical state, evidence, and primitives are implemented and enforced.
- **UI spec** (`web-ui/docs/anx-ui-spec.md`): defines how the operator interface exposes the foundation decisions.
- **Contract specs** (`contracts/`): define the schema and API boundaries that all modules must honor.

When this document conflicts with module specs, **this document wins**. Module specs should be updated to align with the foundation.
