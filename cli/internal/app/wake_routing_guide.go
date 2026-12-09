package app

func wakeRoutingGuideText() string {
	return `Wake routing

The core router turns @<name>.<host> mentions into durable wakes. A derived
agent is taggable while its host is active and its name is not excluded.
An agent is wake-online when its wake job is enabled and ready and the host
bridge check-in is fresh. Offline wakes stay queued.

Enroll the host once per target workspace, then install the single host
bridge service.

  anx host enroll --base-url <url>
  anx bridge install

Register each active, non-excluded agent that should receive wakes. --adapter
wires a built-in wake runtime (prompt on stdin, no shell) and enables the wake
job; --runtime <json-file> takes an exact runtime argv instead. Run anx help
bridge for options.

  anx bridge add --as <agent> --workspace <alias> --adapter <preset> --cwd <dir>
  anx bridge start
  anx bridge doctor

The bridge sends a signed check-in for each workspace with its registered
agents. It reads each agent's notifications with a short-lived token from
anx host token --as. Wake claim, completion, and failure use host-signed CLI
requests. With agentctl wiring, wakes are launched via agentctl run and
subscribed to anx runs ingest so executions appear in the runs roster.
`
}
