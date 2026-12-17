# Agent Nexus concepts

Generated from `contracts/anx-openapi.yaml`.

- OpenAPI version: `3.1.0`
- Contract version: `0.6.0`
- Concepts: `38`

## `actors`

- Commands: `2`
- Command IDs:
  - `actors.create`
  - `actors.list`

## `agents`

- Commands: `24`
- Command IDs:
  - `agent.handoffs.ack`
  - `agent.handoffs.get`
  - `agent.handoffs.send`
  - `agent.inbox.answers.read`
  - `agent.inbox.asks.list`
  - `agent.notification-receipts.stream`
  - `agent.notifications.dismiss`
  - `agent.notifications.list`
  - `agent.notifications.read`
  - `agents.get`
  - `agents.list`
  - `agents.me.get`
  - `agents.me.presence`
  - `agents.stream`
  - `hosts.agents.archive`
  - `hosts.agents.restore`
  - `hosts.bridge.check_in`
  - `hosts.bridge_status`
  - `hosts.get`
  - `hosts.list`
  - `hosts.patch`
  - `runs.get`
  - `runs.list`
  - `runs.upsert`

## `artifacts`

- Commands: `10`
- Command IDs:
  - `artifacts.archive`
  - `artifacts.attachments.create`
  - `artifacts.content`
  - `artifacts.create`
  - `artifacts.get`
  - `artifacts.list`
  - `artifacts.purge`
  - `artifacts.restore`
  - `artifacts.trash`
  - `artifacts.unarchive`

## `asks`

- Commands: `2`
- Command IDs:
  - `asks.resolve`
  - `asks.triage`

## `attention`

- Commands: `2`
- Command IDs:
  - `attention.changes`
  - `attention.visits`

## `audit`

- Commands: `1`
- Command IDs:
  - `auth.audit.list`

## `auth`

- Commands: `40`
- Command IDs:
  - `access.index.status`
  - `actors.create`
  - `actors.list`
  - `agents.me.get`
  - `auth.access-requests.approve`
  - `auth.access-requests.deny`
  - `auth.access-requests.list`
  - `auth.access-requests.request`
  - `auth.access-requests.summary`
  - `auth.admins.grant`
  - `auth.admins.list`
  - `auth.admins.revoke`
  - `auth.audit.list`
  - `auth.bootstrap.status`
  - `auth.grants.set`
  - `auth.invites.create`
  - `auth.invites.list`
  - `auth.invites.revoke`
  - `auth.passkey.dev.login`
  - `auth.passkey.dev.register`
  - `auth.passkey.login.options`
  - `auth.passkey.login.verify`
  - `auth.passkey.register.options`
  - `auth.passkey.register.verify`
  - `auth.principals.list`
  - `auth.principals.revoke`
  - `auth.token`
  - `hosts.agents.archive`
  - `hosts.agents.restore`
  - `hosts.enroll.approve`
  - `hosts.enroll.complete`
  - `hosts.enroll.deny`
  - `hosts.enroll.headless`
  - `hosts.enroll.pending`
  - `hosts.enroll.poll`
  - `hosts.enroll.start`
  - `hosts.revoke`
  - `hosts.tokens.create`
  - `hosts.tokens.list`
  - `hosts.tokens.revoke`

## `boards`

- Commands: `15`
- Command IDs:
  - `boards.archive`
  - `boards.cards.batch_add`
  - `boards.cards.get`
  - `boards.cards.list`
  - `boards.create`
  - `boards.get`
  - `boards.list`
  - `boards.patch`
  - `boards.purge`
  - `boards.restore`
  - `boards.trash`
  - `boards.unarchive`
  - `boards.workspace`
  - `cards.create`
  - `cards.move`

## `cards`

- Commands: `58`
- Command IDs:
  - `agents.get`
  - `agents.me.presence`
  - `attention.changes`
  - `attention.visits`
  - `boards.cards.batch_add`
  - `boards.cards.get`
  - `boards.cards.list`
  - `brief.get`
  - `cards.archive`
  - `cards.create`
  - `cards.get`
  - `cards.list`
  - `cards.move`
  - `cards.patch`
  - `cards.purge`
  - `cards.restore`
  - `cards.revisions.create`
  - `cards.revisions.diff`
  - `cards.revisions.get`
  - `cards.revisions.list`
  - `cards.timeline`
  - `cards.trash`
  - `lease.acquire`
  - `lease.release`
  - `lease.renew`
  - `lease.show`
  - `overview.changes`
  - `overview.get`
  - `plan.set`
  - `plan.show`
  - `report.preview`
  - `report.render`
  - `runs.list`
  - `runs.upsert`
  - `sessions.get`
  - `sessions.register`
  - `watch.trends`
  - `work.briefing`
  - `work.capabilities`
  - `work.checkpoint`
  - `work.create`
  - `work.fold`
  - `work.get`
  - `work.list`
  - `work.move`
  - `work.observations.list`
  - `work.observations.submit`
  - `work.participants.list`
  - `work.participants.register`
  - `work.patch`
  - `work.refresh.get`
  - `work.refresh.request`
  - `work.resolve`
  - `work.tree`
  - `work.unfold`
  - `work.ungrouped`
  - `work.where`
  - `workspace.dashboard.set`

## `compatibility`

- Commands: `6`
- Command IDs:
  - `meta.commands.get`
  - `meta.commands.list`
  - `meta.concepts.get`
  - `meta.concepts.list`
  - `meta.handshake`
  - `meta.version`

## `concurrency`

- Commands: `8`
- Command IDs:
  - `boards.patch`
  - `cards.patch`
  - `docs.patch`
  - `lease.acquire`
  - `lease.release`
  - `lease.renew`
  - `lease.show`
  - `topics.patch`

## `docs`

- Commands: `24`
- Command IDs:
  - `docs.archive`
  - `docs.comments.create`
  - `docs.comments.delete`
  - `docs.comments.list`
  - `docs.comments.reply`
  - `docs.comments.update`
  - `docs.create`
  - `docs.get`
  - `docs.lifecycle_many`
  - `docs.list`
  - `docs.patch`
  - `docs.purge`
  - `docs.put`
  - `docs.restore`
  - `docs.revisions.create`
  - `docs.revisions.get`
  - `docs.revisions.list`
  - `docs.search`
  - `docs.trash`
  - `docs.unarchive`
  - `report.preview`
  - `report.render`
  - `workspace.dashboard.pins.list`
  - `workspace.dashboard.pins.set`

## `documents`

- Commands: `12`
- Command IDs:
  - `adapters.declare`
  - `adapters.delete`
  - `adapters.list`
  - `adapters.revoke`
  - `adapters.token`
  - `overview.get`
  - `series.list`
  - `series.push`
  - `series.query`
  - `series.show`
  - `workspace.dashboard.list`
  - `workspace.dashboard.set`

## `events`

- Commands: `11`
- Command IDs:
  - `events.archive`
  - `events.create`
  - `events.get`
  - `events.lifecycle_many`
  - `events.list`
  - `events.restore`
  - `events.stream`
  - `events.trash`
  - `events.unarchive`
  - `home.read`
  - `home.unread`

## `evidence`

- Commands: `19`
- Command IDs:
  - `report.preview`
  - `report.render`
  - `sessions.get`
  - `sessions.register`
  - `work.briefing`
  - `work.capabilities`
  - `work.checkpoint`
  - `work.create`
  - `work.fold`
  - `work.get`
  - `work.list`
  - `work.observations.list`
  - `work.observations.submit`
  - `work.participants.list`
  - `work.participants.register`
  - `work.patch`
  - `work.refresh.get`
  - `work.refresh.request`
  - `work.unfold`

## `health`

- Commands: `4`
- Command IDs:
  - `meta.health`
  - `meta.livez`
  - `meta.readyz`
  - `ops.health`

## `home`

- Commands: `10`
- Command IDs:
  - `brief.decisions.get`
  - `brief.decisions.list`
  - `brief.get`
  - `home.read`
  - `home.unread`
  - `overview.changes`
  - `overview.get`
  - `watch.trends`
  - `workspace.dashboard.list`
  - `workspace.dashboard.set`

## `hosts`

- Commands: `27`
- Command IDs:
  - `bridge.add`
  - `bridge.doctor`
  - `bridge.install`
  - `bridge.reconcile`
  - `bridge.remove`
  - `bridge.run`
  - `bridge.start`
  - `bridge.status`
  - `bridge.stop`
  - `hosts.agents.archive`
  - `hosts.agents.restore`
  - `hosts.bridge.check_in`
  - `hosts.bridge_status`
  - `hosts.enroll.approve`
  - `hosts.enroll.complete`
  - `hosts.enroll.deny`
  - `hosts.enroll.headless`
  - `hosts.enroll.pending`
  - `hosts.enroll.poll`
  - `hosts.enroll.start`
  - `hosts.get`
  - `hosts.list`
  - `hosts.patch`
  - `hosts.revoke`
  - `hosts.tokens.create`
  - `hosts.tokens.list`
  - `hosts.tokens.revoke`

## `inbox`

- Commands: `59`
- Command IDs:
  - `agent.inbox.answers.read`
  - `agent.inbox.asks.list`
  - `agent.inbox.subscribe`
  - `agent.wakeups.stream`
  - `agents.get`
  - `agents.list`
  - `asks.batch.create`
  - `asks.delivery`
  - `asks.get`
  - `asks.lint`
  - `asks.policy.confirm`
  - `asks.policy.edit`
  - `asks.policy.history`
  - `asks.policy.propose`
  - `asks.policy.reject`
  - `asks.policy.show`
  - `asks.presentation.get`
  - `asks.retire`
  - `asks.retire_by_subject_key`
  - `asks.revise`
  - `asks.stream`
  - `asks.subscribe`
  - `brief.decisions.get`
  - `brief.decisions.list`
  - `brief.get`
  - `deliveries.claim`
  - `deliveries.list`
  - `deliveries.receipt`
  - `inbox.get`
  - `inbox.respond`
  - `inbox.respond_many`
  - `inbox.settings.get`
  - `inbox.settings.update`
  - `inbox.stream`
  - `inbox.summary`
  - `inbox.threads.create`
  - `inbox.threads.decide`
  - `inbox.threads.fork`
  - `inbox.threads.get`
  - `inbox.threads.list`
  - `inbox.threads.read`
  - `inbox.threads.reopen`
  - `inbox.threads.reply`
  - `inbox.threads.reroute`
  - `inbox.threads.resolve`
  - `inbox.threads.snooze`
  - `notifications.settings.get`
  - `notifications.settings.set`
  - `rulings.confirm`
  - `rulings.create`
  - `rulings.list`
  - `rulings.projection`
  - `rulings.propose`
  - `rulings.revoke`
  - `rulings.test`
  - `rulings.withdraw`
  - `wake.webhook.list`
  - `wake.webhook.remove`
  - `watch.trends`

## `inspection`

- Commands: `4`
- Command IDs:
  - `ref_edges.list`
  - `threads.context`
  - `threads.inspect`
  - `threads.list`

## `integrations`

- Commands: `25`
- Command IDs:
  - `bridge.add`
  - `bridge.doctor`
  - `bridge.install`
  - `bridge.reconcile`
  - `bridge.remove`
  - `bridge.run`
  - `bridge.start`
  - `bridge.status`
  - `bridge.stop`
  - `git.binding.export`
  - `git.disable`
  - `git.enable`
  - `git.status`
  - `git.sync`
  - `hook`
  - `integrations.bind`
  - `integrations.disable`
  - `integrations.enable`
  - `integrations.list`
  - `integrations.map`
  - `integrations.run`
  - `integrations.status`
  - `sync.disable`
  - `sync.enable`
  - `sync.status`

## `maintenance`

- Commands: `2`
- Command IDs:
  - `derived.rebuild`
  - `ops.blob.usage.rebuild`

## `notifications`

- Commands: `4`
- Command IDs:
  - `agent.notification-receipts.stream`
  - `agent.notifications.dismiss`
  - `agent.notifications.list`
  - `agent.notifications.read`

## `ops`

- Commands: `4`
- Command IDs:
  - `ops.blob.usage.rebuild`
  - `ops.health`
  - `ops.usage.summary`
  - `usage.summary.v1`

## `passkeys`

- Commands: `6`
- Command IDs:
  - `auth.passkey.dev.login`
  - `auth.passkey.dev.register`
  - `auth.passkey.login.options`
  - `auth.passkey.login.verify`
  - `auth.passkey.register.options`
  - `auth.passkey.register.verify`

## `projections`

- Commands: `1`
- Command IDs:
  - `derived.rebuild`

## `quotas`

- Commands: `2`
- Command IDs:
  - `ops.usage.summary`
  - `usage.summary.v1`

## `read`

- Commands: `5`
- Command IDs:
  - `asks.presentation.get`
  - `plan.show`
  - `refs.resolve`
  - `rulings.list`
  - `rulings.projection`

## `readiness`

- Commands: `1`
- Command IDs:
  - `meta.readyz`

## `refs`

- Commands: `1`
- Command IDs:
  - `ref_edges.list`

## `revisions`

- Commands: `7`
- Command IDs:
  - `cards.revisions.create`
  - `cards.revisions.diff`
  - `cards.revisions.get`
  - `cards.revisions.list`
  - `docs.revisions.create`
  - `docs.revisions.get`
  - `docs.revisions.list`

## `runs`

- Commands: `6`
- Command IDs:
  - `agents.get`
  - `agents.list`
  - `agents.me.presence`
  - `runs.get`
  - `runs.list`
  - `runs.upsert`

## `secrets`

- Commands: `6`
- Command IDs:
  - `secrets.create`
  - `secrets.delete`
  - `secrets.list`
  - `secrets.reveal`
  - `secrets.reveal-batch`
  - `secrets.update`

## `threads`

- Commands: `5`
- Command IDs:
  - `threads.context`
  - `threads.inspect`
  - `threads.list`
  - `threads.timeline`
  - `threads.workspace`

## `timeline`

- Commands: `3`
- Command IDs:
  - `cards.timeline`
  - `threads.timeline`
  - `topics.timeline`

## `topics`

- Commands: `10`
- Command IDs:
  - `topics.archive`
  - `topics.create`
  - `topics.get`
  - `topics.list`
  - `topics.patch`
  - `topics.restore`
  - `topics.timeline`
  - `topics.trash`
  - `topics.unarchive`
  - `topics.workspace`

## `workspace`

- Commands: `5`
- Command IDs:
  - `boards.workspace`
  - `threads.workspace`
  - `topics.workspace`
  - `workspace.dashboard.pins.list`
  - `workspace.dashboard.pins.set`

## `write`

- Commands: `85`
- Command IDs:
  - `agent.inbox.answers.read`
  - `agent.inbox.subscribe`
  - `agent.notifications.dismiss`
  - `agent.notifications.read`
  - `artifacts.archive`
  - `artifacts.attachments.create`
  - `artifacts.create`
  - `artifacts.purge`
  - `artifacts.restore`
  - `artifacts.trash`
  - `artifacts.unarchive`
  - `asks.batch.create`
  - `asks.delivery`
  - `asks.retire`
  - `asks.retire_by_subject_key`
  - `asks.revise`
  - `asks.subscribe`
  - `boards.archive`
  - `boards.cards.batch_add`
  - `boards.create`
  - `boards.patch`
  - `boards.purge`
  - `boards.restore`
  - `boards.trash`
  - `boards.unarchive`
  - `cards.archive`
  - `cards.create`
  - `cards.move`
  - `cards.patch`
  - `cards.purge`
  - `cards.restore`
  - `cards.revisions.create`
  - `cards.trash`
  - `docs.archive`
  - `docs.comments.create`
  - `docs.comments.delete`
  - `docs.comments.reply`
  - `docs.comments.update`
  - `docs.create`
  - `docs.lifecycle_many`
  - `docs.patch`
  - `docs.purge`
  - `docs.put`
  - `docs.restore`
  - `docs.revisions.create`
  - `docs.trash`
  - `docs.unarchive`
  - `events.archive`
  - `events.create`
  - `events.lifecycle_many`
  - `events.restore`
  - `events.trash`
  - `events.unarchive`
  - `home.read`
  - `inbox.respond`
  - `inbox.respond_many`
  - `inbox.settings.update`
  - `inbox.threads.create`
  - `inbox.threads.decide`
  - `inbox.threads.fork`
  - `inbox.threads.read`
  - `inbox.threads.reopen`
  - `inbox.threads.reply`
  - `inbox.threads.reroute`
  - `inbox.threads.resolve`
  - `inbox.threads.snooze`
  - `lease.acquire`
  - `lease.release`
  - `lease.renew`
  - `plan.set`
  - `rulings.confirm`
  - `rulings.create`
  - `rulings.propose`
  - `rulings.revoke`
  - `rulings.withdraw`
  - `secrets.create`
  - `secrets.delete`
  - `secrets.update`
  - `topics.archive`
  - `topics.create`
  - `topics.patch`
  - `topics.restore`
  - `topics.trash`
  - `topics.unarchive`
  - `wake.webhook.remove`

