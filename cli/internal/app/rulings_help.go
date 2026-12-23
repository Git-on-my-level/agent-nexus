package app

func rulingHelp(topic string) (string, bool) {
	if topic == "rulings" {
		return rulingsUsage() + "\nRead operating rules with list and show. Humans confirm proposals in Decide, or answer one ask an agent cites with confirm.\n" +
			"Use ruling: R-YYYYMMDD-NN in instructions. Run check to catch outdated references.\n" +
			"Help: anx help rulings list|show|pull|check|propose|import|withdraw|confirm|test\n", true
	}
	for _, command := range rulingHelperTopics {
		if command.Path == topic {
			return command.QuickStart + "\n" + command.Summary + "\n" + command.Composition + "\n", true
		}
	}
	return "", false
}

var rulingHelperTopics = []localHelperTopic{
	{Path: "rulings test", Summary: "Evaluate a matcher without filing or recording a use.", QuickStart: "anx rulings test R-YYYYMMDD-NN --ask-file ask.md"},

	{Path: "rulings list", Summary: "Read active operating and answer rulings. Include history with --include-revoked.", QuickStart: "anx rulings list [--include-revoked]", Flags: []localHelperFlag{{Name: "--include-revoked", Description: "Include inactive history and proposals."}}},
	{Path: "rulings show", Summary: "Look up a ruling by date ID or alias.", QuickStart: "anx rulings show <id-or-alias>"},
	{Path: "rulings pull", Summary: "Refresh the local projection, even within its TTL.", QuickStart: "anx rulings pull"},
	{Path: "rulings check", Summary: "Check local citations. Exit 0 for clean, 1 for findings, and 2 for usage or index errors.", QuickStart: "anx rulings check [paths...] [--surfaces FILE] [--strict-legacy]", Flags: []localHelperFlag{{Name: "--surfaces <file>", Description: "Select tracked files by include, exclude and live_include globs."}, {Name: "--strict-legacy", Description: "Flag bare active legacy citations."}}},
	{Path: "rulings propose", Summary: "Send an operating ruling for human confirmation in Decide.", QuickStart: "anx rulings propose --id-date YYYY-MM-DD --scope account|workspace --topic <topic> --body-file <md> --quote <text>", Composition: "--id-date also accepts a pinned R-YYYYMMDD-NN. Repeat --relation supersedes|amends|independent:R-YYYYMMDD-NN and --alias as needed. Add --match topic=workflow-edit, optional --regex, and --effect surface|tell|answer.", Flags: []localHelperFlag{{Name: "--id-date <id-or-date>"}, {Name: "--scope <scope>"}, {Name: "--topic <topic>"}, {Name: "--body-file <path>"}, {Name: "--quote <text>"}, {Name: "--alias <name>"}, {Name: "--relation <kind:id>"}, {Name: "--title <title>"}}},
	{Path: "rulings withdraw", Summary: "Withdraw unconfirmed proposals and free their names. Agents withdraw their own; the workspace ops agent may withdraw another agent's proposal with --superseded-by and --reason. Humans may withdraw any. A ruling still related to one in the set fails the request, so withdraw related proposals together.", QuickStart: "anx rulings withdraw R-YYYYMMDD-NN... [--superseded-by R-YYYYMMDD-NN --reason text]", Composition: "To merge proposals, withdraw them, then propose the merged ruling with --alias for each withdrawn date ID and legacy name.", Flags: []localHelperFlag{{Name: "--superseded-by <id>", Description: "Active ruling in the same scope and topic that replaces these proposals."}, {Name: "--reason <text>", Description: "Why the proposals are withdrawn. Required with --superseded-by for a non-author ops agent."}}},
	{Path: "rulings confirm", Summary: "Confirm proposals on a human's answered ask. The ask must list each ruling's content_digest (see rulings show --json) and must not be revised; the human must answer exactly Confirm all or Confirm <id>. A human can use --mode shadow to observe matches or --mode live to apply effects allowed by workspace policy.", QuickStart: "anx rulings confirm R-YYYYMMDD-NN... --decision event:<id>", Composition: "Ask first: anx ask listing each content_digest with proposals Confirm all and Hold, then anx await <ask-id>. Pass the ask's event ref as --decision for a prose ruling or a surface matcher.", Flags: []localHelperFlag{{Name: "--decision <event-ref>", Description: "event:<ask-id> of the ask the human answered with Confirm."}}},
	{Path: "rulings import", Summary: "Import a rulings index as one human confirmation in Decide, never one card per ruling.", QuickStart: "anx rulings import --file index.json --dry-run, then anx rulings import --file index.json --decision event:<ask-id>", Composition: "Only active rows are imported: spent, superseded, revoked and historical rows need no decision, so they are skipped and a relation that names only them is dropped. --dry-run validates against live projections and prints, per destination workspace, each active row's content_digest and a confirm_ask text. File that text as one anx ask with proposals Confirm all and Hold, anx await it, then rerun with --decision: the import proposes the active rows not yet in the workspace and confirms every row on that answer. One ask covers one workspace, so a --decision import whose rows target several workspaces is refused; split the index. If a confirmation is refused, the rows confirmed so far stay, the rest of this run's proposals are withdrawn together (by related group if that is refused), and any that cannot be withdrawn are named. Version 2 adds required scope (account or workspace:<alias>), topic, body and source_quote to each generated index row. Account rows go to the selected workspace. Supply relationships in relations as {kind, ruling_id} objects. Each legacy supersedes target needs a matching typed relation. Version 1 retains heading-based defaults and emits a warning.", Flags: []localHelperFlag{{Name: "--file <path>", Description: "Generated schema version 1 or 2 index."}, {Name: "--max-entries <count>", Description: "Maximum entries per import. Default 1000."}, {Name: "--dry-run", Description: "Validate against live projections and print the one confirmation ask, without submitting."}, {Name: "--decision <event-ref>", Description: "event:<ask-id> of the answered confirmation ask. Required unless --dry-run."}}},
}

func init() {
	localHelperTopics = append(localHelperTopics, rulingHelperTopics...)
	localHelperTopics = append(localHelperTopics, askPolicyHelperTopics...)
}
