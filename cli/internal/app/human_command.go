// The `anx human` attention command: usage, escalation request parsing and
// dispatch (runHumanAttentionCommand), subject grounding, and brief deadline
// counting. Ask-template validation lives in human_ask_templates.go, shared
// argv helpers in command_args.go.

package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
	"agent-nexus-reviewlinks"
)

const humanAttentionRequestedEventType = "human_attention_requested"

func humanUsageText() string {
	return strings.TrimSpace(`Write a short proposal to a busy boss with no context, using ordinary words and short sections:
What's happening (--situation): explain the baseline, what changed and the key numbers.
Why it matters (--impact): say who is affected and why the next move depends on those facts.
What I recommend (--recommend and --why): give the action, reason and tradeoff, including known cost or effort.
Alternatives (--alternative): give real choices and their consequences.
If no answer (--if-no-answer): say what happens or stays blocked, when known.
Explain what the work does before naming its implementation. Write connected paragraphs showing why the facts lead to the decision, not terse labelled fragments. Use enough context to explain the choice; do not compress it into a tight word quota. Preserve uncertainty, conditions and numbers. Never invent facts, urgency, costs, approvals or a default. Preserve the original choices and conditions; later progress is dated context, not approval or proof that a gate passed. Use only stated facts and clearly conditional consequences; do not turn an unexplained technical term into an assumed mechanism. For an existing ask, preserve its decision conditions and answer choices without adding new choices, deadlines or dependencies. A next-step promise is not an ask deadline. Omit unused optional fields instead of padding them with "Not specified".
Brief it like a report to a CEO who has not followed the work: core rejects boilerplate in place of a brief ("No rationale was supplied.", a TBD field, a bare "Proceed with the request") with HTTP 422 (placeholder_brief); --force --reason records an override.
Approval: --approval --recommend "<the concrete action>" files a binary approve-or-decline ask; --alt is optional and core adds "Decline — hold this". An approval still needs --situation and --impact (approval_brief_incomplete) and review links for anything to inspect.
Subject key: --subject-key namespace:value (github:pr:owner/repo#119, multica:SCA-9426, loop:loop-audit) names what is being decided, separate from the --subject-ref card. While an ask with that key is open, filing another returns it instead (supersede it with --supersedes to revise). A decision note citing the key (anx note <card> --decided-by <human> --evidence <key>) marks it possibly moot. When the thing is settled elsewhere: anx ask retire --subject-key <key> --reason <text> --evidence <ref>.
Required by CLI lint: --situation, --impact, --recommend and --why. A decision also requires --alt: pass --recommend and at least one --alt (two distinct choices). With fewer than two choices, core posts a tell instead of an ask; re-run with --alt "<other option>" to ask for a decision. Optional: --alternative "Plain action=consequence" (repeatable), --if-no-answer, --details. Use plain sentences for --recommend and --alt answer buttons. Technical identifiers, code and internal history belong in collapsed --details and --evidence Label=URL.
If a human has to look at something to decide (PR, preview, screenshot, doc, card), attach it with --review-link "Label=URL" (repeatable) or frontmatter review_links: [{label, url, kind}]. Core warns by default when an agent files a review ask without a link. Set ANX_ASK_REVIEW_LINKS=enforce on the server to return HTTP 422. Waive it with --no-review-link --reason "<at least 10 characters>".
Ask quality lint warns when an ask points at material it does not link, tells the reader to decide instead of recommending, or names a count ("two payments") without the items. A workspace can set lint.quality to enforce (HTTP 422). Name what you read with --checked-source "ref=note" (repeatable), what you could not see with --missing-context, and --category human_decision|ops_hygiene; ask.provenance require needs one of the first two when the ask has a subject or review link.
Use a one-line question or decision near 80 characters (hard maximum 160). Soft lint warns above 250 situation words or below 40 words for situation plus impact: add the baseline, what changed and why it matters.
anx ask --template decision > ask.md prints a fictional narrative proposal of about 300 words with YAML frontmatter; edit it, then use --from-file ask.md. The example explains why reports that used to arrive in 10 minutes now take 45, and recommends measuring queue wait before buying capacity. See cli/docs/ask-delivery.md for the same example as friendly sections.
ask|review|escalate share these flags. --preview prints Decide copy plus all lint results, completely locally and without creating anything (JSON includes preview, rendered and lint). --dry-run validates and prints the API request without sending it. --force --reason <explanation> records an authoring override; it cannot bypass hard limits.
Attach to --subject-ref card:<slug>, or the current card; otherwise core uses your standing Asks card in Unsorted. --thread-id thread:<handle> (the thread: prefix is optional) posts the ask onto that inbox thread, including a revised proposal that supersedes the open one. Omit --thread-id to open a new thread. --from-file reads YAML frontmatter: situation, impact, recommendation: {action, why}, alternatives: [{action, consequence}], if_no_answer, details, subject_ref, evidence and review_links. In YAML, evidence is a list of {label, url} objects, never Label=URL strings. Every named pull request, even in details, needs its own labelled pull-request URL; a checks or commit URL does not qualify. Omit unrelated reference history. When asked for a draft from supplied context, use only that context without research or preparation narration. Tools may only write a requested draft file or run an explicitly requested local preview. Do not perform the underlying work or search for missing facts. State material unknowns. Return only the document, with every field between the two --- delimiters. Body Markdown remains supported for historical asks.
Use --topic <slug> to group the ask in Decide. Supply 2–6 distinct responses as answer buttons (--recommend plus --alt), at most 240 Unicode characters each; --alt is required for a decision. --by <when> sets the deadline (default 7d). --default <proposal> applies that exact choice at the deadline for reversible asks; --blocks <ref> names blocked work (repeatable, at most 20); --priority p0..p3 sets an optional badge. Stakes size the decision for the reader: --irreversible when the recommended action cannot be undone, --cost "<text>" for what it costs (at most 80 characters). --supersedes event:<old-ask> replaces your old request and closes it.
Retire stale asks: anx ask retire <ask-ref> --reason "No longer relevant" --evidence <ref>; anx ask retire --subject-key <key> --reason <text> --evidence <ref> closes every open ask about that key; anx ask retire <ask-ref> --undo.
Revise copy: anx ask revise <ask-ref> --from-file presentation.json; anx ask revise <ask-ref> --undo. Read the concurrency token with anx ask presentation <ask-ref>.
Withdraw: anx ask withdraw <event:ask-id> --reason <text>.
Repeats: the same question on the same card returns your open ask or its answer instead of filing again, so retrying is safe; with no --subject-ref, your open ask with that title anywhere is returned before a card is created for it. A standing ruling that covers the question returns the human's answer at once and files nothing: check anx rulings list first. --again files a new ask when the facts changed. Give the reason with --why-different. Use anx ask lint --from-file ask.md for workspace findings, --waive code=reason where allowed, and --facet key=value for matcher facets.
Nothing to decide? Use anx tell <card> "<headline>": it shows on Watch and never in Decide.
Batch: anx ask batch --from-file asks.json files 2-10 related asks as one inbox item the human answers in a single pass; every ask passes the same authoring lint and shares one thread. The result lists each ask id with its delivery follow-up.
Delivery: --delivery await|resume|batch|none records how the answer reaches you (default: resume when the ask has executor wiring via --on-answer, ANX_RESUME_CMD or an agentctl continuation; else the workspace default from anx config ask-delivery; else batch). Every result prints the mode and the exact follow-up. resume registers an executor command fired by anx bridge run; set the bridge up once with anx bridge install. Await: anx await <ask-id> or anx await --answers. Read: anx inbox list --status answered; anx inbox read <ask-id>.
`)
}

func rejectHumanFromFileFlagConflicts(
	fromFile trackedString,
	leadingPositionals, trailingPositionals []string,
	subjectRefFlag, threadIDFlag, bodyFlag, bodyFileFlag, titleFlag, requestIDFlag trackedString,
	requesterActorIDFlag, requesterAgentIDFlag, requesterLabelFlag trackedString,
	coverageHintFlag, severityFlag, recommendedResponseFlag trackedString,
	proposalFlags, refFlags trackedStrings,
) error {
	if !fromFile.set {
		return nil
	}
	if len(leadingPositionals) > 0 || len(trailingPositionals) > 0 {
		return errnorm.Usage("invalid_request", "--from-file does not accept positional title text; put the title in YAML frontmatter")
	}
	var names []string
	add := func(set bool, name string) {
		if set {
			names = append(names, name)
		}
	}
	add(subjectRefFlag.set, "--subject-ref")
	add(threadIDFlag.set, "--thread-id")
	add(bodyFlag.set, "--body")
	add(bodyFileFlag.set, "--body-file")
	add(titleFlag.set, "--title")
	add(requestIDFlag.set, "--request-id")
	add(requesterActorIDFlag.set, "--requester-actor-id")
	add(requesterAgentIDFlag.set, "--requester-agent-id")
	add(requesterLabelFlag.set, "--requester-label")
	add(coverageHintFlag.set, "--coverage-hint")
	add(severityFlag.set, "--severity")
	add(recommendedResponseFlag.set, "--recommend")
	add(len(proposalFlags.values) > 0, "--alt")
	add(len(refFlags.values) > 0, "--ref")
	if len(names) > 0 {
		return errnorm.Usage("invalid_request", fmt.Sprintf("--from-file cannot be combined with %s", strings.Join(names, ", ")))
	}
	return nil
}

func (a *App) runHumanAttentionCommand(ctx context.Context, kind string, args []string, cfg config.Resolved) (*commandResult, error) {
	if hasAskTemplate(args) {
		if err := validateAskTemplate(args); err != nil {
			return nil, err
		}
		// Raw unless JSON was requested explicitly: `anx ask --template decision > ask.md`.
		if !explicitJSON(cfg) {
			a.writeOutput(a.Stdout, askDecisionTemplate)
			return &commandResult{RawWritten: true}, nil
		}
		return &commandResult{Data: map[string]any{"text": askDecisionTemplate}}, nil
	}
	leadingPositionals, flagArgs := splitLeadingPositionals(args)

	fs := newSilentFlagSet(kind)
	var (
		whyDifferentFlag                                                trackedString
		waiverFlags, facetFlags                                         trackedStrings
		topLevelFlag                                                    trackedBool
		underFlag                                                       trackedString
		threadIDFlag                                                    trackedString
		subjectRefFlag                                                  trackedString
		bodyFlag                                                        trackedString
		bodyFileFlag                                                    trackedString
		titleFlag                                                       trackedString
		requestIDFlag                                                   trackedString
		requesterActorIDFlag                                            trackedString
		requesterAgentIDFlag                                            trackedString
		requesterLabelFlag                                              trackedString
		coverageHintFlag                                                trackedString
		severityFlag                                                    trackedString
		actorIDFlag                                                     trackedString
		refFlags                                                        trackedStrings
		fromFileFlag                                                    trackedString
		recommendedResponseFlag                                         trackedString
		proposalFlags                                                   trackedStrings
		previewFlag                                                     trackedBool
		situationFlag, impactFlag, whyFlag, ifNoAnswerFlag, detailsFlag trackedString
		defaultFlag, topicFlag                                          trackedString
		alternativeFlags                                                trackedStrings
		dryRunFlag                                                      trackedBool
		againFlag, irreversibleFlag                                     trackedBool
		costFlag                                                        trackedString
		forceFlag                                                       trackedBool
		reasonFlag, supersedesFlag, onAnswerFlag, webhookFlag           trackedString
		deliveryFlag                                                    trackedString
		evidenceFlags, reviewLinkFlags                                  trackedStrings
		noReviewLinkFlag                                                trackedBool
		byFlag, priorityFlag                                            trackedString
		blocksFlags                                                     trackedStrings
		subjectKeyFlag                                                  trackedString
		approvalFlag                                                    trackedBool
	)
	fs.Var(&previewFlag, "preview", "Show Decide copy and all lint results without any network calls or writes")
	fs.Var(&situationFlag, "situation", "What is happening in one or two plain sentences")
	fs.Var(&impactFlag, "impact", "Who or what is affected: users, money, risk or time")
	fs.Var(&whyFlag, "why", "Why the recommended action is best, including cost")
	fs.Var(&topicFlag, "topic", "A slug for grouping in Decide")
	fs.Var(&defaultFlag, "default", "A proposed answer to record at the deadline")
	fs.Var(&ifNoAnswerFlag, "if-no-answer", "Default or blocked work and by when")
	fs.Var(&detailsFlag, "details", "Technical Markdown, collapsed with evidence")
	fs.Var(&alternativeFlags, "alternative", "Action=consequence in plain words (repeatable)")
	fs.Var(&topLevelFlag, "top-level", "Ignore the run-label parent default for an auto-created subject")
	fs.Var(&underFlag, "under", "Parent for an auto-created subject card")
	fs.Var(&threadIDFlag, "thread-id", "Inbox thread id or thread:<handle>; posts this ask onto that thread")
	fs.Var(&byFlag, "by", "When the human should decide: YYYY-MM-DD, RFC3339, or a duration like 2d")
	fs.Var(&blocksFlags, "blocks", "Typed ref this decision blocks (repeatable, at most 20)")
	fs.Var(&priorityFlag, "priority", "Optional badge: p0..p3 (critical/high/medium/low are accepted and sent as p0..p3)")
	fs.Var(&subjectRefFlag, "subject-ref", "Initiative card ref (card:<slug>); omit only when the current card should own the ask")
	fs.Var(&subjectKeyFlag, "subject-key", "What is being decided, namespace:value (github:pr:owner/repo#119); one open ask per key")
	fs.Var(&approvalFlag, "approval", "Binary approval of the --recommend action; --alt is optional, a decline option is added")
	fs.Var(&bodyFlag, "body", "Detailed body text")
	fs.Var(&bodyFileFlag, "body-file", "Read detailed body from file")
	fs.Var(&titleFlag, "title", "Title override")
	fs.Var(&requestIDFlag, "request-id", "Optional request identifier")
	fs.Var(&requesterActorIDFlag, "requester-actor-id", "Requester actor id")
	fs.Var(&requesterAgentIDFlag, "requester-agent-id", "Requester agent id")
	fs.Var(&requesterLabelFlag, "requester-label", "Requester label")
	fs.Var(&coverageHintFlag, "coverage-hint", "Ask coverage hint")
	fs.Var(&severityFlag, "severity", "Escalation severity")
	fs.Var(&actorIDFlag, "actor-id", "Actor id for the event author")
	fs.Var(&refFlags, "ref", "Additional related typed ref (repeatable)")
	fs.Var(&fromFileFlag, "from-file", "Markdown file with YAML frontmatter for the human attention request")
	fs.Var(&recommendedResponseFlag, "recommend", "First (recommended) response proposal for operators")
	fs.Var(&proposalFlags, "alt", "Additional response proposal (repeatable; required for a decision)")
	fs.Var(&forceFlag, "force", "Override authoring lint with --reason")
	fs.Var(&reasonFlag, "reason", "Recorded authoring override reason")
	fs.Var(&supersedesFlag, "supersedes", "Previous ask event ref")
	fs.Var(&evidenceFlags, "evidence", "Label=URL evidence (repeatable)")
	fs.Var(&reviewLinkFlags, "review-link", "Label=URL to review before deciding (repeatable, at most 8)")
	fs.Var(&noReviewLinkFlag, "no-review-link", "Waive the review link requirement with --reason")
	fs.Var(&onAnswerFlag, "on-answer", "Host-only command to resume on answer")
	fs.Var(&webhookFlag, "webhook", "HTTPS answer subscription URL")
	fs.Var(&deliveryFlag, "delivery", "Answer delivery mode: await, resume, batch, or none")
	fs.Var(&dryRunFlag, "dry-run", "Validate and render the request without sending it")
	fs.Var(&whyDifferentFlag, "why-different", "What changed since the prior ask (requires --again)")
	fs.Var(&waiverFlags, "waive", "Lint code=reason (repeatable)")
	fs.Var(&facetFlags, "facet", "Matcher key=value (repeatable)")
	fs.Var(&againFlag, "again", "File a new ask even though this question is already open, answered, or covered by a standing ruling")
	fs.Var(&irreversibleFlag, "irreversible", "Stakes: the recommended action cannot be undone")
	fs.Var(&costFlag, "cost", "Stakes: what the decision costs, in at most 80 characters")
	qualityFlags := &askQualityFlags{}
	qualityFlags.register(fs)
	if err := fs.Parse(flagArgs); err != nil {
		return nil, errnorm.Usage("invalid_flags", err.Error())
	}

	// Go's flag parser stops at a trailing positional. Never let a misplaced
	// preview flag become title text and fall through to the mutation path.
	if hasAskPreview(args) && !previewFlag.value {
		return nil, errnorm.Usage("invalid_flags", "put the title before flags so --preview is parsed")
	}
	if previewFlag.value && (dryRunFlag.set || deliveryFlag.set || onAnswerFlag.set || webhookFlag.set) {
		return nil, errnorm.Usage("invalid_flags", "--preview cannot be combined with --dry-run, --delivery, --on-answer or --webhook; preview performs no delivery")
	}
	if topLevelFlag.value || underFlag.set {
		return nil, errnorm.Usage("invalid_request", "--top-level and --under no longer create a subject card; pass --subject-ref card:<slug>, or omit it to use your standing Asks card")
	}
	trailingPositionals := fs.Args()
	if err := rejectHumanFromFileFlagConflicts(
		fromFileFlag,
		leadingPositionals,
		trailingPositionals,
		subjectRefFlag,
		threadIDFlag,
		bodyFlag,
		bodyFileFlag,
		titleFlag,
		requestIDFlag,
		requesterActorIDFlag,
		requesterAgentIDFlag,
		requesterLabelFlag,
		coverageHintFlag,
		severityFlag,
		recommendedResponseFlag,
		proposalFlags,
		refFlags,
	); err != nil {
		return nil, err
	}

	if fromFileFlag.set && (situationFlag.set || impactFlag.set || whyFlag.set || ifNoAnswerFlag.set || detailsFlag.set || len(alternativeFlags.values) > 0) {
		return nil, errnorm.Usage("invalid_request", "--from-file cannot be combined with structured authoring flags; put them in frontmatter")
	}
	var presentation askPresentation
	var proposalLintErr error
	var (
		title             string
		body              string
		threadID          string
		subjectRef        string
		relatedRefs       []string
		responseProposals []any
		requestID         string
		requesterActorID  string
		requesterAgentID  string
		requesterLabel    string
		fmFromFile        humanAttentionFileFrontmatter
	)

	if strings.TrimSpace(fromFileFlag.value) != "" {
		fm, mdBody, proposals, err := a.loadHumanAttentionFromMarkdownFile(strings.TrimSpace(fromFileFlag.value), kind, previewFlag.value)
		if err != nil {
			return nil, err
		}
		fmFromFile = fm
		presentation = fm.askPresentation
		title = fm.Title
		body = strings.TrimSpace(mdBody)
		subjectRef = fm.SubjectRef
		threadID = stripThreadRef(fm.ThreadID)
		relatedRefs = normalizeStringFilters(fm.Refs)
		responseProposals = proposals
		_, proposalLintErr = buildCLIHumanAttentionResponseProposals(fm.RecommendedResponse, fm.Proposals)
		requestID = fm.RequestID
		requesterActorID = firstNonEmpty(fm.RequesterActorID, strings.TrimSpace(cfg.ActorID))
		requesterAgentID = firstNonEmpty(fm.RequesterAgentID, strings.TrimSpace(cfg.AgentID), strings.TrimSpace(cfg.Agent))
		requesterLabel = firstNonEmpty(fm.RequesterLabel, strings.TrimSpace(cfg.Agent), requesterAgentID, requesterActorID)
	} else {
		title = strings.TrimSpace(titleFlag.value)
		if title == "" {
			titleTokens := append([]string{}, leadingPositionals...)
			titleTokens = append(titleTokens, trailingPositionals...)
			title = strings.TrimSpace(strings.Join(titleTokens, " "))
		}
		if title == "" {
			return nil, errnorm.Usage("invalid_request", "title/question text is required")
		}

		body = strings.TrimSpace(bodyFlag.value)
		if strings.TrimSpace(bodyFileFlag.value) != "" {
			content, err := a.readBodyInput(bodyFileFlag.value)
			if err != nil {
				return nil, err
			}
			body = strings.TrimSpace(string(content))
		}

		threadID = stripThreadRef(threadIDFlag.value)
		subjectRef = strings.TrimSpace(subjectRefFlag.value)
		relatedRefs = normalizeStringFilters(refFlags.values)

		requesterActorID = firstNonEmpty(strings.TrimSpace(requesterActorIDFlag.value), strings.TrimSpace(cfg.ActorID))
		requesterAgentID = firstNonEmpty(strings.TrimSpace(requesterAgentIDFlag.value), strings.TrimSpace(cfg.AgentID), strings.TrimSpace(cfg.Agent))
		requesterLabel = firstNonEmpty(strings.TrimSpace(requesterLabelFlag.value), strings.TrimSpace(cfg.Agent), requesterAgentID, requesterActorID)
		requestID = strings.TrimSpace(requestIDFlag.value)
		presentation = askPresentation{Situation: strings.TrimSpace(situationFlag.value), Impact: strings.TrimSpace(impactFlag.value), Recommendation: &askRecommendation{Action: strings.TrimSpace(recommendedResponseFlag.value), Why: strings.TrimSpace(whyFlag.value)}, IfNoAnswer: strings.TrimSpace(ifNoAnswerFlag.value), Details: strings.TrimSpace(detailsFlag.value)}
		for _, raw := range alternativeFlags.values {
			action, consequence, ok := strings.Cut(raw, "=")
			if !ok || strings.TrimSpace(action) == "" || strings.TrimSpace(consequence) == "" {
				return nil, errnorm.Usage("invalid_request", "--alternative requires Action=consequence")
			}
			presentation.Alternatives = append(presentation.Alternatives, askAlternative{Action: strings.TrimSpace(action), Consequence: strings.TrimSpace(consequence)})
			proposalFlags.values = append(proposalFlags.values, strings.TrimSpace(action))
		}
		var err error
		responseProposals, err = buildCLIHumanAttentionResponseProposals(recommendedResponseFlag.value, proposalFlags.values)
		// Collected with every other violation below, in preview and on submit.
		proposalLintErr = err
		if err != nil {
			responseProposals = nil
			for _, option := range append([]string{recommendedResponseFlag.value}, proposalFlags.values...) {
				if strings.TrimSpace(option) != "" {
					responseProposals = append(responseProposals, option)
				}
			}
		}
	}

	if err := qualityFlags.merge(&presentation); err != nil {
		return nil, err
	}
	shape, err := readAskShape(kind, subjectKeyFlag, approvalFlag, fmFromFile, strings.TrimSpace(fromFileFlag.value) != "")
	if err != nil {
		return nil, err
	}
	responseProposals = shape.pairApproval(&presentation, responseProposals)
	// Hard violations make the request invalid at the server; --force cannot
	// override them. They are reported together with the lint below.
	hardErrors := append(append([]string{}, fmFromFile.fileViolations...), presentation.boundViolations()...)
	if proposalLintErr != nil {
		hardErrors = append(hardErrors, errnorm.Normalize(proposalLintErr).Message)
	}
	links := append([]askEvidenceLink{}, fmFromFile.Evidence...)
	for _, raw := range evidenceFlags.values {
		label, u, ok := strings.Cut(raw, "=")
		if !ok {
			hardErrors = append(hardErrors, fmt.Sprintf("--evidence %q requires Label=URL", raw))
			continue
		}
		links = append(links, askEvidenceLink{Label: label, URL: u})
	}
	hardCode := "invalid_request"
	if strings.ContainsAny(title, "\r\n") {
		hardErrors, hardCode = append(hardErrors, "title must be one line; move detail into --body or --body-file ask.md"), "ask_title_invalid"
	}
	if n := utf8.RuneCountInString(title); n > 160 {
		hardErrors, hardCode = append(hardErrors, fmt.Sprintf("ask title exceeds the hard maximum of 160 characters (%d); move detail into --body or --body-file ask.md", n)), "ask_title_too_long"
	}
	if !byFlag.set && fmFromFile.By != "" {
		_ = byFlag.Set(fmFromFile.By)
	}
	if !topicFlag.set && fmFromFile.Topic != "" {
		_ = topicFlag.Set(fmFromFile.Topic)
	}
	if !defaultFlag.set && fmFromFile.Default != "" {
		_ = defaultFlag.Set(fmFromFile.Default)
	}
	decision, err := parseAskDecisionFlags(byFlag, blocksFlags.values, priorityFlag, a.clockNow())
	if err != nil {
		return nil, err
	}
	authoredLinks, linkErrors := parseAskReviewLinks(presentation.ReviewLinks, reviewLinkFlags.values)
	presentation.ReviewLinks = authoredLinks
	hardErrors = append(hardErrors, linkErrors...)
	candidate := askReviewPayload(title, body, subjectRef, relatedRefs, presentation, links)
	derivedLinks := reviewlinks.Derive(candidate, nil)
	missingReview := reviewlinks.NeedsReview(candidate) && len(derivedLinks) == 0
	waiver, waiverErr := askReviewWaiver(presentation.ReviewLinksWaived, reasonFlag.value, noReviewLinkFlag.value, forceFlag.value, missingReview)
	if waiverErr != nil {
		hardErrors = append(hardErrors, waiverErr.Error())
	}
	presentation.ReviewLinksWaived = waiver
	warnings, authoringErrors := lintAskAuthoringWithReview(strings.TrimSpace(body+"\n"+presentation.Details), relatedRefs, links, a.workspaceForges(cfg), derivedLinks, waiver != "")
	plainWarnings, lintErrors := lintAskPresentation(title, presentation, responseProposals)
	warnings = append(warnings, plainWarnings...)
	lintErrors = append(append(append([]string{}, hardErrors...), lintErrors...), authoringErrors...)
	var lintErr error
	if len(lintErrors) > 0 {
		lintErr = fmt.Errorf("%s", strings.Join(lintErrors, "; "))
	}
	again := againFlag.value || fmFromFile.Again
	policyFields := map[string]any{}
	if err := askPolicyFields(policyFields, again, whyDifferentFlag.value, waiverFlags.values, facetFlags.values, fmFromFile); err != nil {
		return nil, err
	}
	if previewFlag.value {
		if missingReview && waiver == "" && waiverErr == nil {
			warnings = append(warnings, reviewlinks.RequiredMessage)
		}
		rendered := renderAskPreview(title, body, presentation, responseProposals, links, derivedLinks...)
		if !cfg.JSON {
			a.writeOutput(a.Stdout, rendered+"\nLint:\n")
			for _, e := range lintErrors {
				a.writeOutput(a.Stdout, "error: "+e+"\n")
			}
			for _, w := range warnings {
				a.writeOutput(a.Stdout, "warning: "+w+"\n")
			}
			if len(lintErrors) == 0 && len(warnings) == 0 {
				a.writeOutput(a.Stdout, "No issues.\n")
			}
			return &commandResult{RawWritten: true}, nil
		}
		preview := map[string]any{"title": title, "body": body, "response_proposals": responseProposals, "evidence": links, "kind": kind}
		if subjectRef != "" {
			preview["subject_ref"] = subjectRef
		}
		if topic := firstNonEmpty(topicFlag.value, fmFromFile.Topic); topic != "" {
			preview["topic"] = topic
		}
		if choice := firstNonEmpty(defaultFlag.value, fmFromFile.Default); choice != "" {
			preview["default"] = choice
		}
		decision.apply(preview)
		shape.apply(preview)
		applyAskIntent(preview, again, irreversibleFlag.value, costFlag.value)
		for k, v := range policyFields {
			preview[k] = v
		}
		presentation.apply(preview)
		preview["review_links"] = reviewlinks.Objects(derivedLinks)
		return &commandResult{Data: map[string]any{"preview": preview, "rendered": rendered, "lint": map[string]any{"errors": lintErrors, "warnings": warnings, "valid": len(lintErrors) == 0}}}, nil
	}
	if forceFlag.value && strings.TrimSpace(reasonFlag.value) == "" {
		return nil, errnorm.Usage("invalid_request", "--force requires --reason")
	}
	if len(hardErrors) > 0 || evidenceShapeInvalid(links) {
		return nil, errnorm.WithDetails(errnorm.Usage(hardCode, fmt.Sprintf("%d problems: %s", len(lintErrors), lintErr.Error())), map[string]any{"violations": lintErrors, "forceable": false})
	}
	if lintErr != nil && !forceFlag.value {
		return nil, errnorm.WithDetails(errnorm.Usage("ask_authoring", fmt.Sprintf("%d problems: %s; or use --force --reason <explanation>", len(lintErrors), lintErr.Error())), map[string]any{"violations": lintErrors, "forceable": true})
	}
	var loopWarnings []output.Warning

	if subjectRef == "" && threadID == "" {
		current, err := a.currentCardRef(ctx, cfg)
		var typed *errnorm.Error
		if err != nil && (!errors.As(err, &typed) || typed.Code != "no_current_task") {
			return nil, err
		}
		subjectRef = current
	}
	if subjectRef != "" {
		if err := validateTypedRefShape(subjectRef); err != nil {
			return nil, err
		}
	}
	if prefix, id, splitErr := splitTypedRef(subjectRef); splitErr == nil && prefix == "thread" && threadID == "" {
		threadID = strings.TrimSpace(id)
	}
	if subjectRef != "" {
		prefix, _, splitErr := splitTypedRef(subjectRef)
		if splitErr == nil && prefix != "card" && prefix != "thread" {
			return nil, errnorm.Usage("invalid_request", "asks attach to a card; pass --subject-ref card:<slug>, or omit it to use your standing Asks card")
		}
	}
	var subjectBody map[string]any
	if threadID == "" && subjectRef != "" {
		resolvedThreadID, body, err := a.resolveHumanAttentionSubject(ctx, cfg, subjectRef)
		if err != nil {
			return nil, err
		}
		threadID, subjectBody = resolvedThreadID, body
	}
	if kind == "ask" {
		// Reuse the subject read that grounded the thread; an explicit
		// --thread-id skips it rather than adding a request.
		if moot := asMap(subjectBody["possibly_moot"]); moot["flagged"] == true {
			reason := firstNonEmpty(strings.TrimSpace(anyString(moot["reason"])), "its linked sources moved")
			loopWarnings = append(loopWarnings, askWarning("ask_overtaken_subject", reason+" since the subject last moved; if this decision is overtaken, run anx ask withdraw <ask-id> --reason overtaken", []string{"anx", "ask", "withdraw", "<ask-id>", "--reason", "overtaken"}))
		}
	}
	if threadID != "" {
		if err := validateID(threadID, "thread id"); err != nil {
			return nil, err
		}
	}
	for _, ref := range relatedRefs {
		if err := validateTypedRef(ref); err != nil {
			return nil, errnorm.Usage("invalid_request", err.Error())
		}
	}
	refs := append([]string{}, relatedRefs...)
	if subjectRef != "" {
		refs = append(refs, subjectRef)
	}
	if threadID != "" {
		refs = append(refs, "thread:"+threadID)
	}
	refs = uniqueStringsInOrder(refs)

	payload := map[string]any{
		"kind":               kind,
		"title":              title,
		"subject_ref":        subjectRef,
		"related_refs":       relatedRefs,
		"requester_actor_id": requesterActorID,
		"requester_agent_id": requesterAgentID,
		"requester_label":    requesterLabel,
		"response_proposals": responseProposals,
	}
	presentation.apply(payload)
	shape.apply(payload)
	payload["evidence"] = links
	payload["authoring_warnings"] = warnings
	if forceFlag.value {
		payload["authoring_override_reason"] = strings.TrimSpace(reasonFlag.value)
	}
	if supersedes := firstNonEmpty(supersedesFlag.value, fmFromFile.Supersedes); supersedes != "" {
		if !strings.HasPrefix(supersedes, "event:") {
			return nil, errnorm.Usage("invalid_request", "--supersedes requires event:<ask-id>")
		}
		payload["supersedes"] = supersedes
		refs = uniqueStringsInOrder(append(refs, supersedes))
	}
	if body != "" {
		payload["body"] = body
	}
	decision.apply(payload)
	if topicFlag.set {
		payload["topic"] = topicFlag.value
	}
	if defaultFlag.set {
		if !slices.Contains(responseProposals, any(defaultFlag.value)) {
			return nil, errnorm.Usage("invalid_request", "--default must equal one response proposal")
		}
		payload["default"] = defaultFlag.value
	}
	if utf8.RuneCountInString(strings.TrimSpace(costFlag.value)) > askCostMaxRunes {
		return nil, errnorm.Usage("invalid_request", "--cost is at most 80 characters; put the detail in --situation or --why")
	}
	applyAskIntent(payload, again, irreversibleFlag.value, costFlag.value)
	for k, v := range policyFields {
		payload[k] = v
	}
	if requestID != "" {
		if err := validateID(requestID, "request id"); err != nil {
			return nil, err
		}
		payload["request_id"] = requestID
	}
	if kind == "ask" {
		coverageHint := strings.TrimSpace(coverageHintFlag.value)
		if strings.TrimSpace(fromFileFlag.value) != "" {
			coverageHint = strings.TrimSpace(fmFromFile.CoverageHint)
		}
		if coverageHint != "" {
			payload["coverage_hint"] = coverageHint
		}
	}
	if kind == "escalate" {
		severity := strings.ToLower(strings.TrimSpace(severityFlag.value))
		if strings.TrimSpace(fromFileFlag.value) != "" {
			severity = strings.ToLower(strings.TrimSpace(fmFromFile.Severity))
		}
		if severity == "" {
			severity = "high"
		}
		if !isHumanEscalationSeverity(severity) {
			return nil, errnorm.Usage("invalid_request", "severity must be low, medium, high, or critical")
		}
		payload["severity"] = severity
	}

	eventBody := map[string]any{
		"type":    humanAttentionRequestedEventType,
		"summary": title,
		"refs":    refs,
		"payload": payload,
		"provenance": map[string]any{
			"sources": []string{"event:cli.ask"},
		},
	}
	if threadID != "" {
		eventBody["thread_id"] = threadID
	}
	bodyMap := map[string]any{
		"event": eventBody,
	}
	if actorIDFlag.set {
		bodyMap["actor_id"] = strings.TrimSpace(actorIDFlag.value)
	}
	if err := finalizeMutationActorID(bodyMap, cfg); err != nil {
		return nil, err
	}
	if err := validateEventsCreateInput(bodyMap, kind); err != nil {
		return nil, err
	}
	// Allocate the local registry key before publishing the ask. The command
	// never enters event JSON or a request to the server.
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	localAskID := "ev_" + hex.EncodeToString(random)
	delivery, err := a.resolveAskDelivery(cfg, askDeliveryInput{
		Explicit:     deliveryFlag.value,
		ExplicitSet:  deliveryFlag.set,
		OnAnswer:     onAnswerFlag.value,
		OnAnswerFlag: onAnswerFlag.set,
		AskID:        localAskID,
	})
	if err != nil {
		return nil, err
	}
	asMap(bodyMap["event"])["id"] = localAskID
	asMap(bodyMap["event"])["payload"].(map[string]any)["delivery"] = delivery.Mode
	if dryRunFlag.set && dryRunFlag.value {
		result := dryRunResult(kind, "events.create", nil, nil, bodyMap)
		result.Warnings = append(result.Warnings, askAuthoringWarnings(warnings)...)
		if missingReview && waiver == "" {
			result.Warnings = append(result.Warnings, output.Warning{Code: reviewlinks.RequiredCode, Message: reviewlinks.RequiredMessage})
		}
		result.Warnings = append(result.Warnings, loopWarnings...)
		result.Warnings = append(result.Warnings, askDeliveryWarnings(delivery)...)
		if data, ok := result.Data.(map[string]any); ok {
			data["delivery"] = askDeliveryResultView(delivery, "event:"+localAskID)
		}
		return result, nil
	}
	command := delivery.Command
	registryPath := ""
	var registration askResumeRegistration
	if delivery.Mode == askDeliveryResume {
		dir, err := a.askRegistryDir(cfg)
		if err != nil {
			return nil, err
		}
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		registryPath = askRegistryPath(dir, "event:"+localAskID)
		registration = askResumeRegistration{AskID: "event:" + localAskID, BaseURL: cfg.BaseURL, ActorID: cfg.ActorID, Command: command, Dir: cwd, ThreadID: threadID, State: "pending"}
	}
	// Recorded before publishing: a response lost after the server commits must
	// not cost this session its answer.
	askWaitWarning := a.recordAskForSession(cfg, "event:"+localAskID, title)
	result, err := a.invokeTypedJSON(ctx, cfg, kind, "events.create", nil, nil, bodyMap)
	if err != nil {
		return nil, err
	}
	result.Warnings = append(result.Warnings, askReviewServerWarnings(commandResultBody(result))...)
	result.Warnings = append(result.Warnings, askPolicyWarnings(commandResultBody(result))...)
	if redirect, ok := askRedirectResult(commandResultBody(result), subjectRef, kind); ok {
		a.settleRedirectedAskWait(cfg, "event:"+localAskID, title, commandResultBody(result))
		redirect.Warnings = append(redirect.Warnings, askPolicyWarnings(commandResultBody(result))...)
		return redirect, nil
	}
	if askWaitWarning != nil {
		result.Warnings = append(result.Warnings, *askWaitWarning)
	}
	event := asMap(asMap(commandResultBody(result))["event"])
	askRef := ""
	if id := strings.TrimSpace(anyString(event["id"])); id != "" {
		askRef = "event:" + id
		if delivery.Mode == askDeliveryResume {
			registration.AskID = askRef
			registration.AskRef = anyString(event["ref"])
			registration.ThreadID = firstNonEmpty(anyString(event["thread_id"]), threadID)
			if err = writeAskRegistration(registryPath, registration); err != nil {
				return nil, errnorm.WithDetails(errnorm.Local("registration_failed", "ask created; could not save local resume registration"), map[string]any{"ask_id": askRef})
			}
			_, e := a.invokeRawJSON(ctx, cfg, "ask subscribe", "POST", "/asks/"+url.PathEscape(id)+"/subscriptions", map[string]any{"kind": "bridge", "label": "host resume"})
			if e != nil {
				return nil, errnorm.WithDetails(errnorm.Local("subscription_failed", "ask was created but bridge subscription failed"), map[string]any{"ask_id": askRef})
			}
		}
		lint := commandResultBody(result)["ask_lint"]
		asMap(result.Data)["body"] = map[string]any{"ask_lint": lint, "ask_id": askRef, "subject_ref": firstNonEmpty(anyString(asMap(event["payload"])["subject_ref"]), subjectRef), "kind": kind, "event": event, "delivery": askDeliveryResultView(delivery, askRef)}
	}
	if webhookFlag.value != "" {
		id := anyString(event["id"])
		sub, e := a.invokeRawJSON(ctx, cfg, "ask webhook", "POST", "/asks/"+url.PathEscape(id)+"/subscriptions", map[string]any{"kind": "webhook", "label": "answer webhook", "url": webhookFlag.value})
		if e != nil {
			return nil, e
		}
		asMap(asMap(result.Data)["body"])["webhook"] = commandResultBody(sub)
	}
	for i := range loopWarnings {
		if askRef := anyString(asMap(asMap(result.Data)["body"])["ask_id"]); askRef != "" {
			loopWarnings[i].Message = strings.ReplaceAll(loopWarnings[i].Message, "<ask-id>", askRef)
			if details := asMap(loopWarnings[i].Details); details != nil {
				argv := stringList(details["suggest"])
				for j := range argv {
					if argv[j] == "<ask-id>" {
						argv[j] = askRef
					}
				}
				details["suggest"] = argv
			}
		}
	}
	for _, warning := range warnings {
		result.Warnings = append(result.Warnings, output.Warning{Code: "ask_authoring", Message: warning})
	}
	result.Warnings = append(result.Warnings, loopWarnings...)
	result.Warnings = append(result.Warnings, askDeliveryWarnings(delivery)...)
	return result, nil
}

func (a *App) resolveHumanAttentionThreadIDFromSubjectRef(ctx context.Context, cfg config.Resolved, subjectRef string) (string, error) {
	threadID, _, err := a.resolveHumanAttentionSubject(ctx, cfg, subjectRef)
	return threadID, err
}

// resolveHumanAttentionSubject returns the subject's grounding thread and the
// subject body it read, so callers can reuse it (for example possibly_moot).
func (a *App) resolveHumanAttentionSubject(ctx context.Context, cfg config.Resolved, subjectRef string) (string, map[string]any, error) {
	prefix, _, err := splitTypedRef(subjectRef)
	if err != nil {
		return "", nil, err
	}
	// Every thread-backed subject resolves its own grounding thread. Asking an
	// agent to discover a thread id in order to ask a human about a Task or a
	// Doc would push a purely internal noun into the conversation — the whole
	// point of these commands is that the agent names the subject an operator
	// can see and the CLI grounds it.
	var body map[string]any
	switch strings.TrimSpace(prefix) {
	case "topic":
		body, err = a.fetchTopicBody(ctx, cfg, subjectRef)
	case "card":
		body, err = a.fetchCardBody(ctx, cfg, subjectRef)
		if isRemoteNotFound(err) {
			normalized := errnorm.Normalize(err)
			normalized.Message = "asks attach to a card in the same workspace; choose a same-workspace --subject-ref card:<slug>, or rerun with --workspace <alias> for the card's workspace"
			errnorm.AnnotateDetail(normalized, "requested_ref", subjectRef)
			errnorm.AnnotateDetail(normalized, "ask_subject", "card")
			err = normalized
		}
	case "document":
		body, err = a.fetchDocumentBody(ctx, cfg, subjectRef)
	default:
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	threadID := strings.TrimSpace(anyString(body["thread_id"]))
	if threadID == "" {
		return "", nil, errnorm.Usage("invalid_request", fmt.Sprintf("%s does not expose a backing thread_id; pass --thread-id explicitly", subjectRef))
	}
	return threadID, body, nil
}

func isHumanEscalationSeverity(value string) bool {
	switch strings.TrimSpace(value) {
	case "low", "medium", "high", "critical":
		return true
	default:
		return false
	}
}

func splitTypedRef(ref string) (prefix string, id string, err error) {
	ref = strings.TrimSpace(ref)
	idx := strings.Index(ref, ":")
	if idx <= 0 || idx >= len(ref)-1 {
		return "", "", fmt.Errorf("typed ref %q must be in \"<prefix>:<value>\" form", ref)
	}
	return strings.TrimSpace(ref[:idx]), strings.TrimSpace(ref[idx+1:]), nil
}

// briefDeadlineDecisions counts open decisions with a decide_by in one brief.v1
// read. atLeast is true when the brief's decisions section is truncated.
func (a *App) briefDeadlineDecisions(ctx context.Context, cfg config.Resolved) (count int, atLeast bool, ok bool) {
	result, err := a.invokeTypedJSON(ctx, cfg, "orient", "brief.get", nil, nil, nil)
	if err != nil {
		return 0, false, false
	}
	brief := commandResultBody(result)
	if brief == nil {
		return 0, false, false
	}
	for _, raw := range asSlice(brief["decisions"]) {
		if strings.TrimSpace(anyString(asMap(raw)["decide_by"])) != "" {
			count++
		}
	}
	truncated, _ := asMap(brief["truncated"])["decisions"].(bool)
	return count, truncated, true
}
