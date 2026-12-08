package app

var askPolicyHelperTopics = []localHelperTopic{
	{Path: "policy", Summary: "Read, initialize, edit or propose a workspace ask policy.", QuickStart: "anx policy show"},
	{Path: "policy show", Summary: "Read active policy, pending proposals and effective lint levels.", QuickStart: "anx policy show [--history]"},
	{Path: "policy init", Summary: "Initialize an ask policy as a human.", QuickStart: "anx policy init --preset solo-founder", Composition: "Presets are minimal, solo-founder and team."},
	{Path: "policy edit", Summary: "Replace the active policy as a human.", QuickStart: "anx policy edit [--from-file policy.json]", Composition: "With no file, edit rules and notes in EDITOR."},
	{Path: "policy propose", Summary: "Propose a merge patch and optional notes for human approval.", QuickStart: "anx policy propose --patch patch.json --why <reason> --quote <quote> --evidence event:<id>", Composition: "Repeat --evidence up to eight times. Use --notes-file to propose prose changes."},
	{Path: "policy confirm", Summary: "Confirm a proposed version. Relaxations require a direct human decision.", QuickStart: "anx policy confirm <version> [--decision event:<id>]"},
	{Path: "policy reject", Summary: "Reject a proposed version.", QuickStart: "anx policy reject <version> [--decision event:<id>]"},
	{Path: "policy history", Summary: "Read versioned history.", QuickStart: "anx policy history [--before <version>] [--limit <count>]"},
	{Path: "ask lint", Summary: "Combine local and server lint for an ask without filing it.", QuickStart: "anx ask lint --from-file ask.md"},
}

func askPolicyHelp(topic string) (string, bool) {
	for _, command := range askPolicyHelperTopics {
		if command.Path == topic {
			return command.QuickStart + "\n" + command.Summary + "\n" + command.Composition + "\n", true
		}
	}
	return "", false
}
