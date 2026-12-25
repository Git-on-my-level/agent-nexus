package app

import (
	"fmt"
	"strings"
	"unicode"

	"agent-nexus-cli/internal/errnorm"
)

type subcommandSpec struct {
	command  string
	valid    []string
	examples []string
	aliases  map[string]string
}

var apiSubcommandSpec = subcommandSpec{
	command:  "api",
	valid:    []string{"call"},
	examples: []string{"anx api <operationId> [--param name=value]", "anx api call --method GET --path /health"},
}

var bridgeSubcommandSpec = subcommandSpec{
	command:  "bridge",
	valid:    []string{"install", "add", "remove", "start", "stop", "status", "doctor", "reconcile", "run"},
	examples: []string{"anx bridge install", "anx bridge start", "anx bridge status", "anx bridge doctor"},
}

var notificationsSubcommandSpec = subcommandSpec{
	command:  "notifications",
	valid:    []string{"list", "read", "dismiss", "settings"},
	examples: []string{"anx notifications list --status unread", "anx notifications read --wakeup-id wake_123", "anx notifications dismiss --wakeup-id wake_123", "anx notifications settings get"},
	aliases: map[string]string{
		"ls": "list",
	},
}

var configSubcommandSpec = subcommandSpec{
	command: "config",
	valid:   []string{"show", "use", "map", "unmap", "workspaces", "ask-delivery", "forge"},
	examples: []string{
		"anx config show",
		"anx config workspaces",
		`anx config use "${ANX_WORKSPACE_ALIAS:?set this to an enrolled workspace alias}"`,
		`anx config map "${ANX_PROJECT_GLOB:?set this to an absolute project glob}" "${ANX_WORKSPACE_ALIAS:?set this to an enrolled workspace alias}"`,
		"anx config ask-delivery resume",
	},
}

var configForgeSubcommandSpec = subcommandSpec{
	command: "config forge",
	valid:   []string{"add", "remove", "list"},
	examples: []string{
		"anx config forge add <alias|url> <host> <github|forgejo|gitea|gitlab|bitbucket>",
		"anx config forge remove <alias|url> <host>",
		"anx config forge list",
		"anx config forge list <alias|url>",
	},
}

var authSubcommandSpec = subcommandSpec{
	command: "auth",
	valid:   []string{"whoami", "invites", "bootstrap", "principals", "audit", "admins", "grants", "access-requests"},
	examples: []string{
		"anx auth whoami",
		"anx auth invites list",
		"anx auth invites create --kind human",
		"anx auth bootstrap status",
		"anx auth principals list",
		"anx auth audit list",
	},
}

var authInvitesSubcommandSpec = subcommandSpec{
	command:  "auth invites",
	valid:    []string{"list", "create", "revoke"},
	examples: []string{"anx auth invites list", "anx auth invites create --kind human", "anx auth invites revoke --invite-id <id>"},
	aliases: map[string]string{
		"ls": "list",
	},
}

var authBootstrapSubcommandSpec = subcommandSpec{
	command:  "auth bootstrap",
	valid:    []string{"status"},
	examples: []string{"anx auth bootstrap status"},
}

var authPrincipalsSubcommandSpec = subcommandSpec{
	command: "auth principals",
	valid:   []string{"list", "revoke"},
	examples: []string{
		"anx auth principals list",
		"anx auth principals list --handles-only",
		"anx auth principals list --taggable",
		"anx auth principals list --limit 20",
		"anx auth principals revoke --agent-id <agent-id>",
		"anx auth principals revoke --agent-id <agent-id> --allow-human-lockout --human-lockout-reason 'incident recovery'",
	},
	aliases: map[string]string{
		"ls": "list",
	},
}

var authAuditSubcommandSpec = subcommandSpec{
	command:  "auth audit",
	valid:    []string{"list"},
	examples: []string{"anx auth audit list", "anx auth audit list --limit 50"},
	aliases: map[string]string{
		"ls": "list",
	},
}

var actorsSubcommandSpec = subcommandSpec{
	command: "actors",
	valid:   []string{"list", "create"},
	examples: []string{
		"anx actors list --q bot --limit 50",
		"anx actors create --id bot-1 --display-name \"Bot 1\" --created-at 2026-03-04T10:00:00Z",
	},
	aliases: map[string]string{
		"ls": "list",
	},
}

var metaSubcommandSpec = subcommandSpec{
	command:  "meta",
	valid:    []string{"health", "livez", "readyz", "version", "handshake", "ops", "commands", "command", "concepts", "concept", "docs", "doc", "skill"},
	examples: []string{"anx meta health", "anx meta livez", "anx meta readyz", "anx meta commands", "anx meta command --command-id threads.list", "anx meta docs", "anx meta doc agent-guide", "anx meta skill anx --write-file ./SKILL.md"},
}

var metaOpsSubcommandSpec = subcommandSpec{
	command:  "meta ops",
	valid:    []string{"health"},
	examples: []string{"anx meta ops health"},
}

var installSubcommandSpec = subcommandSpec{
	command:  "install",
	valid:    []string{"skill"},
	examples: []string{"anx install skill --path ./SKILL.md"},
}

var draftSubcommandSpec = subcommandSpec{
	command:  "draft",
	valid:    []string{"create", "list", "commit", "discard"},
	examples: []string{"anx draft list", "anx draft commit --draft-id <draft-id>"},
}

var provenanceSubcommandSpec = subcommandSpec{
	command:  "provenance",
	valid:    []string{"walk"},
	examples: []string{"anx provenance walk --from event:<event-id> --depth 2"},
}

var threadsSubcommandSpec = subcommandSpec{
	command: "threads",
	valid:   []string{"list", "get", "message", "reply", "timeline", "context", "inspect", "workspace", "review"},
	examples: []string{
		"anx topics workspace topic:launch",
		"anx cards message card:implement-login --body-file update.md",
		"anx threads message <thread-id> --body-file note.md",
		"anx threads list --state active",
		"anx threads workspace --state active",
	},
	aliases: map[string]string{
		"ls": "list",
	},
}

var artifactsSubcommandSpec = subcommandSpec{
	command: "artifacts",
	valid:   []string{"list", "get", "create", "content", "download", "inspect", "attachments", "attachments create", "archive", "unarchive", "trash", "restore", "purge"},
	examples: []string{
		"anx artifacts list --kind attachment",
		"anx artifacts create --file ./notes.md --ref topic:launch",
		"anx artifacts attachments create --file ./notes.md --ref topic:launch",
		"anx artifacts download --artifact-id <id> --output ./out.bin",
		"anx artifacts archive artifact:notes --reason \"obsolete\"",
	},
	aliases: map[string]string{
		"ls":   "list",
		"show": "inspect",
		"cat":  "content",
	},
}

var boardsSubcommandSpec = subcommandSpec{
	command: "boards",
	valid:   []string{"list", "create", "get", "patch", "workspace", "archive", "unarchive", "trash", "restore", "purge", "cards"},
	examples: []string{
		"anx boards list --state active",
		"anx boards create --topic topic:launch --title \"Launch\"",
		"anx boards workspace board:launch",
		"anx boards patch board:launch --from-file board-patch.json",
		"anx boards archive board:launch --reason \"merged elsewhere\"",
		"anx cards create --board board:launch --title \"Buy groceries\" --body-file card.md",
		"anx cards list --board board:launch",
	},
}

var boardsCardsSubcommandSpec = subcommandSpec{
	command: "boards cards",
	valid:   []string{"list", "create-batch", "get"},
	examples: []string{
		"anx cards create --board board:launch --title \"Buy groceries\" --body-file card.md",
		"anx cards list --board board:launch",
		"anx cards get card:buy-groceries",
		"anx boards cards list board:launch",
		"anx boards cards get board:launch card:buy-groceries",
		"anx boards cards create-batch --board-id board:launch --from-file batch.json",
	},
}

var docsSubcommandSpec = subcommandSpec{
	command: "docs",
	valid:   []string{"list", "create", "put", "ingest", "search", "revise", "get", "content", "comment", "comments", "message", "messages", "reply", "history", "revision", "trash", "archive", "unarchive", "restore", "purge"},
	examples: []string{
		"anx docs create --topic topic:launch --title \"Runbook\" --body-file runbook.md",
		"anx docs put runbook.md --title \"Runbook\" --source https://example.invalid/runbook.md --tags knowledge",
		"anx docs ingest ./kb --source https://example.invalid/kb",
		"anx docs search \"alphawhiz\" --knowledge",
		"anx docs comment doc:runbook \"Host B found this\"",
		"anx docs comments doc:runbook",
		"anx docs create --topic topic:launch --title \"Note\" --body \"one-liner\"",
		"anx docs message doc:runbook --body-file note.md",
		"anx docs messages doc:runbook",
		"anx docs reply doc:runbook --to <message-id> --body-file reply.md",
		"anx docs revise doc:runbook --body-file runbook.md",
		"anx docs revise --apply --proposal-id <proposal-id>",
		"anx docs content doc:runbook",
		"anx docs archive doc:runbook --reason \"superseded\"",
	},
	aliases: map[string]string{
		"ls":   "list",
		"read": "content",
		"cat":  "content",
	},
}

var docsRevisionSubcommandSpec = subcommandSpec{
	command:  "docs revision",
	valid:    []string{"get"},
	examples: []string{"anx docs revision get doc:runbook <revision-id>"},
}

var cardsRevisionSubcommandSpec = subcommandSpec{
	command: "cards revision",
	valid:   []string{"get", "diff"},
	examples: []string{
		"anx cards revision get card:implement-login card_revision:implement-login-r3",
		"anx cards revision diff card:implement-login card_revision:implement-login-r3 --base card_revision:implement-login-r1",
	},
}

var docsCommentsSubcommandSpec = subcommandSpec{
	command: "docs comments",
	valid:   []string{"reply", "edit", "delete"},
	examples: []string{
		"anx docs comments reply doc:runbook <comment-id> --body \"Acknowledged\"",
		"anx docs comments edit doc:runbook event:note --body \"Corrected\"",
		"anx docs comments delete doc:runbook event:note",
	},
}

var eventsSubcommandSpec = subcommandSpec{
	command: "events",
	valid:   []string{"list", "get", "create", "validate", "stream", "tail", "explain", "archive", "unarchive", "trash", "restore"},
	examples: []string{
		"anx events list --thread-id <thread-id> --type message_posted --mine",
		"anx events tail --max-events 20",
		"anx events archive event:noise --reason \"duplicate signal\"",
	},
	aliases: map[string]string{
		"watch": "stream",
		"ls":    "list",
	},
}

var inboxSubcommandSpec = subcommandSpec{
	command: "inbox",
	valid:   []string{"list", "get", "summary", "respond", "read", "stream", "tail", "settings"},
	examples: []string{
		"anx inbox --mailbox inbox",
		"anx inbox list --status answered",
		"anx inbox list --unread",
		"anx inbox read event:<ask-id>",
		"anx inbox settings --default-recipient <actor|none>",
		"anx inbox get --id <id-or-alias>",
		"anx inbox respond --inbox-item-id <id-or-alias> --response-text <text>",
	},
	aliases: map[string]string{
		"ls":    "list",
		"watch": "stream",
	},
}

var derivedSubcommandSpec = subcommandSpec{
	command:  "derived",
	valid:    []string{"rebuild"},
	examples: []string{"anx derived rebuild --actor-id <actor-id>"},
}

func (s subcommandSpec) normalize(raw string) string {
	token := strings.ToLower(strings.TrimSpace(raw))
	if token == "" {
		return ""
	}
	if canonical, ok := s.aliases[token]; ok {
		return canonical
	}
	return token
}

func (s subcommandSpec) requiredError() *errnorm.Error {
	if s.command == "api" {
		return errnorm.Usage("subcommand_required", apiOperationUsage())
	}
	message := fmt.Sprintf("expected one of: %s; examples: %s", strings.Join(s.valid, ", "), joinExamples(s.examples))
	return errnorm.Usage("subcommand_required", message)
}

func (s subcommandSpec) unknownError(raw string) *errnorm.Error {
	raw = strings.TrimSpace(raw)
	parts := []string{
		fmt.Sprintf("unknown %s subcommand %q", strings.TrimSpace(s.command), raw),
		"valid subcommands: " + strings.Join(s.valid, ", "),
	}
	if suggestion := s.suggestion(raw); suggestion != "" {
		parts = append(parts, "did you mean `"+suggestion+"`?")
	}
	parts = append(parts, "examples: "+joinExamples(s.examples))
	return errnorm.Usage("unknown_subcommand", strings.Join(parts, "; "))
}

func (s subcommandSpec) suggestion(raw string) string {
	token := strings.ToLower(strings.TrimSpace(raw))
	if token == "" {
		return ""
	}
	if canonical, ok := s.aliases[token]; ok {
		return s.commandPath(canonical)
	}
	if strings.TrimSpace(s.command) == "inbox" && looksLikePositionalID(raw) {
		return "anx inbox get --id <id-or-alias>"
	}
	if closest := closestSubcommand(token, s.valid); closest != "" {
		return s.commandPath(closest)
	}
	return ""
}

func (s subcommandSpec) commandPath(subcommand string) string {
	return strings.Join(strings.Fields("anx "+strings.TrimSpace(s.command)+" "+strings.TrimSpace(subcommand)), " ")
}

func joinExamples(examples []string) string {
	formatted := make([]string, 0, len(examples))
	for _, example := range examples {
		example = strings.TrimSpace(example)
		if example == "" {
			continue
		}
		formatted = append(formatted, "`"+example+"`")
	}
	if len(formatted) == 0 {
		return "`anx help`"
	}
	return strings.Join(formatted, "; ")
}

func looksLikePositionalID(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "-") {
		return false
	}
	if strings.Contains(raw, ":") {
		return true
	}
	hasLetter := false
	for _, r := range raw {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	return !hasLetter
}

func closestSubcommand(token string, options []string) string {
	token = strings.ToLower(strings.TrimSpace(token))
	if token == "" {
		return ""
	}

	best := ""
	bestDistance := -1
	for _, option := range options {
		option = strings.ToLower(strings.TrimSpace(option))
		if option == "" {
			continue
		}
		if strings.HasPrefix(option, token) || strings.HasPrefix(token, option) {
			return option
		}
		distance := levenshteinDistance(token, option)
		if bestDistance == -1 || distance < bestDistance {
			bestDistance = distance
			best = option
		}
	}
	if best == "" {
		return ""
	}
	maxDistance := 1
	if len(token) >= 5 {
		maxDistance = 2
	}
	if len(token) >= 10 {
		maxDistance = 3
	}
	if bestDistance > maxDistance {
		return ""
	}
	return best
}

func levenshteinDistance(a string, b string) int {
	if a == b {
		return 0
	}
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}

	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := 0; j <= len(b); j++ {
		prev[j] = j
	}

	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min3Int(del, ins, sub)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func min3Int(values ...int) int {
	best := values[0]
	for _, v := range values[1:] {
		if v < best {
			best = v
		}
	}
	return best
}
