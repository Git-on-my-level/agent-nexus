// The help people and agents see on `--help`: raw text, short enough to read
// every time. The full reference text stays in help_generated.go and is
// printed by `anx debug meta doc <topic>`.

package app

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
	"agent-nexus-cli/internal/registry"
)

const (
	rootHelpMaxBytes = 2048
	leafHelpMaxBytes = 1500
)

func (a *App) rootUsageText() string {
	return `anx - Agent Nexus CLI

Usage: anx [--as <name>] [--workspace <alias>] <command> [--text]

Core loop:
  orient                        Your brief: answers, open asks, initiatives, next step
  work list|get|create|start    Find, read, file and start work (a work item is a card)
  context <card>                Everything about one card
  note <card> "<text>" [--next <when> "<what>"] [--evidence <ref>]
                                Post progress and renew the promise
  ask "<title>" --situation .. --impact .. --recommend .. --why ..
                                Request a human decision
  await <ask|card>              Wait for the answer
  inbox / thread <ref>          List inbox threads / read one
  reply <ref> "<message>" (--ask | --update | --resolve)
  tell <card> "<headline>"      Inform a human; needs no answer
  done [card] --evidence <ref>  Resolve with evidence
  rulings                       Read, check and propose standing rulings
  plan show|set|step <card>     Read or change a plan
  where <text>                  Find the card something belongs under
  link <ref>                    Browser link for a human

Also: docs, topics, boards, report, policy, series push
"anx cards" is the older name for work; its commands still work.

Setup: anx doctor; anx help enroll|tokens|secrets|adapters|bridge; anx help onboarding
Skill: anx install skill --path ./SKILL.md
All other create/read/update/delete: anx api <operationId> [--param k=v] [--json-body <json>]
Help: anx help <command>; every command: anx help --all

Output: one line of JSON; --text for a short human view; --verbose for full detail.
Errors: one JSON line on stderr {code,message,retryable,write_sent,next}.
Exit: 0 ok, 2 usage, 3 not found, 4 conflict, 5 auth, 6 unavailable or outcome unknown, 8 timeout
`
}

// bareGroups are commands that only hold subcommands. Named alone they print
// help and never act.
var bareGroups = map[string]bool{
	"access": true, "adapters": true, "api": true, "artifacts": true, "attention": true, "auth": true,
	"boards": true, "bridge": true, "cards": true, "config": true, "deliveries": true, "docs": true,
	"draft": true, "git": true, "host": true, "import": true, "install": true, "integrations": true,
	"lease": true, "meta": true, "notifications": true, "plan": true, "provenance": true,
	"report": true, "runs": true, "secret": true, "series": true, "skills": true, "sync": true,
	"topics": true, "wake": true, "work": true,
}

// helpRequest decides, from argv alone, whether this call only asks for help.
func helpRequest(args []string, flagged bool) (topic string, all bool, help bool) {
	if len(args) > 0 && (args[0] == "help" || flagged) {
		if args[0] == "help" {
			args = args[1:]
		}
		for len(args) > 0 && isHelpToken(args[len(args)-1]) {
			args = args[:len(args)-1]
		}
		if len(args) == 1 && args[0] == "--all" {
			return "", true, true
		}
		return strings.Join(args, " "), false, true
	}
	if flagged || len(args) == 0 {
		return "", false, true
	}
	if topic, ok := commandHelpTopic(args); ok {
		return topic, false, true
	}
	if len(args) == 1 && bareGroups[args[0]] {
		if _, ok := helpTopicText(args[0]); ok {
			return args[0], false, true
		}
	}
	return "", false, false
}

// renderHelp prints raw text; only an explicit --json wraps it in an envelope.
func (a *App) renderHelp(topic string, all, jsonMode, explicitJSON bool) int {
	var text string
	switch {
	case all:
		text = a.rootUsageTextAll()
	case topic == "":
		text = a.rootUsageText()
	default:
		var ok bool
		if text, ok = compactHelpText(topic); !ok {
			return a.renderError(resolveMachineCommandIdentity("help"), jsonMode, errnorm.Usage("unknown_command", unknownHelpTopicMessage(topic)))
		}
	}
	if !explicitJSON || !jsonMode {
		a.writeOutput(a.Stdout, strings.TrimRight(text, "\n")+"\n")
		return 0
	}
	envelope := output.Envelope{OK: true, Command: "help", Result: helpEnvelopeResult(topic, text, all)}
	if err := output.WriteEnvelopeJSON(a.Stdout, envelope); err != nil {
		return 1
	}
	return 0
}

// helpEnvelopeResult is the --json form of help. Only `help --all` carries the
// complete topic catalog; the root form names the core commands.
func helpEnvelopeResult(topic, text string, all bool) map[string]any {
	data := map[string]any{"help_text": text, "topic": topic}
	switch {
	case all:
		data["topics"] = runtimeHelpDocTopics()
	case topic == "":
		commands := make([]map[string]any, 0, len(coreCommands))
		for _, name := range coreCommands {
			commands = append(commands, map[string]any{"path": name, "side_effect_class": commandSideEffectClass(name)})
		}
		data["commands"] = commands
		data["all"] = "anx help --all --json"
	default:
		data["side_effect_class"] = commandSideEffectClass(topic)
	}
	return data
}

var coreCommands = []string{
	"orient", "work list", "work get", "work create", "work start", "context", "note", "ask", "await",
	"inbox", "thread", "reply", "tell", "done", "rulings", "plan show", "where", "link",
}

// guideTopics are documents, not command help; they print whole.
var guideTopics = map[string]bool{
	"onboarding": true, "concepts": true, "primitives": true, "primitives guide": true,
	"agent-guide": true, "agent-bridge": true, "agent bridge": true, "wake-routing": true,
	"wake routing": true, "host identity": true, "env": true,
}

// shortHelp holds hand-written help for loop verbs whose reference is long.
var shortHelp = map[string]string{
	"ask": `anx ask "<title>" --situation <text> --impact <text> --recommend <answer> --why <text> --alt <answer>

Request a human decision. Write to a busy boss with no context, in plain words.
  --situation     the baseline, what changed and the key numbers
  --impact        who is affected and why it matters
  --recommend     the action you propose; --why gives the reason and tradeoff
  --alt           another answer button (repeatable; a decision needs one)
  --alternative   what each other choice costs
  --if-no-answer  what happens or stays blocked
  --subject-ref card:<slug>    the card it is about (default: current card)
  --subject-key ns:value       what is decided; repeats return the open ask
  --review-link "Label=URL"    something the human must look at (repeatable)
  --approval                   approve-or-decline ask; --alt is optional
  --by <when>                  deadline
  --thread-id thread:<handle>  post onto an existing inbox thread
  --from-file ask.md           read it all from Markdown with frontmatter
  --preview                    render and lint locally, send nothing

Example: anx ask --template decision > ask.md && anx ask --from-file ask.md --preview
Also: ask batch|retire|revise|withdraw|presentation. Next: anx await <ask-id>
Nothing to decide? Use anx tell.
Side effect: remote_coordination_write
Reference: anx debug meta doc ask
`,
	"await": `anx await <ask-id|card-ref|access-request:<id>> [flags]
anx await --answers [flags]

Wait for an answer, a card state or an access decision (read_only).
  --timeout <dur>     stop after this long (exit 8)
  --deadline <when>   wait until an absolute time instead (exit 14); survives re-arming
  --until answered|state=<phase>   default: answered, or state=done for a card
  --stop-on-followup  return when the human replies without deciding
  --answers           wait for any answer this session has not seen
  --settle <dur>      with --answers: keep collecting this long (default 20s)
  --all               with --answers: include this agent's other sessions

Exit: 0 answered, approved or skipped; 9 rejected; 10 needs_context; 11 withdrawn; 12 expired
Example: anx await event:<ask-id> --timeout 10m
Reference: anx debug meta doc await
`,
	"work": `anx work <command>

A work item is a card: a commitment with an owner, a promise and evidence.
"anx cards" is the older name for the same records and still works.

  list [--limit <n>]            Find work; anx work ls <path> lists one level
  get <ref>                     Read one item (anx context <ref> adds its thread)
  create --title <text> [--under <ref|path>]
                                File work; without a parent it waits in Unsorted
  start [card]                  Take it and mark it active
  block <why> [card] [--ask --recommend <answer>]
                                Say what stops it, and optionally ask a human
  measure <card> --label <text> --direction up|down --target <n>
                                The number a goal is judged by
  cadence <card> --every <duration>
  receipt <card> --run-id <id> --outcome <acted|measured|no_op|infra_error> --summary <text>
                                Recurring work

Progress and completion: anx note <card> "<text>", anx done [card] --evidence <ref>.
Placement: anx where <text>, anx tree [ref], anx mv <ref> --under <ref>.
Example: anx work create --title "Ship the importer" --under card:<handle>
Help: anx help work <command>
Reference: anx debug meta doc work
`,
	"note": `anx note <card> ["<text>"] [flags]

Post progress on a card and renew its promise (remote_coordination_write).
  --next <when> ["<what>"]  the next promise: YYYY-MM-DD, RFC3339, or 36h / 2d
  --evidence <url|ref>      repeatable, at most 8; resets the promise clock
  --met                     this note fulfils the live promise
  --decided-by <who>        records a decision a human made outside ANX

A note with --next or --evidence starts a card that has not started when you
own it or nobody does. Rerunning the same note after a timeout never posts twice.
Example: anx note card:<handle> "Tests pass" --evidence <url> --next 2d "Ship it"
Reference: anx debug meta doc note
`,
}

var groupNotes = map[string]string{
	"cards":        "cards is the older name for work; both read the same records and these commands still work. Prefer: anx work list|get|create|start, anx note, anx done.",
	"integrations": "Disabled until explicitly enabled.",
	"boards":       "A board is a view over work. Most agents need only anx work.",
}

var globalFlagBlock = regexp.MustCompile(`(?s)\n*Global flags:\n.*?--timeout <duration>`)

// compactHelpText is the help shown for one topic, within leafHelpMaxBytes
// unless the topic is a guide.
func compactHelpText(topic string) (string, bool) {
	topic = strings.Join(strings.Fields(topic), " ")
	full, ok := helpTopicText(topic)
	if !ok {
		return "", false
	}
	path := strings.TrimPrefix(topic, "debug ")
	if guideTopics[path] {
		return full, true
	}
	if path == "review" || path == "escalate" {
		return shortHelp["ask"], true
	}
	if text := shortHelp[path]; text != "" {
		if stability, stable := loopTierStability(path); stable {
			text += "Stability: " + stability + "\n"
		}
		return text, true
	}
	short := strings.TrimRight(globalFlagBlock.ReplaceAllString(full, ""), "\n") + "\n"
	note := groupNotes[path]
	generated := strings.HasPrefix(short, "Generated Help:") || strings.HasPrefix(short, "Local Help:")
	if !generated && note == "" && len(short) <= leafHelpMaxBytes {
		return short, true
	}
	if text, ok := groupHelp(topic, path, note); ok {
		return text, true
	}
	if text, ok := leafHelp(topic, path); ok {
		return text, true
	}
	if len(short) <= leafHelpMaxBytes {
		return short, true
	}
	return cutHelp(short, topic), true
}

func helpReference(topic string) string {
	if _, ok := runtimeHelpDocTopicByPath(strings.TrimPrefix(topic, "debug ")); !ok {
		return ""
	}
	return "Reference: anx debug meta doc " + strings.TrimPrefix(topic, "debug ") + "\n"
}

func groupHelp(topic, path, note string) (string, bool) {
	var names, rows []string
	for _, item := range runtimeHelpDocTopics() {
		if rest, ok := strings.CutPrefix(item.Path, path+" "); ok && !strings.Contains(rest, " ") {
			names = append(names, rest)
			rows = append(rows, fmt.Sprintf("  %-14s %s", rest, firstSentence(item.Summary, 80)))
		}
	}
	if len(names) < 2 {
		return "", false
	}
	sort.Strings(names)
	sort.Strings(rows)
	head := "anx " + topic + " <command>\n\n"
	if note != "" {
		head += note + "\n\n"
	}
	tail := "\nHelp: anx help " + topic + " <command>\n"
	if text := head + "Commands:\n" + strings.Join(rows, "\n") + "\n" + tail; len(text) <= leafHelpMaxBytes {
		return text, true
	}
	return head + "Commands: " + strings.Join(names, ", ") + "\n" + tail, true
}

// leafHelp renders one command from its metadata: summary, usage, flags and
// one example.
func leafHelp(topic, path string) (string, bool) {
	helper, isHelper := localHelperTopicByPath(path)
	command, isCommand := generatedCommandByPath(path)
	work, isWork := workCommands[path]
	if !isHelper && !isCommand && !isWork {
		return "", false
	}
	summary, usage, example := helper.Summary, "", ""
	if isCommand {
		summary = firstNonEmpty(summary, command.Summary, command.Why)
		if len(command.Examples) > 0 {
			example = runtimeCommandFromRegistryCommand(command.Examples[0].Command)
		}
	}
	summary = firstNonEmpty(summary, work.summary)
	if len(helper.Examples) > 0 {
		example = helper.Examples[0]
	}
	for _, candidate := range []string{helper.QuickStart, work.usage(path)} {
		if candidate = strings.Trim(strings.TrimSpace(candidate), "`"); strings.HasPrefix(candidate, "anx ") && len(candidate) <= 400 {
			usage = candidate
			break
		}
	}
	if usage == "" {
		usage = "anx " + path
		if isCommand {
			for _, param := range command.PathParams {
				usage += " <" + strings.ReplaceAll(param, "_", "-") + ">"
			}
		}
		if len(preflightFlagSpecs()[path]) > 0 {
			usage += " [flags]"
		}
	}

	head := firstSentence(summary, 300) + "\n\nUsage: " + usage + "\n"
	tail := ""
	if example != "" && example != usage && len(example) <= 300 {
		tail += "\nExample: " + example + "\n"
	}
	tail += "\nSide effect: " + commandSideEffectClass(path) + "\n"
	if isCommand && commandRequiresHuman(command) {
		tail += "Human authorization: may need the human's signed-in browser session.\n"
	}
	if stability, stable := loopTierStability(path); stable {
		tail += "Stability: " + stability + "\n"
	}
	tail += helpReference(topic)

	for _, flags := range []string{describedFlags(path, helper), namedFlags(path, helper)} {
		if text := qualifyDiagnosticExamples(head + flags + tail); len(text) <= leafHelpMaxBytes {
			return text, true
		}
	}
	return cutHelp(qualifyDiagnosticExamples(head+tail), topic), true
}

// describedFlags lists flags one per line. "Accepted by ..." descriptions say
// nothing, so they are left out.
func describedFlags(path string, helper localHelperTopic) string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, flag := range helper.Flags {
		name := strings.TrimSpace(flag.Name)
		description := strings.TrimSpace(flag.Description)
		if strings.HasPrefix(description, "Accepted by ") {
			description = ""
		}
		for _, token := range strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune(" ,|/=", r) }) {
			seen[strings.TrimLeft(token, "-")] = strings.HasPrefix(token, "--")
		}
		b.WriteString(strings.TrimRight(fmt.Sprintf("  %-24s %s", name, description), " ") + "\n")
	}
	for _, name := range specFlagNames(path) {
		if bare, _, _ := strings.Cut(strings.TrimPrefix(name, "--"), " "); !seen[bare] {
			b.WriteString("  " + name + "\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "\nFlags:\n" + b.String()
}

func namedFlags(path string, helper localHelperTopic) string {
	names := specFlagNames(path)
	if len(names) == 0 {
		for _, flag := range helper.Flags {
			names = append(names, strings.TrimSpace(flag.Name))
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "\nFlags: " + strings.Join(names, ", ") + "\n"
}

func specFlagNames(path string) []string {
	var names []string
	for name, spec := range preflightFlagSpecs()[path] {
		if spec.kind != preflightFlagBool {
			name += " <value>"
		}
		names = append(names, "--"+name)
	}
	if bound, ok := boundedLists[path]; ok {
		for _, name := range []string{"--limit <value>", "--all"} {
			if !slices.Contains(names, name) && (name != "--all" || bound.all) {
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names
}

func firstSentence(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= limit {
		return text
	}
	if end := strings.Index(text, ". "); end > 0 && end < limit {
		return text[:end+1]
	}
	cut := strings.LastIndexByte(text[:limit], ' ')
	if cut <= 0 {
		cut = limit
	}
	return strings.ToValidUTF8(strings.TrimRight(text[:cut], " ,;:"), "") + "…"
}

// cutHelp keeps whole lines up to the budget and points at the reference.
func cutHelp(text, topic string) string {
	tail := "...\n" + helpReference(topic)
	var b strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		if b.Len()+len(line)+len(tail) > leafHelpMaxBytes {
			break
		}
		b.WriteString(line)
	}
	return b.String() + tail
}

func generatedCommandByPath(path string) (registry.Command, bool) {
	meta, err := runtimeHelpRegistry()
	if err != nil {
		return registry.Command{}, false
	}
	return commandByCLIPath(meta.Commands, mapRuntimePathToRegistryPath(path))
}

func (spec workCommandSpec) usage(path string) string {
	if spec.method == "" {
		return ""
	}
	usage := "anx " + path
	if path == "work create" {
		return usage + ` --title "<text>" [--under <ref|path> | --initiative --requested-by <human>] [--handle <slug>] | --from-file <path|->`
	}
	if spec.idFlag != "" {
		usage += " <ref>"
	}
	if spec.body {
		usage += " --from-file <path|->"
	}
	if spec.optionalBody {
		usage += " [--from-file <path|->]"
	}
	if len(spec.filters) > 0 {
		usage += " [flags]"
	}
	return usage
}
