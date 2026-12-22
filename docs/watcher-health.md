# Watcher health alarms

Core watches recurring work even when its runner has died. It runs no model and
starts no external execution. Alarms use existing attention placements and human
asks; nothing automatically retires, resumes or reassigns a loop. The initiative
[foundation](architecture/foundation.md) and existing receipt/promise health
rules remain unchanged.

The built-in PM presence and turn-deadline alarms were removed with the
dedicated PM product. Inbox threads and Watch carry human attention and loop
health. There is no PM runner to monitor. Generalized agent grants
(`access.admin`, `asks.triage`, `asks.answer_under_ruling`) and standing
rulings are unchanged.

Core checks active loops on visible boards and projects. It evaluates failures
before missing receipts, then stalled progress. A missing receipt leaves the
run itself unconfirmed. The overdue clock starts at the known two-cadence
boundary. Failure and stall clocks start at first observation. Goal-only loops
use their progress budget, default seven days, as the interval.

After two unhealthy intervals, Core mentions the first active agent who can
read the card and supporting evidence. It tries the assignee, latest receipt
author, parent card assignee and configured tracking lead in order, skipping
duplicates. Recent token issuance, an authored event or presence counts as
activity. After four intervals, Core moves to the next eligible agent if one
is available. Subsequent handoffs use the existing repeat backoff. A first
sweep that finds an already overdue loop starts with the first eligible agent.

Only the selected account handle and fixed instructions enter the wake text.
The agent checks the host and repairs reporting or restarts the job through
its supervisor, records the result and hands failed repairs to the lead.
The watcher itself never changes assignments or execution leases.

Without an eligible agent, the human assignee or first readable human from the
indexed cohort of up to 200 gets a no-reply Watch FYI. Evidence references
preserve visibility checks after revocation. If nobody can read the evidence,
Core withholds the notice. Recovery, a handoff or a hidden parent clears the
current FYI. The sweep withdraws legacy recovery questions as it visits them.

Stop rules remain human-authored text. Core does not interpret that text. A
producer can include `stop_rule_triggered: true` in a canonical `run_recorded`
receipt after evaluating the rule. A later receipt without that assertion clears
it. Alternatively, set `cadence.stop_after_unhealthy_seconds` (60 through 3155760000) to open the ask after a continuous unhealthy interval. Either opens
one **Retire or resume this loop?** ask addressed to a readable human. These
fields are available through the existing generic event/work APIs; no new route
is needed. A historical prose rule requires its producer to report a trip or an
operator to configure the timer; installing this change does not invent a trip.

Each alarm update and its events commit together. Repeated sweeps use the
persisted recipient, level and next raise time to avoid duplicate wakes.
Automatic messages carry `payload.source=watcher_health`. The repeat interval
doubles up to 24 hours. An open stop ask stays linked until recovery or a
decision. If the stop rule remains tripped after a decision, the next due
repeat can raise it again.

Channel adapters can consume the initial canonical ask and automatic reminder
events; this OSS change does not change any hosted notification consumer or
promise external delivery. A sleeping or unreachable Core cannot run maintenance;
its next tick catches up from persisted evidence. Out-of-process availability
monitoring remains a deployment concern.

## Configuration

All alarms ship enabled. Deployment environment settings tune alarm delivery,
without altering `plan_health` or authored promises:

| Variable                            | Default | Meaning                           |
| ----------------------------------- | ------- | --------------------------------- |
| `ANX_LOOP_HEALTH_DIGEST_CADENCES`   | `2`     | Unhealthy intervals before digest |
| `ANX_LOOP_HEALTH_DECIDE_CADENCES`   | `4`     | Intervals before agent escalation |
| `ANX_WATCHER_AGENT_ACTIVITY_WITHIN` | `1h`    | Agent activity freshness          |
| `ANX_WATCHER_REPEAT_INITIAL`        | `1h`    | Initial repeat interval           |
| `ANX_WATCHER_REPEAT_MAX`            | `24h`   | Repeat interval cap               |

Durations accept Go duration syntax, one second through 365 days. Cadence
multipliers accept 1 through 1000. Invalid values log the variable name and use
the default. The escalation cadence is clamped to at least the digest cadence, and the repeat cap to at least
the initial interval. Migration 136 creates clock bookkeeping and compact loop/receipt position tables.
Existing partial indexes seed only annotated loop identities and live receipt
positions; triggers maintain them with canonical changes. It adds no expression
index on events or work metadata and rewrites no canonical history.
The durable loop cursor admits at most 25 identities each 30-second tick, so
large inventories have a bounded sweep delay rather than an unbounded tick.
