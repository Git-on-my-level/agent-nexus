# Agent Nexus command groups

Generated from `contracts/anx-openapi.yaml`.

- OpenAPI version: `3.1.0`
- Contract version: `0.6.0`
- Groups: `47`

## `topics`

- Commands: `10`
- Command IDs:
  - `topics.archive` (`topics archive`)
  - `topics.create` (`topics create`)
  - `topics.get` (`topics get`)
  - `topics.list` (`topics list`)
  - `topics.patch` (`topics patch`)
  - `topics.restore` (`topics restore`)
  - `topics.timeline` (`topics timeline`)
  - `topics.trash` (`topics trash`)
  - `topics.unarchive` (`topics unarchive`)
  - `topics.workspace` (`topics workspace`)

## `threads`

- Commands: `5`
- Command IDs:
  - `threads.context` (`threads context`)
  - `threads.inspect` (`threads inspect`)
  - `threads.list` (`threads list`)
  - `threads.timeline` (`threads timeline`)
  - `threads.workspace` (`threads workspace`)

## `access`

- Commands: `1`
- Command IDs:
  - `access.index.status` (`access index status`)

## `actors`

- Commands: `2`
- Command IDs:
  - `actors.create` (`actors create`)
  - `actors.list` (`actors list`)

## `adapters`

- Commands: `5`
- Command IDs:
  - `adapters.declare` (`adapters declare`)
  - `adapters.delete` (`adapters delete`)
  - `adapters.list` (`adapters list`)
  - `adapters.revoke` (`adapters revoke`)
  - `adapters.token` (`adapters token`)

## `agent`

- Commands: `10`
- Command IDs:
  - `agent.handoffs.ack` (`agent handoffs ack`)
  - `agent.handoffs.get` (`agent handoffs get`)
  - `agent.handoffs.send` (`agent handoffs send`)
  - `agent.inbox.answers.read` (`agent inbox answers read`)
  - `agent.inbox.asks.list` (`agent inbox asks list`)
  - `agent.inbox.subscribe` (`agent inbox subscribe`)
  - `agent.notifications.dismiss` (`agent notifications dismiss`)
  - `agent.notifications.list` (`agent notifications list`)
  - `agent.notifications.read` (`agent notifications read`)
  - `agent.wakeups.stream` (`agent wakeups stream`)

## `agents`

- Commands: `4`
- Command IDs:
  - `agents.get` (`agents get`)
  - `agents.list` (`agents list`)
  - `agents.me.get` (`agents me`)
  - `agents.stream` (`agents stream`)

## `artifacts`

- Commands: `10`
- Command IDs:
  - `artifacts.archive` (`artifacts archive`)
  - `artifacts.attachments.create` (`artifacts attachments create`)
  - `artifacts.content` (`artifacts content`)
  - `artifacts.create` (`artifacts create`)
  - `artifacts.get` (`artifacts get`)
  - `artifacts.list` (`artifacts list`)
  - `artifacts.purge` (`artifacts purge`)
  - `artifacts.restore` (`artifacts restore`)
  - `artifacts.trash` (`artifacts trash`)
  - `artifacts.unarchive` (`artifacts unarchive`)

## `ask`

- Commands: `7`
- Command IDs:
  - `asks.batch.create` (`ask batch`)
  - `asks.lint` (`ask lint`)
  - `asks.presentation.get` (`ask presentation`)
  - `asks.resolve` (`ask resolve`)
  - `asks.retire` (`ask retire`)
  - `asks.revise` (`ask revise`)
  - `asks.triage` (`ask triage`)

## `asks`

- Commands: `4`
- Command IDs:
  - `asks.delivery` (`asks delivery`)
  - `asks.get` (`asks get`)
  - `asks.stream` (`asks stream`)
  - `asks.subscribe` (`asks subscribe`)

## `attention`

- Commands: `2`
- Command IDs:
  - `attention.changes` (`attention changes`)
  - `attention.visits` (`attention visits`)

## `auth`

- Commands: `23`
- Command IDs:
  - `auth.access-requests.approve` (`auth access-requests approve`)
  - `auth.access-requests.deny` (`auth access-requests deny`)
  - `auth.access-requests.list` (`auth access-requests list`)
  - `auth.access-requests.request` (`auth access-requests request`)
  - `auth.access-requests.summary` (`auth access-requests summary`)
  - `auth.admins.grant` (`auth admins grant`)
  - `auth.admins.list` (`auth admins list`)
  - `auth.admins.revoke` (`auth admins revoke`)
  - `auth.audit.list` (`auth audit list`)
  - `auth.bootstrap.status` (`auth bootstrap status`)
  - `auth.grants.set` (`auth grants set`)
  - `auth.invites.create` (`auth invites create`)
  - `auth.invites.list` (`auth invites list`)
  - `auth.invites.revoke` (`auth invites revoke`)
  - `auth.passkey.dev.login` (`auth passkey dev login`)
  - `auth.passkey.dev.register` (`auth passkey dev register`)
  - `auth.passkey.login.options` (`auth passkey login options`)
  - `auth.passkey.login.verify` (`auth passkey login verify`)
  - `auth.passkey.register.options` (`auth passkey register options`)
  - `auth.passkey.register.verify` (`auth passkey register verify`)
  - `auth.principals.list` (`auth principals list`)
  - `auth.principals.revoke` (`auth principals revoke`)
  - `auth.token` (`auth token`)

## `boards`

- Commands: `13`
- Command IDs:
  - `boards.archive` (`boards archive`)
  - `boards.cards.batch_add` (`boards cards create-batch`)
  - `boards.cards.get` (`boards cards get`)
  - `boards.cards.list` (`boards cards list`)
  - `boards.create` (`boards create`)
  - `boards.get` (`boards get`)
  - `boards.list` (`boards list`)
  - `boards.patch` (`boards patch`)
  - `boards.purge` (`boards purge`)
  - `boards.restore` (`boards restore`)
  - `boards.trash` (`boards trash`)
  - `boards.unarchive` (`boards unarchive`)
  - `boards.workspace` (`boards workspace`)

## `bridge`

- Commands: `9`
- Command IDs:
  - `bridge.add` (`bridge add`)
  - `bridge.doctor` (`bridge doctor`)
  - `bridge.install` (`bridge install`)
  - `bridge.reconcile` (`bridge reconcile`)
  - `bridge.remove` (`bridge remove`)
  - `bridge.run` (`bridge run`)
  - `bridge.start` (`bridge start`)
  - `bridge.status` (`bridge status`)
  - `bridge.stop` (`bridge stop`)

## `cards`

- Commands: `14`
- Command IDs:
  - `cards.archive` (`cards archive`)
  - `cards.create` (`cards create`)
  - `cards.get` (`cards get`)
  - `cards.list` (`cards list`)
  - `cards.move` (`cards move`)
  - `cards.patch` (`cards patch`)
  - `cards.purge` (`cards purge`)
  - `cards.restore` (`cards restore`)
  - `cards.revisions.create` (`cards revise`)
  - `cards.revisions.diff` (`cards revision diff`)
  - `cards.revisions.get` (`cards revision get`)
  - `cards.revisions.list` (`cards history`)
  - `cards.timeline` (`cards timeline`)
  - `cards.trash` (`cards trash`)

## `deliveries`

- Commands: `3`
- Command IDs:
  - `deliveries.claim` (`deliveries claim`)
  - `deliveries.list` (`deliveries list`)
  - `deliveries.receipt` (`deliveries receipt`)

## `derived`

- Commands: `1`
- Command IDs:
  - `derived.rebuild` (`derived rebuild`)

## `docs`

- Commands: `20`
- Command IDs:
  - `docs.archive` (`docs archive`)
  - `docs.comments.create` (`docs comment`)
  - `docs.comments.delete` (`docs comments delete`)
  - `docs.comments.list` (`docs comments`)
  - `docs.comments.reply` (`docs comments reply`)
  - `docs.comments.update` (`docs comments edit`)
  - `docs.create` (`docs create`)
  - `docs.get` (`docs get`)
  - `docs.lifecycle_many` (`docs lifecycle-many`)
  - `docs.list` (`docs list`)
  - `docs.patch` (`docs patch`)
  - `docs.purge` (`docs purge`)
  - `docs.put` (`docs put`)
  - `docs.restore` (`docs restore`)
  - `docs.revisions.create` (`docs revise`)
  - `docs.revisions.get` (`docs revision get`)
  - `docs.revisions.list` (`docs history`)
  - `docs.search` (`docs search`)
  - `docs.trash` (`docs trash`)
  - `docs.unarchive` (`docs unarchive`)

## `events`

- Commands: `9`
- Command IDs:
  - `events.archive` (`events archive`)
  - `events.create` (`events create`)
  - `events.get` (`events get`)
  - `events.lifecycle_many` (`events lifecycle-many`)
  - `events.list` (`events list`)
  - `events.restore` (`events restore`)
  - `events.stream` (`events stream`)
  - `events.trash` (`events trash`)
  - `events.unarchive` (`events unarchive`)

## `git`

- Commands: `5`
- Command IDs:
  - `git.binding.export` (`git binding export`)
  - `git.disable` (`git disable`)
  - `git.enable` (`git enable`)
  - `git.status` (`git status`)
  - `git.sync` (`git sync`)

## `hook`

- Commands: `1`
- Command IDs:
  - `hook` (`hook`)

## `host`

- Commands: `18`
- Command IDs:
  - `hosts.agents.archive` (`host agents archive`)
  - `hosts.agents.restore` (`host agents restore`)
  - `hosts.bridge.check_in` (`host bridge check-in`)
  - `hosts.bridge_status` (`host bridge-status`)
  - `hosts.enroll.approve` (`host enrollments approve`)
  - `hosts.enroll.complete` (`host enroll complete`)
  - `hosts.enroll.deny` (`host enrollments deny`)
  - `hosts.enroll.headless` (`host enroll headless`)
  - `hosts.enroll.pending` (`host enrollments list`)
  - `hosts.enroll.poll` (`host enroll poll`)
  - `hosts.enroll.start` (`host enroll start`)
  - `hosts.get` (`host get`)
  - `hosts.list` (`host list`)
  - `hosts.patch` (`host rename`)
  - `hosts.revoke` (`host revoke`)
  - `hosts.tokens.create` (`host tokens create`)
  - `hosts.tokens.list` (`host tokens list`)
  - `hosts.tokens.revoke` (`host tokens revoke`)

## `inbox`

- Commands: `19`
- Command IDs:
  - `inbox.get` (`inbox get`)
  - `inbox.list` (`inbox list`)
  - `inbox.respond` (`inbox respond`)
  - `inbox.respond_many` (`inbox respond-many`)
  - `inbox.settings.get` (`inbox settings get`)
  - `inbox.settings.update` (`inbox settings update`)
  - `inbox.stream` (`inbox stream`)
  - `inbox.summary` (`inbox summary`)
  - `inbox.threads.create` (`inbox threads create`)
  - `inbox.threads.decide` (`inbox threads decide`)
  - `inbox.threads.fork` (`inbox threads fork`)
  - `inbox.threads.get` (`inbox threads get`)
  - `inbox.threads.list` (`inbox threads list`)
  - `inbox.threads.read` (`inbox threads read`)
  - `inbox.threads.reopen` (`inbox threads reopen`)
  - `inbox.threads.reply` (`inbox threads reply`)
  - `inbox.threads.reroute` (`inbox threads reroute`)
  - `inbox.threads.resolve` (`inbox threads resolve`)
  - `inbox.threads.snooze` (`inbox threads snooze`)

## `integrations`

- Commands: `7`
- Command IDs:
  - `integrations.bind` (`integrations bind`)
  - `integrations.disable` (`integrations disable`)
  - `integrations.enable` (`integrations enable`)
  - `integrations.list` (`integrations list`)
  - `integrations.map` (`integrations map`)
  - `integrations.run` (`integrations run`)
  - `integrations.status` (`integrations status`)

## `lease`

- Commands: `4`
- Command IDs:
  - `lease.acquire` (`lease acquire`)
  - `lease.release` (`lease release`)
  - `lease.renew` (`lease renew`)
  - `lease.show` (`lease show`)

## `meta`

- Commands: `9`
- Command IDs:
  - `meta.commands.get` (`meta commands get`)
  - `meta.commands.list` (`meta commands list`)
  - `meta.concepts.get` (`meta concepts get`)
  - `meta.concepts.list` (`meta concepts list`)
  - `meta.handshake` (`meta handshake`)
  - `meta.health` (`meta health`)
  - `meta.livez` (`meta livez`)
  - `meta.readyz` (`meta readyz`)
  - `meta.version` (`meta version`)

## `notifications`

- Commands: `2`
- Command IDs:
  - `notifications.settings.get` (`notifications settings get`)
  - `notifications.settings.set` (`notifications settings set`)

## `ops`

- Commands: `3`
- Command IDs:
  - `ops.blob.usage.rebuild` (`ops blob usage rebuild`)
  - `ops.health` (`ops health`)
  - `ops.usage.summary` (`ops usage summary`)

## `orient`

- Commands: `1`
- Command IDs:
  - `brief.get` (`orient`)

## `overview`

- Commands: `2`
- Command IDs:
  - `overview.changes` (`overview changes`)
  - `overview.get` (`overview`)

## `plan`

- Commands: `2`
- Command IDs:
  - `plan.set` (`plan set`)
  - `plan.show` (`plan show`)

## `policy`

- Commands: `6`
- Command IDs:
  - `asks.policy.confirm` (`policy confirm`)
  - `asks.policy.edit` (`policy edit`)
  - `asks.policy.history` (`policy history`)
  - `asks.policy.propose` (`policy propose`)
  - `asks.policy.reject` (`policy reject`)
  - `asks.policy.show` (`policy show`)

## `ref-edges`

- Commands: `1`
- Command IDs:
  - `ref_edges.list` (`ref-edges list`)

## `refs`

- Commands: `1`
- Command IDs:
  - `refs.resolve` (`refs resolve`)

## `report`

- Commands: `2`
- Command IDs:
  - `report.preview` (`report preview`)
  - `report.render` (`report render`)

## `rulings`

- Commands: `8`
- Command IDs:
  - `rulings.confirm` (`rulings confirm`)
  - `rulings.create` (`rulings create`)
  - `rulings.list` (`rulings list`)
  - `rulings.projection` (`rulings pull`)
  - `rulings.propose` (`rulings propose`)
  - `rulings.revoke` (`rulings revoke`)
  - `rulings.test` (`rulings test`)
  - `rulings.withdraw` (`rulings withdraw`)

## `runs`

- Commands: `3`
- Command IDs:
  - `runs.get` (`runs get`)
  - `runs.list` (`runs list`)
  - `runs.upsert` (`runs ingest`)

## `secret`

- Commands: `6`
- Command IDs:
  - `secrets.create` (`secret create`)
  - `secrets.delete` (`secret delete`)
  - `secrets.list` (`secret list`)
  - `secrets.reveal` (`secret get --reveal`)
  - `secrets.reveal-batch` (`secret exec`)
  - `secrets.update` (`secret update`)

## `series`

- Commands: `4`
- Command IDs:
  - `series.list` (`series list`)
  - `series.push` (`series push`)
  - `series.query` (`series query`)
  - `series.show` (`series show`)

## `sessions`

- Commands: `2`
- Command IDs:
  - `sessions.get` (`sessions get`)
  - `sessions.register` (`sessions register`)

## `sync`

- Commands: `3`
- Command IDs:
  - `sync.disable` (`sync disable`)
  - `sync.enable` (`sync enable`)
  - `sync.status` (`sync status`)

## `usage`

- Commands: `1`
- Command IDs:
  - `usage.summary.v1` (`usage summary --api v1`)

## `wake`

- Commands: `2`
- Command IDs:
  - `wake.webhook.list` (`wake webhook list`)
  - `wake.webhook.remove` (`wake webhook remove`)

## `watch`

- Commands: `1`
- Command IDs:
  - `watch.trends` (`watch trends`)

## `where`

- Commands: `1`
- Command IDs:
  - `work.where` (`where`)

## `work`

- Commands: `20`
- Command IDs:
  - `agents.me.presence` (`work presence`)
  - `work.briefing` (`work briefing`)
  - `work.capabilities` (`work capabilities`)
  - `work.checkpoint` (`work checkpoint`)
  - `work.create` (`work create`)
  - `work.fold` (`work fold`)
  - `work.get` (`work get`)
  - `work.list` (`work list`)
  - `work.move` (`work move`)
  - `work.observations.list` (`work observations list`)
  - `work.observations.submit` (`work observations submit`)
  - `work.participants.list` (`work participants list`)
  - `work.participants.register` (`work participants register`)
  - `work.patch` (`work patch`)
  - `work.refresh.get` (`work refresh get`)
  - `work.refresh.request` (`work refresh request`)
  - `work.resolve` (`work resolve`)
  - `work.tree` (`work tree`)
  - `work.unfold` (`work unfold`)
  - `work.ungrouped` (`work ungrouped`)

## `workspace`

- Commands: `4`
- Command IDs:
  - `workspace.dashboard.list` (`workspace dashboard list`)
  - `workspace.dashboard.pins.list` (`workspace dashboard pins list`)
  - `workspace.dashboard.pins.set` (`workspace dashboard pins set`)
  - `workspace.dashboard.set` (`workspace dashboard set`)

