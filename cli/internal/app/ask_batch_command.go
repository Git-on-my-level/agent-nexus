package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
	"agent-nexus-cli/internal/workspaceconfig"
	"agent-nexus-reviewlinks"
)

type askBatchEntry struct {
	askPresentation
	Title        string              `json:"title"`
	Body         string              `json:"body"`
	SubjectRef   string              `json:"subject_ref"`
	ThreadID     string              `json:"thread_id"`
	Refs         []string            `json:"refs"`
	Recommend    string              `json:"recommend"`
	Alts         []string            `json:"alts"`
	RequestID    string              `json:"request_id"`
	CoverageHint string              `json:"coverage_hint"`
	Evidence     []askEvidenceLink   `json:"evidence"`
	Supersedes   string              `json:"supersedes"`
	Delivery     string              `json:"delivery"`
	OnAnswer     string              `json:"on_answer"`
	By           string              `json:"by"`
	Blocks       []string            `json:"blocks"`
	Priority     string              `json:"priority"`
	Note         string              `json:"note"`
	MultiSelect  bool                `json:"multi_select"`
	Topic        string              `json:"topic"`
	Default      string              `json:"default"`
	Again        bool                `json:"again"`
	WhyDifferent string              `json:"why_different"`
	Facets       map[string]string   `json:"facets"`
	LintWaivers  []map[string]string `json:"lint_waivers"`
	policyFields map[string]any
	decision     askDecision
	shared       bool // the batch states a shared context
	sharedLinks  []reviewlinks.Link

	proposals      []any               `json:"-"`
	decided        askDeliveryDecision `json:"-"`
	deliveryInput  askDeliveryInput    `json:"-"`
	eventID        string              `json:"-"`
	thread         string              `json:"-"`
	subject        string              `json:"-"`
	requesterActor string              `json:"-"`
	requesterLabel string              `json:"-"`
	overrideReason string              `json:"-"`
	lintWarnings   []string            `json:"-"`
	missingReview  bool                `json:"-"`
}

// runAskBatch files 2..10 related asks as one atomic batch through
// POST /asks/batch. Per-request cost is bounded by the batch cap (10).
func (a *App) runAskBatch(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	fs := newSilentFlagSet("ask batch")
	var (
		fromFileFlag trackedString
		deliveryFlag trackedString
		forceFlag    trackedBool
		reasonFlag   trackedString
		dryRunFlag   trackedBool
		againFlag    trackedBool
		actorIDFlag  trackedString
		onAnswerFlag trackedString
	)
	fs.Var(&fromFileFlag, "from-file", "JSON file (or - for stdin) with {\"asks\":[...]}")
	fs.Var(&deliveryFlag, "delivery", "Default answer delivery mode: await, resume, batch, or none")
	fs.Var(&onAnswerFlag, "on-answer", "Default host-only resume command for members without their own")
	fs.Var(&forceFlag, "force", "Override authoring lint for every member with --reason")
	fs.Var(&reasonFlag, "reason", "Recorded authoring override reason")
	fs.Var(&actorIDFlag, "actor-id", "Actor id for the batch author")
	fs.Var(&dryRunFlag, "dry-run", "Validate and render the batch without sending it")
	fs.Var(&againFlag, "again", "File a new batch even though these questions are already open or answered on the card")
	if err := fs.Parse(args); err != nil {
		return nil, errnorm.Usage("invalid_flags", err.Error())
	}
	if len(fs.Args()) > 0 {
		return nil, errnorm.Usage("invalid_request", "ask batch takes its asks from --from-file; positional text belongs to individual asks")
	}
	if strings.TrimSpace(fromFileFlag.value) == "" {
		return nil, errnorm.Usage("invalid_request", "--from-file <asks.json> is required (use - for stdin)")
	}
	if forceFlag.value && strings.TrimSpace(reasonFlag.value) == "" {
		return nil, errnorm.Usage("invalid_request", "--force requires --reason")
	}

	raw, err := a.readBodyInput(strings.TrimSpace(fromFileFlag.value))
	if err != nil {
		return nil, err
	}
	decoded, err := decodeJSONPayload(raw)
	if err != nil {
		return nil, errnorm.Usage("invalid_request", "--from-file must hold JSON: "+err.Error())
	}
	document, _ := decoded.(map[string]any)
	if document == nil {
		return nil, errnorm.Usage("invalid_request", "--from-file JSON must be an object with an asks array")
	}
	rawAsks, _ := document["asks"].([]any)
	if len(rawAsks) == 0 {
		return nil, errnorm.Usage("invalid_request", "asks must contain 2 to 10 ask entries")
	}
	if len(rawAsks) < askBatchMinMembers || len(rawAsks) > askBatchMaxMembers {
		return nil, errnorm.Usage("invalid_request", fmt.Sprintf("asks must contain between %d and %d ask entries (a single ask belongs to anx ask)", askBatchMinMembers, askBatchMaxMembers))
	}
	batchDefaultDelivery, _ := document["delivery"].(string)
	batchContext, err := decodeAskBatchContext(document["context"])
	if err != nil {
		return nil, errnorm.Usage("invalid_request", err.Error())
	}

	entries := make([]askBatchEntry, 0, len(rawAsks))
	sharedLinks := batchContext.derivedReviewLinks()
	for index, rawAsk := range rawAsks {
		entry, err := decodeAskBatchEntry(rawAsk, index)
		if err != nil {
			return nil, err
		}
		entry.shared = batchContext != nil
		entry.sharedLinks = sharedLinks
		entries = append(entries, entry)
	}

	// One random id per member before delivery resolution and publishing:
	// resume commands embed the real ask id in their request keys, exactly
	// like the single-ask path.
	for index := range entries {
		random := make([]byte, 16)
		if _, err := rand.Read(random); err != nil {
			return nil, errnorm.Local("request_key_failed", "failed to allocate ask id")
		}
		entries[index].eventID = "ev_" + hex.EncodeToString(random)
	}

	forges := a.workspaceForges(cfg)
	var contextWarnings []output.Warning
	if batchContext != nil {
		warnings, lintErrors, hard := batchContext.lint(forges)
		if len(hard) > 0 {
			violations := append(hard, lintErrors...)
			return nil, errnorm.WithDetails(errnorm.Usage("invalid_request", "context: "+strings.Join(violations, "; ")), map[string]any{"violations": violations, "forceable": false})
		}
		if len(lintErrors) > 0 && !forceFlag.value {
			return nil, errnorm.WithDetails(errnorm.Usage("ask_authoring", "context: "+strings.Join(lintErrors, "; ")+"; or use --force --reason <explanation>"), map[string]any{"violations": lintErrors, "forceable": true})
		}
		for _, message := range warnings {
			contextWarnings = append(contextWarnings, output.Warning{Code: "ask_authoring", Message: "context: " + message})
		}
	}
	sharedThread := ""
	threadCache := map[string]string{}
	for index := range entries {
		entry := &entries[index]
		entry.Again = entry.Again || againFlag.value
		entry.policyFields = map[string]any{}
		if err := askPolicyFields(entry.policyFields, entry.Again, entry.WhyDifferent, nil, nil, humanAttentionFileFrontmatter{Facets: entry.Facets, LintWaivers: entry.LintWaivers}); err != nil {
			return nil, err
		}
		if entry.Again {
			entry.policyFields["again"] = true
		}
		if err := a.prepareAskBatchEntry(cfg, entry, index, batchDefaultDelivery, deliveryFlag, onAnswerFlag, forceFlag, reasonFlag, threadCache, forges); err != nil {
			return nil, err
		}
		if sharedThread == "" {
			sharedThread = entry.thread
		} else if entry.thread != sharedThread {
			return nil, errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d] lands on thread %s but the batch is grounded on %s; every ask in a batch must share one thread", index, entry.thread, sharedThread))
		}
	}

	if !againFlag.value && !dryRunFlag.value {
		if repeat, err := a.repeatedAskBatch(ctx, cfg, entries, sharedThread); repeat != nil || err != nil {
			return repeat, err
		}
	}

	members := make([]map[string]any, 0, len(entries))
	for index := range entries {
		members = append(members, a.buildAskBatchMember(&entries[index]))
	}
	bodyMap := map[string]any{"asks": members}
	if batchContext != nil {
		bodyMap["context"] = batchContext.payload()
	}
	if actorIDFlag.set {
		bodyMap["actor_id"] = strings.TrimSpace(actorIDFlag.value)
	}
	if err := finalizeMutationActorID(bodyMap, cfg); err != nil {
		return nil, err
	}

	if dryRunFlag.set && dryRunFlag.value {
		result := dryRunResult("ask batch", "asks.batch.create", nil, nil, bodyMap)
		if data, ok := result.Data.(map[string]any); ok {
			data["batch_size"] = len(entries)
			data["preview"] = askBatchPreview(entries, batchContext)
		}
		result.Warnings = append(append(result.Warnings, contextWarnings...), askBatchWarnings(entries)...)
		for index, entry := range entries {
			if entry.missingReview {
				result.Warnings = append(result.Warnings, output.Warning{
					Code:    reviewlinks.RequiredCode,
					Message: fmt.Sprintf("asks[%d]: %s", index, reviewlinks.RequiredMessage),
				})
			}
		}
		return result, nil
	}

	// Recorded before publishing, as a single ask is.
	askWaitWarnings := []output.Warning{}
	for index := range entries {
		// The first member's local id groups the batch for anx await --answers.
		if warning := a.recordAskForSession(cfg, "event:"+entries[index].eventID, entries[index].Title, entries[0].eventID); warning != nil {
			askWaitWarnings = append(askWaitWarnings, *warning)
		}
	}
	result, err := a.invokeTypedJSON(ctx, cfg, "ask batch", "asks.batch.create", nil, nil, bodyMap)
	if err != nil {
		return nil, err
	}
	result.Warnings = append(result.Warnings, askWaitWarnings...)
	body := commandResultBody(result)
	result.Warnings = append(result.Warnings, askReviewServerWarnings(body)...)
	result.Warnings = append(result.Warnings, askPolicyWarnings(body)...)
	batchID := anyString(body["batch_id"])
	events := asSlice(body["events"])
	askViews := make([]map[string]any, 0, len(entries))
	registrationFailures := 0
	for index := range entries {
		entry := &entries[index]
		askRef := "event:" + entry.eventID
		subject := entry.subject
		if index < len(events) {
			event := asMap(events[index])
			subject = firstNonEmpty(anyString(asMap(event["payload"])["subject_ref"]), subject)
			if event["type"] == "message_posted" {
				a.settleRedirectedAskWait(cfg, askRef, entry.Title, map[string]any{"redirected": "tell"})
				askViews = append(askViews, map[string]any{"title": entry.Title, "subject_ref": subject, "event": event, "redirected": "tell"})
				continue
			}
			entry.thread = firstNonEmpty(anyString(event["thread_id"]), entry.thread)
		}
		askView := map[string]any{
			"ask_id":      askRef,
			"title":       entry.Title,
			"subject_ref": subject,
			"delivery":    askDeliveryResultView(entry.decided, askRef),
		}
		if entry.decided.Mode == askDeliveryResume {
			if err := a.registerAskBatchResume(ctx, cfg, entry, askRef); err != nil {
				registrationFailures++
				askView["registration_error"] = err.Error()
			}
		}
		askViews = append(askViews, askView)
	}
	if len(askViews) != len(entries) {
		return nil, errnorm.Local("invalid_response", "ask batch result is incomplete")
	}
	asMap(result.Data)["body"] = map[string]any{
		"batch_id":  batchID,
		"ask_count": len(askViews),
		"asks":      askViews,
	}
	result.Warnings = append(append(result.Warnings, contextWarnings...), askBatchWarnings(entries)...)
	if registrationFailures > 0 {
		result.Warnings = append(result.Warnings, askBatchRegistrationWarning(registrationFailures))
	}
	return result, nil
}

func askBatchRegistrationWarning(failures int) output.Warning {
	return output.Warning{
		Code:    "registration_failed",
		Message: fmt.Sprintf("%d ask(s) were created but their resume registration failed; delivery falls back to anx inbox list --status answered", failures),
	}
}

const askBatchMinMembers = 2
const askBatchMaxMembers = 10

func decodeAskBatchEntry(raw any, index int) (askBatchEntry, error) {
	invalid := func(message string) (askBatchEntry, error) {
		return askBatchEntry{}, errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d]: %s", index, message))
	}
	entry := askBatchEntry{}
	object, ok := raw.(map[string]any)
	if !ok {
		return invalid("each entry must be an object")
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return invalid(err.Error())
	}
	if err := json.Unmarshal(encoded, &entry.askPresentation); err != nil {
		return invalid("invalid structured ask fields: " + err.Error())
	}
	entry.Title = strings.TrimSpace(anyString(object["title"]))
	if question := strings.TrimSpace(anyString(object["question"])); question != "" {
		if entry.Title != "" && entry.Title != question {
			return invalid("give the question as title or question, not both")
		}
		entry.Title = question
	}
	entry.Note = strings.TrimSpace(anyString(object["note"]))
	if raw, present := object["multi_select"]; present {
		multi, ok := raw.(bool)
		if !ok {
			return invalid("multi_select must be true or false")
		}
		entry.MultiSelect = multi
	}
	entry.Body = strings.TrimSpace(anyString(object["body"]))
	entry.SubjectRef = strings.TrimSpace(anyString(object["subject_ref"]))
	entry.ThreadID = strings.TrimSpace(anyString(object["thread_id"]))
	entry.Recommend = strings.TrimSpace(anyString(object["recommend"]))
	if entry.Recommendation != nil {
		entry.Recommend = firstNonEmpty(entry.Recommend, entry.Recommendation.Action)
	}
	entry.RequestID = strings.TrimSpace(anyString(object["request_id"]))
	entry.CoverageHint = strings.TrimSpace(anyString(object["coverage_hint"]))
	entry.Supersedes = strings.TrimSpace(anyString(object["supersedes"]))
	entry.Delivery = strings.TrimSpace(anyString(object["delivery"]))
	entry.OnAnswer = strings.TrimSpace(anyString(object["on_answer"]))
	if rawRefs, ok := object["refs"].([]any); ok {
		for _, value := range rawRefs {
			if ref := strings.TrimSpace(anyString(value)); ref != "" {
				entry.Refs = append(entry.Refs, ref)
			}
		}
	}
	if rawAlts, ok := object["alts"].([]any); ok {
		for _, value := range rawAlts {
			if alt := strings.TrimSpace(anyString(value)); alt != "" {
				entry.Alts = append(entry.Alts, alt)
			}
		}
	}
	if rawEvidence, ok := object["evidence"].([]any); ok {
		for _, value := range rawEvidence {
			link, ok := value.(map[string]any)
			if !ok {
				return invalid("evidence entries must be objects with label and url")
			}
			entry.Evidence = append(entry.Evidence, askEvidenceLink{Label: anyString(link["label"]), URL: anyString(link["url"])})
		}
	}
	entry.By = strings.TrimSpace(anyString(object["by"]))
	entry.Priority = strings.TrimSpace(anyString(object["priority"]))
	if rawBlocks, ok := object["blocks"].([]any); ok {
		for _, value := range rawBlocks {
			entry.Blocks = append(entry.Blocks, anyString(value))
		}
	}
	decision, err := parseAskDecisionFlags(trackedString{value: entry.By, set: entry.By != ""}, entry.Blocks, trackedString{value: entry.Priority, set: entry.Priority != ""}, time.Now())
	if err != nil {
		return invalid(err.Error())
	}
	entry.decision = decision
	return entry, nil
}

// prepareAskBatchEntry applies the same per-ask authoring rules as `anx ask`:
// title rules, authoring lint, card subject, thread grounding and delivery
// resolution. Shared state (threads, threads cache) keeps cost bounded by the
// batch size.
func (a *App) prepareAskBatchEntry(
	cfg config.Resolved,
	entry *askBatchEntry,
	index int,
	batchDefaultDelivery string,
	deliveryFlag trackedString,
	onAnswerFlag trackedString,
	forceFlag trackedBool,
	reasonFlag trackedString,
	threadCache map[string]string,
	forges []workspaceconfig.Forge,
) error {
	hard := entry.askPresentation.boundViolations()
	if entry.Title == "" {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d].title (or question) is required", index))
	}
	if strings.ContainsAny(entry.Title, "\r\n") {
		return errnorm.Usage("ask_title_invalid", fmt.Sprintf("asks[%d].title must be one line; move detail into body", index))
	}
	if utf8.RuneCountInString(entry.Title) > 160 {
		return errnorm.Usage("ask_title_too_long", fmt.Sprintf("asks[%d].title exceeds the hard maximum of 160 characters", index))
	}
	for _, ref := range entry.Refs {
		if err := validateTypedRef(ref); err != nil {
			return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d]: %v", index, err))
		}
	}
	for _, alt := range entry.Alternatives {
		entry.Alts = append(entry.Alts, alt.Action)
	}
	options := []any{entry.Recommend}
	for _, alt := range entry.Alts {
		options = append(options, alt)
	}
	if entry.Topic != "" && !rulingTopicPattern.MatchString(entry.Topic) {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d].topic must be a slug", index))
	}
	if entry.Default != "" && !slices.Contains(options, any(entry.Default)) {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d].default must equal one response proposal", index))
	}
	if entry.ReviewLinks != nil {
		if err := reviewlinks.ValidateLinks(entry.ReviewLinks); err != nil {
			hard = append(hard, err.Error())
		}
	}
	candidate := askReviewPayload(entry.Title, entry.Body, entry.SubjectRef, entry.Refs, entry.askPresentation, entry.Evidence)
	links := append(reviewlinks.Derive(candidate, nil), entry.sharedLinks...)
	missingReview := reviewlinks.NeedsReview(candidate) && len(links) == 0
	waiver, err := askReviewWaiver(entry.ReviewLinksWaived, reasonFlag.value, false, forceFlag.value, missingReview)
	if err != nil {
		hard = append(hard, err.Error())
	}
	entry.ReviewLinksWaived = waiver
	warnings, authoringErrors := lintAskAuthoringWithReview(strings.TrimSpace(entry.Body+"\n"+entry.Details), entry.Refs, entry.Evidence, forges, links, waiver != "")
	plainWarnings, lintErrors := lintAskPresentationShared(entry.Title, entry.askPresentation, options, entry.shared)
	warnings = append(warnings, plainWarnings...)
	lintErrors = append(append(append([]string{}, hard...), lintErrors...), authoringErrors...)
	if len(hard) > 0 || evidenceShapeInvalid(entry.Evidence) {
		return errnorm.WithDetails(errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d]: %s", index, strings.Join(lintErrors, "; "))), map[string]any{"violations": lintErrors, "forceable": false})
	}
	if len(lintErrors) > 0 && !forceFlag.value {
		return errnorm.WithDetails(errnorm.Usage("ask_authoring", fmt.Sprintf("asks[%d]: %s; or use --force --reason <explanation>", index, strings.Join(lintErrors, "; "))), map[string]any{"violations": lintErrors, "forceable": true})
	}
	entry.lintWarnings = warnings
	entry.missingReview = missingReview && waiver == ""

	if entry.SubjectRef == "" {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d].subject_ref is required; ask batch always names its subject", index))
	}
	if !strings.HasPrefix(entry.SubjectRef, "card:") {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d].subject_ref must be card:<ref>; put documents or topics in refs evidence", index))
	}
	if err := validateTypedRefShape(entry.SubjectRef); err != nil {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d]: %v", index, err))
	}
	entry.subject = entry.SubjectRef
	entry.requesterActor = strings.TrimSpace(cfg.ActorID)
	entry.requesterLabel = firstNonEmpty(strings.TrimSpace(cfg.Agent), entry.requesterActor)

	threadID := strings.TrimSpace(entry.ThreadID)
	if threadID == "" {
		if cached, ok := threadCache[entry.subject]; ok {
			threadID = cached
		} else {
			resolved, err := a.resolveHumanAttentionThreadIDFromSubjectRef(context.Background(), cfg, entry.subject)
			if err != nil {
				return err
			}
			threadID = resolved
			threadCache[entry.subject] = resolved
		}
	}
	if err := validateID(threadID, "thread id"); err != nil {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d]: %v", index, err))
	}
	entry.thread = threadID

	proposals, err := buildCLIHumanAttentionResponseProposals(entry.Recommend, entry.Alts)
	if err != nil {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d]: %v", index, err))
	}
	entry.proposals = proposals

	explicitDelivery := entry.Delivery
	explicitSet := explicitDelivery != ""
	if !explicitSet && deliveryFlag.set {
		explicitDelivery = deliveryFlag.value
		explicitSet = true
	}
	if !explicitSet && strings.TrimSpace(batchDefaultDelivery) != "" {
		explicitDelivery = batchDefaultDelivery
		explicitSet = true
	}
	onAnswer := entry.OnAnswer
	if strings.TrimSpace(onAnswer) == "" {
		onAnswer = onAnswerFlag.value
	}
	entry.deliveryInput = askDeliveryInput{
		Explicit:     explicitDelivery,
		ExplicitSet:  explicitSet,
		OnAnswer:     onAnswer,
		OnAnswerFlag: strings.TrimSpace(onAnswer) != "",
		AskID:        entry.eventID,
	}
	decision, err := a.resolveAskDelivery(cfg, entry.deliveryInput)
	if err != nil {
		return errnorm.Usage("invalid_request", fmt.Sprintf("asks[%d]: %v", index, err))
	}
	entry.decided = decision
	if forceFlag.value {
		entry.overrideReason = strings.TrimSpace(reasonFlag.value)
	}
	return nil
}

// buildAskBatchMember assembles one human_attention_requested event in the
// same shape `anx ask` publishes.
func (a *App) buildAskBatchMember(entry *askBatchEntry) map[string]any {
	relatedRefs := normalizeStringFilters(entry.Refs)
	refs := uniqueStringsInOrder(append([]string{"thread:" + entry.thread, entry.subject}, relatedRefs...))
	payload := map[string]any{
		"kind":               "ask",
		"title":              entry.Title,
		"subject_ref":        entry.subject,
		"related_refs":       relatedRefs,
		"requester_actor_id": entry.requesterActor,
		"requester_label":    entry.requesterLabel,
		"response_proposals": entry.proposals,
		"evidence":           entry.Evidence,
		"authoring_warnings": entry.lintWarnings,
		"delivery":           entry.decided.Mode,
	}
	if entry.Evidence == nil {
		payload["evidence"] = []askEvidenceLink{}
	}
	entry.askPresentation.apply(payload)
	if entry.overrideReason != "" {
		payload["authoring_override_reason"] = entry.overrideReason
	}
	if entry.Body != "" {
		payload["body"] = entry.Body
	}
	if entry.Note != "" {
		payload["note"] = entry.Note
	}
	if entry.MultiSelect {
		payload["multi_select"] = true
	}
	if entry.RequestID != "" {
		payload["request_id"] = entry.RequestID
	}
	if entry.CoverageHint != "" {
		payload["coverage_hint"] = entry.CoverageHint
	}
	entry.decision.apply(payload)
	for key, value := range entry.policyFields {
		payload[key] = value
	}
	if entry.Topic != "" {
		payload["topic"] = entry.Topic
	}
	if entry.Default != "" {
		payload["default"] = entry.Default
	}
	if entry.Supersedes != "" {
		payload["supersedes"] = entry.Supersedes
		refs = uniqueStringsInOrder(append(refs, entry.Supersedes))
	}
	return map[string]any{
		"type":      humanAttentionRequestedEventType,
		"id":        entry.eventID,
		"thread_id": entry.thread,
		"summary":   entry.Title,
		"refs":      refs,
		"payload":   payload,
		"provenance": map[string]any{
			"sources": []string{"event:cli.ask"},
		},
	}
}

func (a *App) registerAskBatchResume(ctx context.Context, cfg config.Resolved, entry *askBatchEntry, askRef string) error {
	dir, err := a.askRegistryDir(cfg)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	askID := strings.TrimPrefix(askRef, "event:")
	registryPath := askRegistryPath(dir, askRef)
	// A retry keeps an existing registration, whose command may be the one still
	// waiting. Subscribing is idempotent, so a failed earlier attempt is repaired.
	if _, statErr := os.Stat(registryPath); os.IsNotExist(statErr) {
		registration := askResumeRegistration{AskID: askRef, BaseURL: cfg.BaseURL, ActorID: cfg.ActorID, Command: entry.decided.Command, Dir: cwd, ThreadID: entry.thread, State: "pending"}
		if err := writeAskRegistration(registryPath, registration); err != nil {
			return err
		}
	}
	if _, err := a.invokeRawJSON(ctx, cfg, "ask subscribe", "POST", "/asks/"+url.PathEscape(askID)+"/subscriptions", map[string]any{"kind": "bridge", "label": "host resume"}); err != nil {
		return err
	}
	return nil
}

func askBatchWarnings(entries []askBatchEntry) []output.Warning {
	warnings := make([]output.Warning, 0)
	for index, entry := range entries {
		for _, message := range entry.lintWarnings {
			warnings = append(warnings, output.Warning{Code: "ask_authoring", Message: fmt.Sprintf("asks[%d]: %s", index, message)})
		}
		warnings = append(warnings, askDeliveryWarnings(entry.decided)...)
	}
	return warnings
}
