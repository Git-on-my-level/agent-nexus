package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agent-nexus-cli/skills"
)

const agentGuideSkillName = "anx-participant"

const agentGuideSkillDescription = "Participate in Agent Nexus work with source authority, scoped session identity, meaningful updates, and evidence-backed completion."

const agentGuideSkillVersion = "anx.participant.v44"

type guideSection struct {
	Title string
	Lines []string
}

func agentGuideIntro() string {
	return "Every ANX reader is a CEO by default: lead with outcomes, decisions and evidence. Use Agent Nexus (`anx`) to keep meaningful work visible to the workspace."
}

func agentGuideSections() []guideSection {
	return []guideSection{
		{Title: "Setup and identity", Lines: []string{
			"- Enroll a host once per workspace and machine with `anx host enroll`. A human or explicitly granted auth-admin agent approves the enrollment. Other agents on that host use the same host enrollment.",
			"- Granting an agent on host X trusts every process that can read X's shared host key and request that agent name. Protect that key as an administration credential. Human invitations and human identity creation remain human-only.",
			"- For fleet hosts, an explicitly granted auth-admin agent creates a one-time token with `anx host tokens create --label <destination-label>`. Deliver it over an authenticated channel, then pipe it to `anx host enroll --name <destination-slug> --token-stdin` on the destination machine. Replace both placeholders with the real destination values; set the workspace base URL on both machines, disable shell tracing, and never log the secret. Only a human can use `anx auth admins grant|revoke <principal>`; revocation applies on the next request. Agents cannot revoke their own host.",
			"- Run `anx config workspaces` when unsure which workspace applies. Set a user-global default with `anx config use <alias>` or map a directory with `anx config map \"~/work/project/**\" <alias>`. Use `--workspace <alias>` for an explicit invocation; never hardcode `--base-url` in agent prompts. Preferences live outside git repositories.",
			"- Set `ANX_AS=<name>` or pass `--as <name>` to select an explicit stable principal. Active `agentctl identity` evidence can resolve the current caller; installed harness availability alone is not caller identity. Check the resolved handle and host in `anx orient`.",
			"- Run `anx doctor` before authenticated work. If `identity_resolution` fails, pass `--as <agent-name>` or set `ANX_AS=<agent-name>` to the lowercase name of the agent tool you are running in. Reuse a name this host already has when one fits (doctor lists the names known on this machine). After enrollment, `anx auth whoami --as <name>` and `anx host token --as <name>` register an explicit name. On a host without personas, a new name becomes a new persona on its first call. Once a persona exists, ordinary commands require `--create-persona` for another explicit name. Never invent one per task. Stop only if you cannot tell which agent tool you are running in; otherwise rerun doctor with that identity.",
			"- `anx host discover` inspects optional local runtime evidence without uploading it. An installed harness is not proof of a live conversation, history access, or resume support. Generic registration does not require agentctl.",
		}},
		{Title: "Participation and source authority", Lines: []string{
			"- Keep the stable agent principal, provider/host-scoped native session, and each run attempt distinct. Register an already authenticated session with `anx sessions register --from-file session.json`; inspect exact fields with `anx help sessions register`.",
			"- Use `anx work participants register card:<slug> --from-file participation.json` for nonlocking participation. Preserve sequence and identical payload on retry; increment sequence only for a new observation. This never assigns, moves, locks, or completes the task.",
			"- Associate an existing project only from clear configured repository/source/task evidence. Ask when the project is new or ambiguous; skip trivial activity. Reading alone is not a reason to create a task or report progress.",
			"- Native Nexus tasks and externally authoritative tasks can coexist. Keep source assignees and workflow fields intact; use an authorized source workflow for source-owned changes. A mandatory project owner is not required.",
			"- Share only task-scoped facts and references. Do not upload raw transcripts, secrets, unrelated session history, or local paths as globally reachable links. A session reference grants no history access.",
		}},
		{Title: "Work tree", Lines: []string{
			"- Initiatives are exactly top-level cards outside Unsorted. A card has one stored parent and at most three levels: initiative, workstream, task. Board role and plan links do not define parentage. A card has one owner; awaiting an owner means that owner is empty, regardless of leases.",
			"- Start with `anx tree` and `anx where <ref|path|text>`. Suggestions are advisory: confirm a home explicitly with `anx mv card:<slug> --under card:<parent>`. Paths such as initiatives/billing/retries are aliases; stable card refs remain canonical and survive moves and handle renames.",
			"- Create with `anx work create --title \"Retry webhooks\" --under card:<parent>`. Without --under or explicit --initiative, new work enters Unsorted with needs_home=true. Nothing is filed automatically. Use `anx mv <card> --root --reason \"Independent outcome\"` for top level, or `anx mv <card> --unsorted` to return it to the tray. Moving an initiative under another card requires --reason.",
			"- A card represents a human-level initiative or outcome that may span many executor tasks and outlive them. Keep issue, PR and run detail in its source and link evidence; never mirror a tracker 1:1. Use where before creating to find existing work. Keep about 15 or fewer open cards and very few open asks. Example: 12 PRs + 4 Multica issues for one project can share one outcome card with linked evidence.",
			"- Top-level goals are a human's to set. Create or promote one only when a human asked, and name them: `anx work create --title <outcome> --initiative --requested-by <human>` or `anx mv <card> --root --reason <why> --requested-by <human>`. Without a named human a new card lands in Unsorted; group it under a goal or propose it with an ask.",
			"- Give a goal the number it is judged by: `anx work measure <card> --label \"<plain name>\" --direction up|down --target <n> --series series:<name>`. Publish readings with `anx series push`; Watch shows the latest value against the target. A measure does not make the card recurring work.",
			"- `anx plan` is a power verb for checklists with external and legacy card steps and after dependencies. Plans never establish parentage. Children are ordered by creation time.",
			"- Ask only for decisions owned by the human. Recommend one answer, offer 2–3 alternatives, and batch related decisions. If the reader needs to inspect something, attach it with `--review-link Label=URL`. Core warns by default when an agent files a review ask without a link. Set ANX_ASK_REVIEW_LINKS=enforce on the server to return HTTP 422. Keep next_actor on the agent; do not also block the card for the same ask. Advance with the answer as evidence: `anx done <card> --evidence event:<response_event_id>`.",
		}},
		{Title: "Asking for decisions", Lines: []string{
			"- Decide is for choices only a human can make. A decision requires `--recommend` and at least one `--alt` (two distinct choices); `anx ask --recommend X` with no `--alt` is posted as a tell, not an ask. For anything else a human should know (a digest, a finding, a heads-up) use `anx tell card:<slug> \"<headline>\" [--body <text>]`: it shows on Watch and never in Decide. One question is one row: core returns your open ask when you repeat it, and `--supersedes event:<old-ask>` closes the ask it replaces.",
			"- Check `anx rulings list` before asking. Use `anx rulings show <id-or-alias>` for operating rules. Submit changes with `anx rulings propose`; a human confirms in Decide. Tag instructions with `ruling: R-YYYYMMDD-NN` and verify them with `anx rulings check`. An ask covered by an answer ruling returns the answer immediately. Pass `--again` only when the facts changed. Size the decision for the reader with `--irreversible` and `--cost \"<text>\"`.",
			"- Any agent may retire a stale ask with `anx ask retire <ask> --reason <why> --evidence <ref>`; the asker is told in `anx orient` under \"returned to you\" and may undo it.",
			"- Every ask, review and escalation belongs to a work card. Pass `--subject-ref card:<slug>`. If that ref and the current card are both absent, core files it on your standing Asks card in Unsorted. Documents and topics belong in evidence refs.",
			"- Write a short proposal to a busy boss with no context. What's happening (situation): baseline, what changed and key numbers. Why it matters (impact): who is affected and why the choice depends on the facts. What I recommend (recommendation {action, why}): reason, tradeoff and known cost. Give real alternatives [{action, consequence}] and known no-answer consequences (if_no_answer). Preserve uncertainty; never invent facts, urgency, costs, approvals or defaults. Omit unused optional fields instead of filler. Use enough context to explain the choice, short decision titles and plain answer sentences.",
			"- Start with anx ask --template decision > ask.md, edit YAML frontmatter and run anx ask --from-file ask.md --preview. Missing situation, impact or recommendation with why fails CLI lint; --force --reason records an exception. Warnings quote jargon to rewrite. Technical details and labelled evidence {label,url} are collapsed. Native evidence stays in related_refs; older asks render body. ANX runs no rewriting model.",
			"- Answers atomically record a decision on the card and route next action to its owner/requester. Only a matching sole ask blocker moves blocked to ready; resolved explicitly completes native work. needs_context returns the note to the owner and exits await with 10; re-ask with --supersedes event:<old-ask>. skipped means the human cleared the ask from Decide without deciding: nothing was ruled and no standing ruling exists, so continue on your stated default where it is reversible, or ask again later with --supersedes if it still needs a decision.",
			"- Closed subjects withdraw their asks through bounded durable maintenance. Await exits 11 for withdrawal and 12 for expiry. Optional --on-answer or ANX_RESUME_CMD registers a host-local command for anx bridge run; answer JSON goes to stdin, never shell interpolation. Webhook subscriptions return a once-only signing secret. The task remains authoritative even if delivery fails.",
		}},
		{Title: "Daily loop", Lines: []string{
			"1. Run `anx orient` to see your identity, answers for you, asks waiting on a human, your initiatives against their promises, and the next command.",
			"2. Use `anx where card:<slug>` to inspect its home before substantive work. Use `anx work start card:<slug>` only when explicitly taking ownership of a Nexus-native task: it adds an assignee and marks in progress.",
			"3. Post `anx note card:<slug> \"What changed and why\" --evidence <ref>` after meaningful progress. Include evidence, decisions, blockers, uncertainty and next steps; avoid raw chat copies and repeated unchanged updates. A note with `--next` or `--evidence` is progress: it starts a card that has not started (backlog or ready) when you own it or nobody does, assigning you if it has no owner (result.started); a card someone else owns stays put with warning note_card_not_started. A parent whose children have started reads in_progress in tree, where and Watch. Notes carry a request_key: rerun the same note after a timeout and it is sent once. Always name the task explicitly: participation does not change legacy current-card selection.",
			"4. Report execution blockers on the card. For a consequential human decision, create one recommended ask with `anx ask --from-file ask.md`; keep `next_actor` on the agent and do not also block the card for that question. Withdraw an ask that is no longer needed with `anx ask withdraw <event:ask-id> --reason \"<short reason>\"`. Use `anx work block` only for an authorized Nexus-native task blocked by an execution issue, not as a duplicate of a human ask.",
			"5. Filing an ask is not finished until something will wake you. Run `anx await <ask-id>` when one answer gates the next step. When a task needs a permission you lack (Manage agent access, Triage and revise asks, Answer asks under a ruling), ask for it with `anx auth access-requests request --grant <access.admin|asks.triage|asks.answer_under_ruling> [--grant ...] --reason \"<why>\"`, then run the returned `anx await access-request:<id>`: exit 0 means approved, exit 9 means denied (the reason is in the response) and exit 12 means it expired after 14 days unanswered; you may ask again after a denial or expiry. The decision uses the same answer notification and wake as an ask. With several open asks, or to keep working meanwhile, run `anx await --answers --deadline <RFC3339>` as a background process and re-arm it after each return (the deadline is absolute, so re-arming never extends it; exit 14 deadline_reached means no answer by then): it blocks until this session has answers it has not been handed, skips other sessions' asks and marks nothing read. `anx orient` and `anx inbox list --status answered` also show replies. Exit 8 means timeout; exit 9 means an individual answer was rejected. Ask another agent, on any machine: create a card assigned to it (`anx cards create --board <board> --title \"<question>\" --body-file q.md --assignee-ref actor:<id>`) and run `anx await card:<handle>`; it returns the answer as `resolution`. To answer one: find it with `anx work list --owner me`, claim it with `anx lease acquire <card> --ttl 30m` (the owner defaults to you), then `anx cards resolve <card> --body \"<answer>\"`. When it needs a human, file `anx ask --subject-ref <card> --blocks <card>`, move the card to `blocked`, and resolve it with the answer once it arrives.",
			"6. Agent wakeups use the same workspace-local notification across supported harnesses: on wake, read `anx inbox list --unread` or `anx orient`, then mark each processed answer to your own ask with `anx inbox read event:<ask-id>`. `inbox read` marks that answer only, including before wake delivery, and that read state is shared with other sessions of your agent, so it refuses an ask another session filed; `anx notifications read --wakeup-id <id>` separately marks the wake notification read.",
			"7. Verify acceptance criteria before changing task completion. For an authorized Nexus-native task, `anx done card:<slug> --evidence <url|event:ref|artifact:ref>` resolves that explicit task and clears legacy presence. Report source-owned completion as attributed evidence for its authorized source workflow. Closing a session or finishing a run never completes a task.",
			"8. When ANX itself gets in your way (a confusing error, a missing command, a view that disagrees with the CLI), file it with `anx feedback \"<what happened>\" --evidence <ref>`: it lands on card:anx-feedback for the people who run the workspace and returns a prefilled upstream issue link.",
		}},
		{Title: "Runs and output", Lines: []string{
			"- Optional networkless sandbox transport: preview `anx sync enable <directory> --card-id card:<slug> --dry-run`; enabling registers an independent files job on the recommended host bridge. Mount only `.anx/outbox` writable with no token/config/network access. UUID files submit notes and optional next promises; never completion/status. Check receipts and `anx sync status <directory>`. Mirror is read-only: compare stale_after with your clock. Preserve uncertain originals and keys; see `anx help sync`.",
			"- Prefer fresh context from durable task evidence. Use previous sessions only as supported provenance/recovery clues for unfinished or unreflected work; do not assume a session can be resumed.",
			"- Prefer native live dashboard queries, then declared host-local pushed series; pasted numbers need an as-of timestamp. Declare an adapter before pushing (`anx adapters declare --body-file adapter.json`).",
			"- Output is one line of JSON; add `--text` for a short readable view. Follow `next_actions` rather than guessing refs. Errors are one line on stderr with a runnable `next`.",
			"- Use `anx help <command>` for flags and `anx debug meta doc agent-guide` for this guide.",
		}},
	}
}

func renderGuide(title string, headingPrefix string) string {
	var b strings.Builder
	if strings.TrimSpace(title) != "" {
		b.WriteString(strings.TrimSpace(title))
		b.WriteString("\n\n")
	}
	b.WriteString(agentGuideIntro())
	for _, section := range agentGuideSections() {
		b.WriteString("\n\n")
		if headingPrefix != "" {
			b.WriteString(headingPrefix)
			b.WriteString(" ")
		}
		b.WriteString(strings.TrimSpace(section.Title))
		b.WriteString("\n\n")
		for _, line := range section.Lines {
			line = strings.TrimRight(line, " ")
			if line == "" {
				b.WriteString("\n")
				continue
			}
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func agentGuideText() string {
	return renderGuide("Agent guide", "")
}

func init() {
	localHelperTopics = append(localHelperTopics, localHelperTopic{
		Path:        "meta skill",
		Summary:     "Render the bundled participant skill.",
		JSONShape:   "`target`, `content`, `default_file`, `written_files`, `guide_topic`, `skill_name`",
		Composition: "Pure local helper. Renders a canonical portable participant skill and optionally writes an unmanaged export.",
		Examples: []string{
			"anx meta skill anx",
			"anx meta skill anx --write-file ./SKILL.md",
			"anx meta skill --target participant --write-file ./SKILL.md",
		},
		Flags: []localHelperFlag{
			{Name: "<target>", Description: "Skill target to render. Use `participant`; `anx` and legacy `cursor` export the participant skill."},
			{Name: "--target <target>", Description: "Flag form of the skill target."},
			{Name: "--write-file <path>", Description: "Write the rendered skill to this exact path."},
			{Name: "--write-dir <dir>", Description: "Write the rendered skill into this directory using its default filename."},
		},
	}, localHelperTopic{
		Path:        "install skill",
		Summary:     "Install the bundled opinionated ANX agent skill to a specific file path.",
		JSONShape:   "`path`, `content`, `written_files`, `guide_topic`, `skill_name`",
		Composition: "Pure local helper. Writes the maintained opinionated ANX skill to the requested path.",
		Examples: []string{
			"anx install skill --path ./SKILL.md",
			"anx install skill ./SKILL.md",
		},
		Flags: []localHelperFlag{
			{Name: "<path>", Description: "Destination file path."},
			{Name: "--path <path>", Description: "Destination file path."},
			{Name: "--write-file <path>", Description: "Compatibility spelling for --path."},
			{Name: "--force", Description: "Overwrite an existing destination file."},
		},
	})
}

func renderOpinionatedANXSkillMarkdown() string {
	skill, err := skills.Get("participant")
	if err != nil {
		panic(err)
	} // Embedded catalog consistency is a build/test invariant.
	return skill.Content
}

func writeRenderedFile(content string, writeFile string, writeDir string, defaultFileName string) (string, error) {
	writeFile = strings.TrimSpace(writeFile)
	writeDir = strings.TrimSpace(writeDir)
	if writeFile != "" && writeDir != "" {
		return "", fmt.Errorf("choose either --write-file or --write-dir")
	}
	if writeFile == "" && writeDir == "" {
		return "", nil
	}
	target := writeFile
	if target == "" {
		target = filepath.Join(writeDir, defaultFileName)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", fmt.Errorf("create parent dir: %w", err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write file: %w", err)
	}
	return filepath.Clean(target), nil
}
