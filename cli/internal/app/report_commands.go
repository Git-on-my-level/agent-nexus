package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
	"agent-nexus-cli/internal/visualreport"
)

var reportSubcommandSpec = subcommandSpec{
	command: "report",
	valid:   []string{"schema", "validate", "publish", "templates", "init", "preview"},
	examples: []string{
		"anx report schema",
		"anx report schema --type evidence-table",
		"anx report templates",
		"anx report init --template workspace-overview > dashboard.json",
		"anx report preview dashboard.json",
		"anx report validate ./dashboard.json",
		"anx report publish ./dashboard.json --topic topic:launch",
	},
}

func isReportLocalCommand(args []string) bool {
	if len(args) == 0 || args[0] != "report" {
		return false
	}
	if len(args) == 1 {
		return true
	}
	return reportSubcommandSpec.normalize(args[1]) != "render"
}

func init() {
	localHelperTopics = append(localHelperTopics,
		localHelperTopic{
			Path: "report templates", Summary: "List live report templates and their purpose.",
			JSONShape:   "`templates[]` with `name` and `purpose`",
			Composition: "Pure local helper; no credentials or network required.",
			Examples:    []string{"anx report templates"},
		},
		localHelperTopic{
			Path: "report init", Summary: "Generate a report template wired to live workspace queries.",
			JSONShape:   "A version 1 `anx.visual-report` document on stdout.",
			Composition: "Pure local helper. Start with a template, add narrative, then preview before sharing.",
			Examples:    []string{"anx report init --template workspace-overview > dashboard.json", "anx report init --template initiative --card card:launch > initiative.json"},
			Flags: []localHelperFlag{
				{Name: "--template <name>", Description: "Defaults to workspace-overview. One of workspace-overview, initiative, weekly-review, release-readiness, incident-review, fleet-health, anx-health."},
				{Name: "--topic <ref>", Description: "Scope project-based live queries to a topic."},
				{Name: "--card <ref>", Description: "Scope a card-centered template to an initiative card."},
			},
		},
		localHelperTopic{
			Path: "report preview", Summary: "Render a report to PNG and summarize each panel's source and freshness.",
			JSONShape:   "`png`, `rendered`, `panels[]` with `what`, `source`, and `freshness`",
			Composition: "Read-only. A document uses current authorized live data; a file is materialized in memory without publishing it.",
			Examples:    []string{"anx report preview ./dashboard.json", "anx report preview doc:dashboard --output /tmp/dashboard.png"},
			Flags: []localHelperFlag{
				{Name: "<doc|file>", Description: "Saved report document ref, or local visual report JSON path."},
				{Name: "--output <png>", Description: "PNG destination; defaults to report-preview.png."},
			},
		},
		localHelperTopic{
			Path: "report schema", Summary: "Print the visual report fields, panel data shapes, limits, and examples, generated from the validator.",
			JSONShape:   "`kind`, `schema_version`, `panel_types`, `document`, `panels`, `limits`, `layout`, `example`; with --type: `panel` (`type`, `live`, `series_bindable`, `shapes`, `query_fields`, `notes`, `example`)",
			Composition: "Pure local helper; no credentials or network required.",
			Examples:    []string{"anx report schema", "anx report schema --type chart", "anx report schema --type live-asks --json"},
			Flags:       []localHelperFlag{{Name: "--type <panel-type>", Description: "Describe one panel type: its required and optional fields, nested shapes, enums, live query fields, and a valid example panel."}},
		},
		localHelperTopic{
			Path: "report validate", Summary: "Validate a visual report file or stdin against the renderer's schema.",
			JSONShape:   "`recognized`, `valid`, `errors`, `panel_count`",
			Composition: "Pure local helper using the same report contract as the web renderer.",
			Examples:    []string{"anx report validate ./dashboard.json", "cat dashboard.json | anx report validate -"},
			Flags:       []localHelperFlag{{Name: "<file|->", Description: "Report JSON path, or - to read stdin."}},
		},
		localHelperTopic{
			Path: "report publish", Summary: "Validate, publish, read back, and revalidate a visual report document.",
			JSONShape:   "`doc_ref`, optional `web_url`, `title`, `action`, `panel_count`, `validated`",
			Composition: "Creates a topic-linked document or revises a matching visual report. An explicit --doc resolves exactly; replacing another document requires --replace.",
			Examples:    []string{"anx report publish ./dashboard.json --topic topic:launch", "anx report publish ./dashboard.json --topic topic:launch --title \"Fleet Dashboard\" --doc doc:fleet-dashboard --replace"},
			Flags: []localHelperFlag{
				{Name: "<file>", Description: "Visual report JSON path."},
				{Name: "--topic <ref>", Description: "Existing topic to anchor the report."},
				{Name: "--title <text>", Description: "Document title; defaults to the report title."},
				{Name: "--doc <ref>", Description: "Existing document in the topic to revise."},
				{Name: "--replace", Description: "Allow replacing an explicitly selected non-report document."},
			},
		},
	)
}

func (a *App) runReportCommand(ctx context.Context, args []string, cfg config.Resolved) (string, *commandResult, error) {
	if len(args) == 0 || isHelpToken(args[0]) {
		text, _ := helpTopicText("report")
		return "report", &commandResult{Text: text, Data: map[string]any{"help_text": text}}, nil
	}
	sub := reportSubcommandSpec.normalize(args[0])
	switch sub {
	case "templates":
		if len(args) != 1 {
			return "report templates", nil, errnorm.Usage("invalid_args", "unexpected arguments for `anx report templates`")
		}
		result := reportTemplateList()
		return "report templates", result, nil
	case "init":
		result, err := a.runReportInit(args[1:])
		return "report init", result, err
	case "preview":
		result, err := a.runReportPreview(ctx, args[1:], cfg)
		return "report preview", result, err
	case "schema":
		result, err := runReportSchema(args[1:])
		return "report schema", result, err
	case "validate":
		result, err := a.runReportValidate(args[1:])
		return "report validate", result, err
	case "publish":
		result, err := a.runReportPublish(ctx, args[1:], cfg)
		return "report publish", result, err
	default:
		return "report", nil, reportSubcommandSpec.unknownError(args[0])
	}
}

func (a *App) reportInput(path string) ([]byte, error) {
	path = strings.TrimSpace(path)
	if path == "-" {
		if a.Stdin == nil {
			return nil, errnorm.Usage("invalid_request", "stdin is not available")
		}
		content, err := a.readStdinBytes(visualreport.MaxBytes + 1)
		if err != nil {
			return nil, errnorm.Wrap(errnorm.KindLocal, "input_read_failed", "failed to read visual report from stdin", err)
		}
		return content, nil
	}
	if path == "" {
		return nil, errnorm.Usage("invalid_args", "report file is required")
	}
	content, err := a.readInputFile(path)
	if err != nil {
		return nil, errnorm.Wrap(errnorm.KindLocal, "input_read_failed", "failed to read visual report file", err)
	}
	if len(content) > visualreport.MaxBytes+1 {
		content = content[:visualreport.MaxBytes+1]
	}
	return content, nil
}

func reportValidationError(result visualreport.Result) error {
	if !result.Recognized {
		return errnorm.Usage("invalid_visual_report", "input is not a recognized anx.visual-report JSON document")
	}
	if result.Valid {
		return nil
	}
	message := "visual report validation failed"
	if len(result.Errors) > 0 {
		message += ": " + strings.Join(result.Errors, "; ")
	}
	return errnorm.WithDetails(errnorm.Usage("invalid_visual_report", message), map[string]any{"errors": result.Errors})
}

func (a *App) runReportValidate(args []string) (*commandResult, error) {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") && args[0] != "-" {
		return nil, errnorm.Usage("invalid_args", "usage: anx report validate <file|->")
	}
	content, err := a.reportInput(args[0])
	if err != nil {
		return nil, err
	}
	result := visualreport.Validate(content)
	if err := reportValidationError(result); err != nil {
		return nil, err
	}
	report, _ := result.Report.(map[string]any)
	return &commandResult{Warnings: reportContentWarning(content), Text: fmt.Sprintf("Visual report is valid (%d panels).", len(asSlice(report["panels"]))), Data: map[string]any{"recognized": true, "valid": true, "errors": []string{}, "panel_count": len(asSlice(report["panels"]))}}, nil
}

func visualReportContentError(content any) error {
	if content == nil {
		return nil
	}
	bytes, ok := visualReportContentBytes(content)
	if !ok {
		return nil
	}
	result := visualreport.Validate(bytes)
	if !result.Recognized || result.Valid {
		return nil
	}
	return reportValidationError(result)
}

func visualReportContentBytes(content any) ([]byte, bool) {
	switch value := content.(type) {
	case string:
		return []byte(value), true
	case []byte:
		return value, true
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, false
		}
		return encoded, true
	}
}

func reportContentWarning(content any) []output.Warning {
	if content == nil {
		return nil
	}
	var bytes []byte
	switch value := content.(type) {
	case []byte:
		bytes = value
	case string:
		bytes = []byte(value)
	default:
		var err error
		bytes, err = json.Marshal(value)
		if err != nil {
			return nil
		}
	}
	result := visualreport.Validate(bytes)
	if !result.Recognized {
		return nil
	}
	if result.Valid {
		warnings := []output.Warning{}
		for _, message := range visualreport.Warnings(bytes) {
			warnings = append(warnings, output.Warning{Code: "authored_status_panel", Message: message})
		}
		return warnings
	}
	first := result.Errors
	if len(first) > 3 {
		first = first[:3]
	}
	message := "Document content looks like an anx.visual-report but failed validation"
	if len(first) > 0 {
		message += ": " + strings.Join(first, "; ")
	}
	return []output.Warning{{Code: "invalid_visual_report", Message: message, Details: map[string]any{"errors": result.Errors}}}
}

func reportBodyContent(body map[string]any) any {
	if body == nil {
		return nil
	}
	if content, ok := body["content"]; ok {
		return content
	}
	return extractNestedMap(body, "revision")["content"]
}

type reportPublishArgs struct {
	file, topic, title, document string
	replace                      bool
}

func parseReportPublishArgs(args []string) (reportPublishArgs, error) {
	file, rest := popLeadingPositional(args)
	fs := newSilentFlagSet("report publish")
	var topic, title, doc trackedString
	var replace trackedBool
	fs.Var(&topic, "topic", "Existing topic ref or handle")
	fs.Var(&title, "title", "Document title")
	fs.Var(&doc, "doc", "Existing document ref or handle")
	fs.Var(&replace, "replace", "Allow replacing an explicitly selected non-report document")
	if err := fs.Parse(rest); err != nil {
		return reportPublishArgs{}, errnorm.Usage("invalid_flags", err.Error())
	}
	if file == "" {
		pos := fs.Args()
		if len(pos) > 0 {
			file = pos[0]
			pos = pos[1:]
		}
		if len(pos) > 0 {
			return reportPublishArgs{}, errnorm.Usage("invalid_args", "unexpected positional arguments for `anx report publish`")
		}
	}
	if file == "" || file == "-" {
		return reportPublishArgs{}, errnorm.Usage("invalid_args", "usage: anx report publish <file> --topic <ref>")
	}
	if len(fs.Args()) > 0 {
		return reportPublishArgs{}, errnorm.Usage("invalid_args", "unexpected positional arguments for `anx report publish`")
	}
	if strings.TrimSpace(topic.value) == "" {
		return reportPublishArgs{}, errnorm.Usage("invalid_request", "`--topic` is required for `anx report publish`")
	}
	if replace.set && replace.value && strings.TrimSpace(doc.value) == "" {
		return reportPublishArgs{}, errnorm.Usage("invalid_request", "`--replace` requires an explicit `--doc` ref")
	}
	return reportPublishArgs{file: file, topic: normalizeTypedRefFlag(topic.value, "topic"), title: strings.TrimSpace(title.value), document: strings.TrimSpace(doc.value), replace: replace.set && replace.value}, nil
}

func (a *App) runReportPublish(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	input, err := parseReportPublishArgs(args)
	if err != nil {
		return nil, err
	}
	content, err := a.reportInput(input.file)
	if err != nil {
		return nil, err
	}
	parsed := visualreport.Validate(content)
	if err := reportValidationError(parsed); err != nil {
		return nil, err
	}
	report, _ := parsed.Report.(map[string]any)
	docTitle := input.title
	if docTitle == "" {
		docTitle, _ = report["title"].(string)
	}
	if strings.TrimSpace(docTitle) == "" {
		return nil, errnorm.Usage("invalid_request", "visual report title is required")
	}

	docs, topicID, moreDocs, err := a.listDocumentsForReportTopic(ctx, cfg, input.topic)
	if err != nil {
		return nil, err
	}
	var target map[string]any
	var targetRead *commandResult
	if input.document != "" {
		matches := findExplicitReportDocuments(docs, input.document)
		if len(matches) == 0 && moreDocs != nil {
			// The preview was truncated and missed it: pay for the full list only now.
			if docs, err = moreDocs(); err != nil {
				return nil, err
			}
			matches = findExplicitReportDocuments(docs, input.document)
		}
		if len(matches) == 0 {
			return nil, errnorm.WithDetails(errnorm.Usage("document_not_in_topic", "the requested document was not found in the selected topic"), map[string]any{"topic": input.topic, "document": input.document})
		}
		if len(matches) > 1 {
			return nil, errnorm.WithDetails(errnorm.Usage("ambiguous_document", "the requested document ref matches more than one document in the selected topic"), map[string]any{"document": input.document})
		}
		if reportDocumentState(matches[0]) == "archived" {
			return nil, archivedReportDocumentError(matches[0])
		}
		target, targetRead, err = a.readReportTarget(ctx, cfg, matches[0])
		if err != nil {
			return nil, err
		}
		if !isVisualReportDocument(targetRead) && !input.replace {
			return nil, errnorm.WithDetails(errnorm.Usage("replace_required", "the selected document is not a visual report; pass `--replace` to replace it explicitly"), map[string]any{"document": input.document})
		}
	} else {
		var reportTargets []map[string]any
		checked := map[string]bool{}
		collect := func(docs []any) error {
			for _, candidate := range findAutomaticReportDocuments(docs, docTitle) {
				if id := reportDocumentID(candidate); checked[id] {
					continue
				} else {
					checked[id] = true
				}
				doc, read, readErr := a.readReportTarget(ctx, cfg, candidate)
				if readErr != nil {
					return readErr
				}
				if isVisualReportDocument(read) {
					target, targetRead = doc, read
					reportTargets = append(reportTargets, doc)
				}
			}
			return nil
		}
		if err := collect(docs); err != nil {
			return nil, err
		}
		if len(reportTargets) == 0 && moreDocs != nil {
			// The preview was truncated and held no matching report: search the full list.
			if docs, err = moreDocs(); err != nil {
				return nil, err
			}
			if err := collect(docs); err != nil {
				return nil, err
			}
		}
		if len(reportTargets) > 1 {
			return nil, errnorm.WithDetails(errnorm.Usage("ambiguous_report_document", "more than one visual-report document matches this title in the selected topic; pass an exact `--doc` ref"), map[string]any{"title": docTitle})
		}
	}
	if input.title == "" && input.document != "" && target != nil {
		docTitle = strings.TrimSpace(anyString(target["title"]))
		if docTitle == "" {
			docTitle, _ = report["title"].(string)
		}
	}

	contentText := string(content)
	actionName := "created"
	var targetID string
	var revisionID string
	if target == nil {
		body := docsCreateBodyFromFlags(docTitle, "", input.topic, "", nil)
		body["content_type"] = "text"
		body["content"] = contentText
		body["request_key"] = reportCreateRequestKeyForPublish(topicID, docTitle, docs)
		if err := finalizeOptionalMutationBodyActorID(body, cfg); err != nil {
			return nil, err
		}
		if err := validateDocsCreateBody(body, "report publish"); err != nil {
			return nil, err
		}
		created, callErr := a.invokeTypedJSON(ctx, cfg, "report publish", "docs.create", nil, nil, body)
		if callErr != nil {
			return nil, reportCreateConflictError(callErr, docTitle, findAutomaticReportDocuments(docs, docTitle))
		}
		response := commandResultBody(created)
		doc := extractNestedMap(response, "document")
		targetID = reportDocumentID(doc)
		target = doc
		revisionID = reportResponseRevisionID(response)
		if targetID == "" {
			return nil, errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "publish_readback_failed", "document creation returned no document reference", nil), map[string]any{"response": response})
		}
		if revisionID == "" {
			return nil, errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "publish_readback_failed", "document creation returned no revision id", nil), map[string]any{"response": response})
		}
	} else {
		actionName = "revised"
		targetID = reportDocumentID(target)
		if targetID == "" {
			return nil, errnorm.Usage("invalid_request", "could not resolve the published document ref")
		}
		body := commandResultBody(targetRead)
		base := docsHeadRevisionID(asMap(targetRead.Data))
		if base == "" {
			base = anyString(extractNestedMap(body, "revision")["revision_id"])
		}
		if base == "" {
			return nil, errnorm.Usage("invalid_request", "existing report document has no head revision")
		}
		revisionBody := map[string]any{"if_base_revision": base, "content_type": "text", "content": contentText}
		if strings.TrimSpace(input.title) != "" {
			revisionBody["title"] = input.title
		}
		preparedAny, prepErr := ensureDocsRevisionActorIdentity(revisionBody, cfg)
		if prepErr != nil {
			return nil, prepErr
		}
		prepared, prepErr := mapBody(preparedAny, "report publish")
		if prepErr != nil {
			return nil, prepErr
		}
		if prepErr = validateDocsRevisionBody(prepared, "report publish"); prepErr != nil {
			return nil, prepErr
		}
		createdRevision, callErr := a.invokeTypedJSONWithIDResolution(ctx, cfg, "report publish", "docs.revisions.create", "document_id", targetID, documentIDLookupSpec, nil, prepared)
		if callErr != nil {
			return nil, callErr
		}
		revisionID = reportResponseRevisionID(commandResultBody(createdRevision))
		if revisionID == "" {
			return nil, errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "publish_readback_failed", "revision creation returned no revision id", nil), map[string]any{"response": commandResultBody(createdRevision)})
		}
	}
	if targetID == "" {
		return nil, errnorm.Usage("invalid_request", "could not resolve the published document ref")
	}
	readback, err := a.getReportRevision(ctx, cfg, targetID, revisionID)
	if err != nil {
		return nil, errnorm.Wrap(errnorm.KindLocal, "publish_readback_failed", "could not read back the written report revision", err)
	}
	readRevision := extractNestedMap(commandResultBody(readback), "revision")
	if anyString(readRevision["revision_id"]) != revisionID {
		return nil, errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "publish_readback_failed", "readback returned a different revision than the one just written", nil), map[string]any{"expected_revision_id": revisionID, "actual_revision_id": anyString(readRevision["revision_id"])})
	}
	if anyString(readRevision["content_type"]) != "text" {
		return nil, errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "publish_readback_failed", "published revision is not stored as text", nil), map[string]any{"expected_content_type": "text", "actual_content_type": anyString(readRevision["content_type"])})
	}
	readContent, ok := readRevision["content"].(string)
	if !ok || !bytes.Equal([]byte(readContent), content) {
		return nil, errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "publish_readback_failed", "published revision content differs from the submitted bytes", nil), map[string]any{"expected_bytes": len(content), "actual_bytes": len(readContent)})
	}
	verified := visualreport.Validate([]byte(readContent))
	if err := reportValidationError(verified); err != nil {
		return nil, errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "publish_readback_invalid", "published document readback failed visual report validation", err), map[string]any{"doc_ref": targetID, "errors": verified.Errors})
	}
	responseDoc := target
	ref := firstNonEmpty(anyString(responseDoc["ref"]), anyString(responseDoc["handle"]), anyString(responseDoc["id"]), targetID)
	result := &commandResult{Data: map[string]any{"doc_ref": ref, "title": docTitle, "action": actionName, "panel_count": len(asSlice(report["panels"])), "validated": true, "content_type": "text"}}
	if webURL, err := resourceURL(cfg, resourceLocator{Kind: "document", ID: reportDocumentRouteID(responseDoc, ref)}); err == nil && webURL != "" {
		result.Data.(map[string]any)["web_url"] = webURL
	}
	result.Text = fmt.Sprintf("Visual report %s and validated. Document: %s.", actionName, ref)
	if webURL := anyString(result.Data.(map[string]any)["web_url"]); webURL != "" {
		result.Text += " URL: " + webURL
	}
	return result, nil
}

// listDocumentsForReportTopic returns the topic workspace's document preview.
// When that preview is truncated it also returns moreDocs, which lists every
// document (one O(workspace) docs.list) and adds those whose refs name the
// topic. Callers run it only after the preview misses, so the common publish
// stays one bounded read.
func (a *App) listDocumentsForReportTopic(ctx context.Context, cfg config.Resolved, topic string) ([]any, string, func() ([]any, error), error) {
	topicID := strings.TrimPrefix(strings.TrimSpace(topic), "topic:")
	if topicID == "" {
		return nil, "", nil, errnorm.Usage("invalid_request", "`--topic` must name an existing topic")
	}
	workspaceResult, err := a.invokeTypedJSONWithIDResolution(ctx, cfg, "report publish", "topics.workspace", "topic_id", topicID, topicIDLookupSpec, nil, nil)
	if err != nil {
		return nil, "", nil, err
	}
	workspace := commandResultBody(workspaceResult)
	topicData := asMap(workspace["topic"])
	topicID = firstNonEmpty(anyString(topicData["id"]), topicID)
	docs := asSlice(workspace["documents"])
	if !asBool(workspace["resources_truncated"]) {
		return docs, topicID, nil, nil
	}
	// The topic workspace is a bounded preview: on a busy topic its ref edges
	// (events included) crowd out documents, so list documents directly and keep
	// the ones whose refs name this topic.
	more := func() ([]any, error) {
		query := []queryParam{}
		addMultiQuery(&query, "state", []string{"active", "archived"})
		listed, err := a.invokeTypedJSON(ctx, cfg, "report publish", "docs.list", nil, query, nil)
		if err != nil {
			return nil, err
		}
		topicRefs := map[string]bool{}
		for _, value := range []string{topicID, anyString(topicData["handle"]), strings.TrimPrefix(anyString(topicData["ref"]), "topic:"), strings.TrimPrefix(strings.TrimSpace(topic), "topic:")} {
			if value = strings.TrimSpace(value); value != "" {
				topicRefs["topic:"+value] = true
			}
		}
		seen := map[string]bool{}
		for _, raw := range docs {
			seen[reportDocumentID(asMap(raw))] = true
		}
		for _, raw := range asSlice(commandResultBody(listed)["documents"]) {
			doc := asMap(raw)
			if seen[reportDocumentID(doc)] {
				continue
			}
			for _, ref := range asSlice(doc["refs"]) {
				if topicRefs[strings.TrimSpace(anyString(ref))] {
					docs = append(docs, doc)
					seen[reportDocumentID(doc)] = true
					break
				}
			}
		}
		return docs, nil
	}
	return docs, topicID, more, nil
}

func findExplicitReportDocuments(docs []any, key string) []map[string]any {
	key = strings.TrimSpace(key)
	wanted := map[string]struct{}{key: {}}
	if bare := strings.TrimPrefix(strings.TrimPrefix(key, "document:"), "doc:"); !strings.Contains(bare, ":") {
		// A handle, ref or id names the same document with or without its prefix.
		for _, form := range []string{bare, "doc:" + bare, "document:" + bare} {
			wanted[form] = struct{}{}
		}
	}
	var matches []map[string]any
	seen := map[string]bool{}
	for _, raw := range docs {
		doc, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		identity := firstNonEmpty(anyString(doc["id"]), anyString(doc["ref"]), anyString(doc["handle"]))
		if seen[identity] {
			continue
		}
		for _, field := range []string{"id", "handle", "ref", "slug"} {
			if _, ok := wanted[anyString(doc[field])]; ok && anyString(doc[field]) != "" {
				matches = append(matches, doc)
				seen[identity] = true
				break
			}
		}
	}
	return matches
}

func findAutomaticReportDocuments(docs []any, title string) []map[string]any {
	wanted := reportMatchKey(title)
	var matches []map[string]any
	for _, raw := range docs {
		doc, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if reportDocumentState(doc) != "active" {
			continue
		}
		if (strings.TrimSpace(anyString(doc["title"])) != "" && reportMatchKey(anyString(doc["title"])) == wanted) ||
			(strings.TrimSpace(anyString(doc["slug"])) != "" && reportMatchKey(anyString(doc["slug"])) == wanted) {
			matches = append(matches, doc)
		}
	}
	return matches
}

func reportMatchKey(value string) string {
	if key := reportSlug(value); key != "" {
		return key
	}
	return strings.ToLower(strings.TrimSpace(value))
}

func reportCreateRequestKey(topicID, title string) string {
	return reportCreateRequestKeyForMaterial(strings.TrimSpace(topicID) + "\x00" + reportMatchKey(title))
}

func reportCreateRequestKeyForPublish(topicID, title string, docs []any) string {
	archivedRefs := make([]string, 0)
	wanted := reportMatchKey(title)
	for _, raw := range docs {
		doc, ok := raw.(map[string]any)
		if !ok || reportDocumentState(doc) != "archived" {
			continue
		}
		if !((strings.TrimSpace(anyString(doc["title"])) != "" && reportMatchKey(anyString(doc["title"])) == wanted) ||
			(strings.TrimSpace(anyString(doc["slug"])) != "" && reportMatchKey(anyString(doc["slug"])) == wanted)) {
			continue
		}
		if ref := reportDocumentRef(doc); ref != "" {
			archivedRefs = append(archivedRefs, ref)
		}
	}
	if len(archivedRefs) == 0 {
		return reportCreateRequestKey(topicID, title)
	}
	sort.Strings(archivedRefs)
	uniqueRefs := archivedRefs[:0]
	for _, ref := range archivedRefs {
		if len(uniqueRefs) == 0 || uniqueRefs[len(uniqueRefs)-1] != ref {
			uniqueRefs = append(uniqueRefs, ref)
		}
	}
	return reportCreateRequestKeyForMaterial(strings.TrimSpace(topicID) + "\x00" + reportMatchKey(title) + "\x00archived\x00" + strings.Join(uniqueRefs, "\x00"))
}

func reportCreateRequestKeyForMaterial(material string) string {
	digest := sha256.Sum256([]byte(material))
	return "visual-report-" + hex.EncodeToString(digest[:])
}

func reportDocumentState(doc map[string]any) string {
	return strings.ToLower(strings.TrimSpace(anyString(doc["state"])))
}

func reportDocumentRef(doc map[string]any) string {
	return firstNonEmpty(anyString(doc["ref"]), anyString(doc["handle"]), anyString(doc["id"]))
}

func archivedReportDocumentError(doc map[string]any) *errnorm.Error {
	ref := reportDocumentRef(doc)
	command := "anx docs unarchive " + ref
	err := errnorm.WithDetails(errnorm.Usage(
		"archived_report_document",
		fmt.Sprintf("the selected document %s is archived; unarchive it explicitly first with `%s`, then rerun report publish", ref, command),
	), map[string]any{"document_ref": ref})
	err.Hint = fmt.Sprintf("Unarchive the document explicitly with `%s`, then rerun report publish.", command)
	return err
}

// reportCreateConflictError explains a docs.create conflict: a document with the
// derived identity exists but is not a visual report this publish may revise.
func reportCreateConflictError(err error, title string, sameTitle []map[string]any) error {
	var remote *errnorm.Error
	if !errors.As(err, &remote) || remote.Code != "conflict" {
		return err
	}
	ref := "<document-ref>"
	if len(sameTitle) == 1 {
		ref = reportDocumentRef(sameTitle[0])
	}
	command := "--doc " + ref + " --replace"
	wrapped := errnorm.WithDetails(errnorm.Usage("report_document_conflict", fmt.Sprintf("a document for %q already exists and is not a visual report this publish can revise; to overwrite it, rerun with `%s`", title, command)), map[string]any{"title": title, "cause": remote.Message})
	wrapped.Hint = fmt.Sprintf("Rerun report publish with `%s` to replace that document explicitly, or pass a different `--title`.", command)
	return wrapped
}

func reportResponseRevisionID(body map[string]any) string {
	return firstNonEmpty(anyString(extractNestedMap(body, "revision")["revision_id"]), anyString(body["revision_id"]))
}

func (a *App) readReportTarget(ctx context.Context, cfg config.Resolved, listed map[string]any) (map[string]any, *commandResult, error) {
	id := reportDocumentID(listed)
	if id == "" {
		return nil, nil, errnorm.Usage("invalid_response", "topic document list returned a document without an id")
	}
	result, err := a.getReportDocument(ctx, cfg, id)
	if err != nil {
		return nil, nil, err
	}
	doc := extractNestedMap(commandResultBody(result), "document")
	if len(doc) == 0 {
		doc = listed
	}
	return doc, result, nil
}

func isVisualReportDocument(read *commandResult) bool {
	if read == nil {
		return false
	}
	content, err := reportBytes(reportBodyContent(commandResultBody(read)))
	if err != nil {
		return false
	}
	return visualreport.Validate(content).Recognized
}

var nonSlug = regexp.MustCompile(`[^\pL\pN]+`)

func reportSlug(value string) string {
	value = strings.TrimSpace(value)
	for _, prefix := range []string{"document:", "doc:"} {
		value = strings.TrimPrefix(value, prefix)
	}
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.Trim(nonSlug.ReplaceAllString(value, "-"), "-")
}
func reportDocumentID(doc map[string]any) string {
	return firstNonEmpty(anyString(doc["id"]), anyString(doc["handle"]), anyString(doc["ref"]))
}
func reportDocumentRouteID(doc map[string]any, fallback string) string {
	return firstNonEmpty(anyString(doc["handle"]), anyString(doc["ref"]), anyString(doc["id"]), fallback)
}
func reportBytes(value any) ([]byte, error) {
	switch x := value.(type) {
	case string:
		return []byte(x), nil
	default:
		return json.Marshal(value)
	}
}
func (a *App) getReportDocument(ctx context.Context, cfg config.Resolved, ref string) (*commandResult, error) {
	return a.invokeTypedJSONWithIDResolution(ctx, cfg, "report publish", "docs.get", "document_id", ref, documentIDLookupSpec, nil, nil)
}

func (a *App) getReportRevision(ctx context.Context, cfg config.Resolved, documentID, revisionID string) (*commandResult, error) {
	return a.invokeDocsRevisionGetWithIDResolution(ctx, cfg, documentID, revisionID)
}
