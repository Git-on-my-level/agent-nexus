# Terminology

Legacy names still appear in routes, columns and old notes. Use the current
name in new docs and UI copy. There is no built-in PM product.

## Initiatives

The operator's unit of work. UI `/initiatives`. `/tasks/*` only redirects
there. HTTP is `GET /work` and `/work/*`, plus `GET /boards/{id}/cards` for
placement. Stored as `cards` with `work_metadata`. Agents still say `card:`.

## Watch

Outcomes: initiative health, loops and trends. UI `/watch`. `/overview`
redirects there. HTTP is `GET /brief` and `GET /watch/trends`. `GET /overview`
remains a legacy projection for `anx overview`.

## Three different "threads"

**Threaded Inbox** is the product. UI `/inbox` and `/inbox/[id]`. HTTP
`/inbox/threads` and `/inbox/threads/{id}` (reply, decide, resolve, snooze,
reroute). Server code is `inbox_threads_*.go`. A thread holds messages and
inline decisions. `/decide` redirects to `/inbox`. Ask Policy, how agents may
file questions, stays at `/decide/preferences`.

**Legacy derived inbox** is `GET /inbox` and `GET /inbox/{id}`, projected by
`derived_store.go`. It is not the threaded screen. Do not build new UI on it.

**Backing threads** are timelines behind cards, documents and topics. UI
`/threads` under Diagnostics. HTTP `/threads*`. Not a primary destination.

## Private thread ownership

The column `threads.pm_actor_id` is the private owner of a thread. It used to
be described as `pm_privacy`. It is an ownership field, not a PM role, and it
grants no extra read authority. Do not add a PM actor type for it.

## Hosts and machines

A person enrolls a machine with `anx host enroll`. Agents derive from that
host; there is no per-agent invite. `anx host rename` sets the friendly name
clients show as `host_display`. The host slug and key do not change.
