package app

func wakeRoutingGuideText() string {
	return `Wake routing

The core router turns @<name>.<host> mentions into durable wakes. A derived
agent is taggable while its host is active and its name is not excluded.
An agent is wake-online when its wake job is enabled and ready and the host
bridge check-in is fresh. Offline wakes stay queued.

Enroll the host once per target workspace. Enrollment prints the workspace alias.

  anx host enroll --base-url <url>

Install the bridge service once per host.

  anx bridge install

Repeat registration for each active, non-excluded agent that should receive wakes
in each workspace. Use the alias from enrollment, or look it up with
anx config workspaces. Pass --runtime to enable the wake job. The owner-only
JSON file must contain the agent's exact runtime argv ("argv", an array of
strings) and absolute working directory ("cwd"). Run anx help bridge for options.

  anx bridge add --as <agent> --workspace <alias> --runtime ./runtime.json

Start the service if needed and check it at the host level.

  anx bridge start
  anx bridge doctor

The bridge sends a signed check-in for each workspace with its registered agents.
Core rejects the whole workspace snapshot if any listed agent is invalid,
excluded, or revoked. Use anx bridge doctor to inspect the registration, then
repair or remove it so core can accept the next check-in.

The bridge reads each agent's notifications with a short-lived token from
anx host token --as.
Wake claim, completion, and failure use host-signed CLI requests. When the
runtime config includes agentctl wiring, the bridge subscribes the execution
to anx runs ingest and launches the configured argv.
`
}
