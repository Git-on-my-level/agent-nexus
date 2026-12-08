package app

func wakeRoutingGuideText() string {
	return `Wake routing

The core router turns @<name>.<host> mentions into durable wakes. A derived
agent is taggable while its host is active and its name is not excluded.
An agent is wake-online when its wake job is enabled and ready and the host
bridge check-in is fresh. Offline wakes stay queued.

Enroll the host in each target workspace and install one bridge per host.
For each active, non-excluded agent that should receive wakes, register it in
its workspace with bridge add. Pass --runtime to enable the wake job. The
owner-only JSON file must contain the agent's exact runtime argv and absolute
cwd. See "Exact runtime commands" in cli/docs/host-bridge.md for the file format.

  anx host enroll --workspace <alias>
  anx bridge install
  anx bridge add --as <agent> --workspace <alias> --runtime ./runtime.json
  anx bridge start
  anx bridge doctor

The bridge verifies its registered roster before check-in. It reads each
agent's notifications with a short-lived token from anx host token --as.
Wake claim, completion, and failure use host-signed CLI requests. When the
runtime config includes agentctl wiring, the bridge subscribes the execution
to anx runs ingest and launches the configured argv.
`
}
