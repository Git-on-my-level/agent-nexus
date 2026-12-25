// Displayed help: raw text on stdout, short by default. The complete reference
// for a topic stays available with --all.

package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
	"agent-nexus-cli/internal/registry"
)

const (
	maxRootHelpBytes = 2048
	maxLeafHelpBytes = 1500
)

// renderHelp prints help and never runs the command. JSON is written only when
// it was requested; jsonErrors selects the format of an unknown-topic error.
func (a *App) renderHelp(args []string, jsonRequested, jsonErrors bool) int {
	all := false
	words := []string{}
	for _, arg := range args {
		switch {
		case arg == "--all":
			all = true
		case isHelpToken(arg):
		default:
			words = append(words, arg)
		}
	}
	topic := strings.Join(words, " ")
	text, data := "", map[string]any{}
	switch {
	case topic == "" && all:
		text = a.rootUsageTextAll()
		data = map[string]any{"help_text": text, "topics": runtimeHelpDocTopics()}
	case topic == "":
		text = a.rootUsageText()
		data = map[string]any{
			"usage":    "anx <command> [flags]",
			"commands": coreCommands,
			"setup":    []string{"anx doctor", "anx host enroll", "anx help onboarding|enroll|tokens|secrets|bridge"},
			"api":      "anx api <operationId> [--param k=v] [--json-body <json>]",
			"topic":    "anx help <command> --json",
			"all":      "anx help --all --json",
		}
	default:
		full, ok := helpTopicText(topic)
		if parent := strings.Join(words[:len(words)-1], " "); !ok && parent != "" && slices.Contains(subcommandNames(parent), words[len(words)-1]) {
			full, ok = helpTopicText(parent) // A real command documented by its group.
			topic = parent
		}
		if leaf := longestHelpTopic(words); !ok && leaf != "" && len(subcommandNames(leaf)) == 0 {
			full, ok = helpTopicText(leaf) // The other words are the command's arguments.
			topic = leaf
		}
		if !ok {
			return a.renderError(resolveMachineCommandIdentity("help"), jsonErrors, errnorm.Usage("unknown_command", unknownHelpTopicMessage(topic)))
		}
		text = full
		if !all {
			text = compactHelp(topic, full)
		}
		data = map[string]any{"topic": topic, "side_effect_class": commandSideEffectClass(topic), "help_text": text}
	}
	return a.printHelp(text, data, jsonRequested)
}

func (a *App) printHelp(text string, data map[string]any, jsonRequested bool) int {
	if jsonRequested {
		if err := output.WriteEnvelopeJSON(a.Stdout, output.Envelope{OK: true, Command: "help", Result: data}); err != nil {
			return 1
		}
		return 0
	}
	a.writeOutput(a.Stdout, strings.TrimRight(text, "\n")+"\n")
	return 0
}

type coreCommand struct {
	Command string `json:"command"`
	Summary string `json:"summary"`
	Effect  string `json:"side_effect_class"`
}

// coreCommands is the public surface: root help and its JSON form share it.
var coreCommands = []coreCommand{
	{"orient", "Your brief: answers, open asks, initiatives, next step", "read_only"},
	{"work list|get|start|create", "Find and pick up work (alias: cards)", "remote_coordination_write"},
	{"context <card> [--brief]", "Everything about one card", "read_only"},
	{`note <card> "<text>" [--next <when> "<what>"]`, "Post progress, promise the next step", "remote_coordination_write"},
	{"ask <title> --situation --impact --recommend --why", "Request a human decision", "remote_coordination_write"},
	{"await <ask-id>", "Wait for an answer", "read_only"},
	{"inbox", "List inbox threads", "read_only"},
	{"thread <thread-ref>", "Read one inbox thread", "read_only"},
	{`reply <thread-ref> "<message>" ` + inboxReplyFlags, "Answer an inbox thread", "remote_coordination_write"},
	{`tell <card> "<headline>"`, "Tell a human something; no answer needed", "remote_coordination_write"},
	{"plan show|set|step <card>", "Read or change an initiative's plan", "remote_coordination_write"},
	{"done [card] --evidence <url|ref>", "Resolve with evidence", "remote_coordination_write"},
	{"rulings", "Read, check and propose standing rulings", "remote_coordination_write"},
	{"link <ref>", "Browser link to share with a human", "read_only"},
	{"series push <name> <value>", "Push one live data point", "remote_coordination_write"},
}

func (a *App) rootUsageText() string {
	var b strings.Builder
	b.WriteString("anx - Agent Nexus CLI\n\nUsage: anx <command> [flags]\n\nCore loop:\n")
	for _, command := range coreCommands {
		if len(command.Command) > 30 {
			fmt.Fprintf(&b, "  %s\n  %-30s %s\n", command.Command, "", command.Summary)
			continue
		}
		fmt.Fprintf(&b, "  %-30s %s\n", command.Command, command.Summary)
	}
	b.WriteString(`
A work item is a card (card:<handle>); a project is a topic.

Setup: anx doctor; anx host enroll; anx help onboarding|enroll|tokens|secrets|bridge
API:   anx api <operationId> [--param k=v] [--json-body <json>]
Help:  anx help <command>; anx help --all

Output: compact JSON; --text for a short text view. Lists: --limit, --all.
Global flags: --json, --text, --workspace, --as, --base-url, --timeout, --verbose
Errors: one line on stderr. Exit 2 usage, 3 not found, 4 conflict, 5 auth,
6 network or unknown outcome, 8 timeout.
`)
	return b.String()
}

// curatedHelp replaces the generated short form where a workflow needs prose.
var curatedHelp = map[string]string{
	"ask": `anx ask <title>: ask a human for a decision (remote_coordination_write)

Usage: anx ask "<question>" --situation <text> --impact <text> --recommend <answer> --alt <answer> --why <text>
       anx ask --from-file ask.md

Example:
  anx ask --template decision > ask.md   # edit it, then:
  anx ask --from-file ask.md --subject-ref card:<handle>

Flags:
  --situation <text>       What is happening: baseline, change, key numbers
  --impact <text>          Who is affected and why it matters
  --recommend, --alt <text>  Answer buttons; a decision needs at least one of each
  --why <text>             Reason and tradeoff for the recommendation
  --approval               Approve-or-decline ask; --alt is optional
  --review-link "Label=URL"  What the human must look at (repeatable)
  --subject-ref card:<handle>  Card the ask is about
  --thread-id thread:<handle>  Post on an existing thread
  --by <when>, --default <answer>  Deadline and what applies then
  --delivery await|resume|batch|none  How the answer reaches you
  --preview                Render and lint locally; creates nothing
  --dry-run                Validate and print the request

Repeating an open ask returns it, so a retry is safe. Then: anx await <ask-id>
Also: ask retire|revise|withdraw|batch|lint. Nothing to decide? anx tell
`,
	"work": `anx work: find, pick up and update work

A work item is a card, addressed as card:<handle>. "work" is the main noun;
"anx cards" is an alias family for card records (messages, revisions, columns).

Usage: anx work <command> [flags]

  work list [--project-ref <topic>] [--phase <phase>] [--owner me]  Find work
  work get <card>          Read one item
  work start [card]        Take a card and start it
  work create --title <text> [--under <ref|path> | --initiative]
  work block <why> [card]  Mark blocked; --ask also files a decision request
  work move <card> --under <ref|path>, work tree [ref]  Organize the outline
  work patch <card> --from-file <path|->  Change fields
  work briefing <card>     Portable context for a handoff

Example: anx work list --owner me --limit 10

Progress and completion are top-level verbs: anx note, anx context, anx done.
`,
	"cards": `anx cards: card records behind "anx work"

A card is a work item. Use "anx work" to find, start and create work; use
"anx cards" for the record itself. Refs are the same: card:<handle>.

Usage: anx cards <command> [flags]

  cards list [--board <board>] [--limit 20 | --all]  List cards
  cards get <card>         Read one card
  cards create --title <text> [--board <board>] [--body-file <path>]
  cards message|messages|reply <card>  Card conversation
  cards revise <card> --body-file <path>  Change title or body
  cards move <card> --column <column>     Change workflow column
  cards assign <card> --assignee-ref me   Change assignees
  cards resolve|reopen <card>             Finish or reopen
  cards history|revision|patch            Record versions and raw patches
  cards archive|unarchive|trash|restore|purge  Lifecycle

Example: anx cards list --board board:<handle>
`,
}

func compactHelp(topic, full string) string {
	topic = strings.Join(strings.Fields(topic), " ")
	key := strings.TrimPrefix(topic, "debug ")
	if key == "review" || key == "escalate" {
		return strings.ReplaceAll(curatedHelp["ask"], "anx ask", "anx "+key)
	}
	if text, ok := curatedHelp[key]; ok {
		return text
	}
	generated := strings.Contains(full, "Generated Help: ") || strings.Contains(full, "Local Help: ")
	if !generated && len(full) <= maxLeafHelpBytes {
		return full
	}
	more := "\nMore: anx help " + topic + " --all\n"
	if text, ok := leafHelp(topic, key, more); ok {
		return text
	}
	if generated {
		if text, ok := groupHelp(topic, more); ok {
			return text
		}
	}
	return clipHelp(full, more)
}

// clipHelp keeps whole lines, or whole sentences of a long line.
func clipHelp(text, more string) string {
	text = strings.TrimSpace(text)
	budget := maxLeafHelpBytes - len(more)
	if len(text) <= budget {
		return text + "\n"
	}
	cut := text[:budget]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	if end := strings.LastIndex(cut, "\n"); end > budget/2 {
		cut = cut[:end]
	} else if end := strings.LastIndex(cut, ". "); end > 0 {
		cut = cut[:end+1]
	}
	return strings.TrimRight(cut, "\n ") + "\n" + more
}

type helpFlag struct{ name, description string }

// leafHelp builds help for one command from its structured metadata: summary,
// usage, one example and its own flags.
func leafHelp(topic, key, more string) (string, bool) {
	helper, isHelper := localHelperTopicByPath(key)
	meta, _ := runtimeHelpRegistry()
	command, registered := commandByCLIPath(meta.Commands, mapRuntimePathToRegistryPath(key))
	isCommand := registered && runtimeSupportsCommand(command.CommandID)
	work, isWork := workCommands[key]
	if !isHelper && !isCommand && !isWork {
		return "", false
	}

	summary := firstNonEmpty(helper.Summary, work.summary, command.Summary, command.Why)
	usage := ""
	if strings.HasPrefix(helper.QuickStart, "anx ") {
		usage = helper.QuickStart
	}
	example := ""
	if len(helper.Examples) > 0 {
		example = helper.Examples[0]
	} else if len(command.Examples) > 0 {
		example = runtimeCommandFromRegistryCommand(command.Examples[0].Command)
	}
	if usage == "" {
		usage = "anx " + topic
		for _, name := range command.PathParams {
			usage += " <" + strings.ReplaceAll(name, "_", "-") + ">"
		}
		if work.idFlag != "" {
			usage = "anx " + topic + " <ref>"
		}
		if work.body {
			usage += " --from-file <path|->"
		} else if work.optionalBody {
			usage += " [--from-file <path|->]"
		}
		usage += " [flags]"
	}

	flags := leafFlags(key, helper, command)
	inputs := leafInputs(command)
	human := ""
	if registered && commandRequiresHuman(command) {
		human = "\nHuman authorization: may need a signed-in browser session.\n"
	}
	if stability, stable := loopTierStability(key); stable {
		human += "\nStability: " + stability + "\n"
	}
	render := func(width int) string {
		var b strings.Builder
		fmt.Fprintf(&b, "anx %s: %s (%s)\n\nUsage: %s\n", topic, clipSentence(summary, 320), commandSideEffectClass(key), clipSentence(usage, 320))
		if example != "" && len(example) <= 300 {
			fmt.Fprintf(&b, "\nExample: %s\n", strings.TrimSpace(example))
		}
		if len(flags) > 0 {
			b.WriteString("\nFlags:\n")
			bare := []string{}
			for _, flag := range flags {
				description := clipSentence(flag.description, width)
				if description == "" {
					bare = append(bare, flag.name)
					continue
				}
				fmt.Fprintf(&b, "  %-24s %s\n", flag.name, description)
			}
			writeWrapped(&b, bare)
		}
		b.WriteString(inputs + human)
		return qualifyDiagnosticExamples(b.String()) + more
	}
	for _, width := range []int{160, 90, 55, 0} {
		if text := render(width); len(text) <= maxLeafHelpBytes {
			return text, true
		}
	}
	inputs = ""
	if text := render(0); len(text) <= maxLeafHelpBytes {
		return text, true
	}
	return clipHelp(render(0), more), true
}

// leafFlags merges described flags with the names the usage check accepts, so
// help never omits a flag the command takes.
func leafFlags(key string, helper localHelperTopic, command registry.Command) []helpFlag {
	flags := []helpFlag{}
	seen := map[string]bool{}
	add := func(name, description string) {
		name = strings.TrimSpace(name)
		description = strings.TrimSpace(description)
		if strings.HasPrefix(description, "Accepted by ") {
			description = ""
		}
		id := strings.TrimLeft(strings.Fields(name + " -")[0], "-")
		id, _, _ = strings.Cut(id, "=")
		if name == "" || seen[id] {
			return
		}
		seen[id] = true
		flags = append(flags, helpFlag{name, description})
	}
	for _, flag := range helper.Flags {
		add(flag.Name, flag.Description)
	}
	if command.CLIInput != nil {
		for _, flag := range command.CLIInput.Flags {
			description := flag.Description
			if flag.Required {
				description = strings.TrimSpace("Required. " + description)
			}
			add("--"+flag.Name, description)
		}
	}
	specs := preflightFlagSpecs()[key]
	names := make([]string, 0, len(specs))
	for name := range specs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if specs[name].kind == preflightFlagString {
			add("--"+name+" <value>", "")
		} else {
			add("--"+name, "")
		}
	}
	if _, bounded := boundedLists[key]; bounded {
		if !seen["limit"] {
			add("--limit <n>", "Rows to return (default 20)")
		}
		add("--all", "Return every row")
	}
	return flags
}

func leafInputs(command registry.Command) string {
	schema := command.BodySchema
	if schema == nil || len(schema.Required)+len(schema.Optional) == 0 {
		return ""
	}
	names := func(fields []registry.BodyField) string {
		out := make([]string, len(fields))
		for i, field := range fields {
			out[i] = field.Name
		}
		return strings.Join(out, ", ")
	}
	text := "\nJSON body:"
	if len(schema.Required) > 0 {
		text += " required " + names(schema.Required)
	}
	if optional := names(schema.Optional); optional != "" && len(optional) <= 300 {
		if len(schema.Required) > 0 {
			text += ";"
		}
		text += " optional " + optional
	}
	return text + "\n"
}

func groupHelp(topic, more string) (string, bool) {
	key := strings.TrimPrefix(topic, "debug ")
	summaries := map[string]string{}
	summary := ""
	for _, doc := range runtimeHelpDocTopics() {
		if doc.Path == key {
			summary = doc.Summary
		}
		if rest, ok := strings.CutPrefix(doc.Path, key+" "); ok && !strings.Contains(rest, " ") {
			if doc.Summary != "Nested generated help topic." {
				summaries[rest] = doc.Summary
			}
		}
	}
	names := subcommandNames(topic)
	if len(names) == 0 {
		return "", false
	}
	for _, width := range []int{100, 60, 40, 0} {
		var b strings.Builder
		heading := "anx " + topic
		if summary != "" {
			heading += ": " + clipSentence(summary, 200)
		}
		fmt.Fprintf(&b, "%s\n\nUsage: anx %s <command> [flags]\n\nCommands:\n", heading, topic)
		bare := []string{}
		for _, name := range names {
			if description := clipSentence(summaries[name], width); description != "" {
				fmt.Fprintf(&b, "  %-20s %s\n", name, description)
			} else {
				bare = append(bare, name)
			}
		}
		writeWrapped(&b, bare)
		fmt.Fprintf(&b, "\nOne command: anx help %s <command>%s", topic, more)
		if b.Len() <= maxLeafHelpBytes {
			return b.String(), true
		}
	}
	return "", false
}

// clipSentence shortens text to at most width bytes, ending at a sentence or
// clause when it can. Width 0 drops it.
func clipSentence(text string, width int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= width {
		return text
	}
	if width <= 0 {
		return ""
	}
	cut := text[:width]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	if end := strings.LastIndex(cut, ". "); end > 0 {
		return cut[:end+1]
	}
	if end := strings.LastIndex(cut, "; "); end > 0 {
		return cut[:end]
	}
	if end := strings.LastIndex(cut, " "); end > 0 {
		cut = cut[:end]
	}
	return strings.TrimRight(cut, ",;:([ ") + "…"
}

func writeWrapped(b *strings.Builder, words []string) {
	line := " "
	for _, word := range words {
		if len(line)+len(word) > 76 {
			b.WriteString(line + "\n")
			line = " "
		}
		line += " " + word
	}
	if strings.TrimSpace(line) != "" {
		b.WriteString(line + "\n")
	}
}
