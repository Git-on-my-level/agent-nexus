package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/output"
)

type rulingIndex struct {
	SchemaVersion int                `json:"schema_version"`
	GeneratedFrom []string           `json:"generated_from"`
	Rulings       []rulingIndexEntry `json:"rulings"`
}

type rulingIndexEntry struct {
	ID           string           `json:"id"`
	Aliases      []string         `json:"aliases"`
	Status       string           `json:"status"`
	SupersededBy string           `json:"superseded_by"`
	Supersedes   []string         `json:"supersedes"`
	Title        string           `json:"title"`
	Date         string           `json:"date"`
	Source       string           `json:"source"`
	Origin       string           `json:"origin"`
	Scope        string           `json:"scope,omitempty"`
	Topic        string           `json:"topic,omitempty"`
	Body         string           `json:"body,omitempty"`
	Quote        string           `json:"source_quote,omitempty"`
	Relations    []rulingRelation `json:"relations,omitempty"`
}

const defaultRulingImportMax = 1000

// An import reaches Decide as one ask, never one card per ruling.
const rulingImportDecisionRequired = "--decision event:<ask-id> is required: run --dry-run, file its confirm_ask as one anx ask with proposals Confirm all and Hold, and rerun with --decision once the human answers"

func rulingImportV1Warning() output.Warning {
	return output.Warning{
		Code:    "rulings_import_v1_defaults",
		Message: "schema_version 1 defaults scope to account, topic to import-<id>, and body and source_quote to the title. It reads relationships from supersedes",
		Details: map[string]any{"fields": []string{"scope", "topic", "body", "source_quote"}},
	}
}

func decodeRulingIndex(raw []byte, maxEntries int) (rulingIndex, error) {
	var index rulingIndex
	if err := json.Unmarshal(raw, &index); err != nil {
		return rulingIndex{}, err
	}
	if index.SchemaVersion != 1 && index.SchemaVersion != 2 {
		return rulingIndex{}, fmt.Errorf("expected a generated schema_version 1 or 2 rulings index")
	}
	if len(index.GeneratedFrom) == 0 || index.Rulings == nil {
		return rulingIndex{}, fmt.Errorf("index requires a non-empty generated_from array and a rulings array")
	}
	if len(index.Rulings) > maxEntries {
		return rulingIndex{}, fmt.Errorf("index has %d entries, exceeding --max-entries %d", len(index.Rulings), maxEntries)
	}
	names := map[string]bool{}
	ids := map[string]bool{}
	for _, r := range index.Rulings {
		date, err := time.Parse(time.DateOnly, r.Date)
		switch {
		case !validRulingDateID(r.ID) || err != nil || r.ID[2:10] != date.Format("20060102"):
			return rulingIndex{}, fmt.Errorf("invalid id or date for ruling %q", r.ID)
		case r.Aliases == nil:
			return rulingIndex{}, fmt.Errorf("ruling %s requires an aliases array", r.ID)
		case strings.TrimSpace(r.Source) == "" || utf8.RuneCountInString(r.Source) > 2048:
			return rulingIndex{}, fmt.Errorf("ruling %s requires a source of up to 2048 characters", r.ID)
		}
		switch r.Status {
		case "active", "superseded", "revoked", "spent", "historical":
		default:
			return rulingIndex{}, fmt.Errorf("invalid status for %s", r.ID)
		}
		if index.SchemaVersion == 1 && (r.Supersedes == nil || len(r.Supersedes) > 200) {
			return rulingIndex{}, fmt.Errorf("invalid supersedes field for %s", r.ID)
		}
		switch r.Origin {
		case "rulings-file", "register", "wave3", "hostctl":
		default:
			return rulingIndex{}, fmt.Errorf("invalid origin for %s", r.ID)
		}
		if err := validateRulingAliases(r.Aliases); err != nil {
			return rulingIndex{}, err
		}
		if index.SchemaVersion == 1 {
			for _, name := range append([]string{r.ID}, r.Aliases...) {
				if names[name] {
					return rulingIndex{}, fmt.Errorf("duplicate ruling ID or alias %q", name)
				}
				names[name] = true
			}
			ids[r.ID] = true
		}
	}
	for _, r := range index.Rulings {
		if r.SupersededBy != "" && (r.Status != "superseded" || r.SupersededBy == r.ID || !validRulingDateID(r.SupersededBy) || (index.SchemaVersion == 1 && !ids[r.SupersededBy])) {
			return rulingIndex{}, fmt.Errorf("invalid superseder for %s", r.ID)
		}
		if index.SchemaVersion == 2 {
			continue
		}
		seen := map[string]bool{r.ID: true}
		for _, target := range r.Supersedes {
			if seen[target] || !ids[target] {
				return rulingIndex{}, fmt.Errorf("invalid supersession from %s to %s", r.ID, target)
			}
			seen[target] = true
		}
	}
	sort.SliceStable(index.Rulings, func(i, j int) bool { return index.Rulings[i].ID < index.Rulings[j].ID })
	return index, nil
}

type rulingImportRow struct {
	proposal  rulingProposal
	workspace string
}

// importRows returns the active rows to import and the IDs of retired rows.
// A spent, superseded, revoked or historical ruling needs no decision, so it
// never becomes a proposal; relations that point only at it are dropped.
func (index rulingIndex) importRows() ([]rulingImportRow, []string, error) {
	retired := map[string]bool{}
	var skipped []string
	for _, r := range index.Rulings {
		if r.Status != "active" {
			retired[r.ID] = true
			skipped = append(skipped, r.ID)
		}
	}
	rows := make([]rulingImportRow, 0, len(index.Rulings)-len(skipped))
	for _, r := range index.Rulings {
		if retired[r.ID] {
			continue
		}
		r.Supersedes = slices.DeleteFunc(slices.Clone(r.Supersedes), func(id string) bool { return retired[id] })
		r.Relations = slices.DeleteFunc(slices.Clone(r.Relations), func(rel rulingRelation) bool { return retired[rel.ID] })
		row, err := r.importRow(index.SchemaVersion)
		if err != nil {
			return nil, nil, fmt.Errorf("ruling %s: %w", r.ID, err)
		}
		rows = append(rows, row)
	}
	return rows, skipped, nil
}

// rulingContentDigest mirrors core's OperatingRuling.ContentDigest for an
// imported proposal (no matcher), so one ask can list every digest before
// any proposal exists. Core checks the digest again on confirm.
func rulingContentDigest(p rulingProposal) string {
	aliases := p.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	relations := p.Relations
	if relations == nil {
		relations = []rulingRelation{}
	}
	raw, _ := json.Marshal([]any{p.Scope, p.Topic, p.Title, p.Body, p.Quote, p.Source, aliases, relations, p.StatusHint, p.SupersededByHint})
	sum := sha256.Sum256(raw)
	return p.ID + "@" + hex.EncodeToString(sum[:8])
}

// rulingImportAsk is the one confirmation ask that covers a whole import.
func rulingImportAsk(rows []rulingImportRow) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Confirm %d imported operating ruling(s)? Each line is a ruling's content digest and title; answer Confirm all or Hold.\n", len(rows))
	for _, row := range rows {
		fmt.Fprintf(&b, "- %s %s\n", rulingContentDigest(row.proposal), row.proposal.Title)
	}
	return b.String()
}

func (r rulingIndexEntry) importRow(version int) (rulingImportRow, error) {
	req := rulingProposal{
		ID: r.ID, Aliases: r.Aliases, Title: r.Title, Source: r.Source,
		StatusHint: r.Status, SupersededByHint: r.SupersededBy,
		Scope: r.Scope, Topic: r.Topic, Body: r.Body, Quote: r.Quote, Relations: r.Relations,
	}
	var workspace string
	if version == 1 {
		req.Scope, req.Topic, req.Body, req.Quote = "account", "import-"+strings.ToLower(r.ID), r.Title, r.Title
		req.Relations = nil
		for _, target := range r.Supersedes {
			req.Relations = append(req.Relations, rulingRelation{Kind: "supersedes", ID: target})
		}
	} else if name, ok := strings.CutPrefix(req.Scope, "workspace:"); ok && name != "" {
		workspace, req.Scope = name, "workspace"
	} else if req.Scope != "account" {
		return rulingImportRow{}, fmt.Errorf("scope must be account or workspace:<name>")
	}
	if !rulingTopicPattern.MatchString(req.Topic) {
		return rulingImportRow{}, fmt.Errorf("topic must be a slug of up to 64 lowercase letters, digits and hyphens")
	}
	if err := req.validateContent(); err != nil {
		return rulingImportRow{}, err
	}
	if err := validateRulingRelations(req.ID, req.Relations); err != nil {
		return rulingImportRow{}, err
	}
	supersedes := map[string]bool{}
	for _, rel := range req.Relations {
		if rel.Kind != "supersedes" {
			continue
		}
		supersedes[rel.ID] = true
	}
	for _, target := range r.Supersedes {
		if !supersedes[target] {
			return rulingImportRow{}, fmt.Errorf("supersedes target %s requires a matching supersedes relation in schema_version 2", target)
		}
	}
	return rulingImportRow{proposal: req, workspace: workspace}, nil
}

func validateRulingImportNames(rows []rulingImportRow) error {
	local := map[string]map[string]bool{}
	accountScopeByName := map[string]bool{}
	for _, row := range rows {
		if local[row.workspace] == nil {
			local[row.workspace] = map[string]bool{}
		}
		isAccount := row.proposal.Scope == "account"
		for _, name := range append([]string{row.proposal.ID}, row.proposal.Aliases...) {
			wasAccount, seen := accountScopeByName[name]
			if local[row.workspace][name] || wasAccount || (isAccount && seen) {
				return fmt.Errorf("duplicate ruling ID or alias %q for %s", name, row.workspace)
			}
			local[row.workspace][name] = true
			accountScopeByName[name] = isAccount
		}
	}
	return nil
}

func validateV2RulingImportProjections(rows []rulingImportRow, projections []rulingProjection, selected string) error {
	workspaceIDs := map[string]map[string]bool{}
	legacy := map[string]bool{}
	foreignNames := map[string]string{}
	for _, projection := range projections {
		base := projection.BaseURL
		ids := map[string]bool{}
		workspaceIDs[base] = ids
		legacy[base] = projection.Revision == rulingRevisionLegacy
		for _, ruling := range projection.Rulings {
			id := anyString(ruling["ruling_id"])
			if id != "" {
				ids[id] = true
			}
			if base != selected {
				name := firstNonEmpty(id, strings.TrimPrefix(anyString(ruling["ref"]), "ruling:"), anyString(ruling["id"]))
				for _, alias := range rulingNames(ruling, name) {
					foreignNames[alias] = base
				}
			}
		}
	}
	for _, row := range rows {
		ids := workspaceIDs[row.workspace]
		if ids == nil || legacy[row.workspace] {
			return errnorm.Usage("rulings_index_unavailable", fmt.Sprintf("ruling %s targets %s, which does not serve an operating ruling projection", row.proposal.ID, row.workspace))
		}
		ids[row.proposal.ID] = true
	}
	for _, row := range rows {
		req := row.proposal
		ids := workspaceIDs[row.workspace]
		for _, rel := range req.Relations {
			if !ids[rel.ID] {
				return errnorm.Usage("invalid_rulings_index", fmt.Sprintf("ruling %s has %s target %s missing from destination %s", req.ID, rel.Kind, rel.ID, row.workspace))
			}
		}
		if req.SupersededByHint != "" && !ids[req.SupersededByHint] {
			return errnorm.Usage("invalid_rulings_index", fmt.Sprintf("ruling %s has superseded_by target %s missing from destination %s", req.ID, req.SupersededByHint, row.workspace))
		}
		if req.Scope == "account" {
			for _, name := range append([]string{req.ID}, req.Aliases...) {
				if base := foreignNames[name]; base != "" {
					return errnorm.New(errnorm.KindRemote, "conflict", "ruling name "+name+" is already pinned in "+base)
				}
			}
		}
	}
	return nil
}

func distinctRulingImportWarnings(warnings []output.Warning) []output.Warning {
	type warningKey struct{ code, message string }
	seen := map[warningKey]bool{}
	distinct := warnings[:0]
	for _, warning := range warnings {
		key := warningKey{warning.Code, warning.Message}
		if !seen[key] {
			distinct = append(distinct, warning)
			seen[key] = true
		}
	}
	return distinct
}

func (a *App) importRulings(ctx context.Context, cfg config.Resolved, path string, maxEntries int, dryRun bool, decision string) (*commandResult, error) {
	raw, err := a.readRulingInput(path, rulingProjectionSize)
	if err != nil {
		return nil, err
	}
	index, err := decodeRulingIndex(raw, maxEntries)
	if err != nil {
		return nil, errnorm.Usage("invalid_rulings_index", err.Error())
	}
	rows, skipped, err := index.importRows()
	if err != nil {
		return nil, errnorm.Usage("invalid_rulings_index", err.Error())
	}
	workspaces, err := a.resolveRulingWorkspaces(cfg)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		base := workspaces.selected
		if row.workspace != "" {
			base = workspaces.aliases[row.workspace]
			if base == "" {
				return nil, errnorm.Usage("workspace_unknown", fmt.Sprintf("ruling %s targets unknown or unenrolled workspace %q; run anx config workspaces", row.proposal.ID, row.workspace))
			}
		}
		rows[i].workspace = base
	}
	if index.SchemaVersion == 2 {
		if err := validateRulingImportNames(rows); err != nil {
			return nil, errnorm.Usage("invalid_rulings_index", err.Error())
		}
	}
	var warnings []output.Warning
	if index.SchemaVersion == 1 {
		warnings = append(warnings, rulingImportV1Warning())
	}
	if dryRun {
		ctx = context.WithValue(ctx, skipReadCacheWritesKey{}, true)
	}
	projections, projectionWarnings, err := a.readRulingProjections(ctx, workspaces, true, true)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, projectionWarnings...)
	if index.SchemaVersion == 2 {
		if err := validateV2RulingImportProjections(rows, projections, workspaces.selected); err != nil {
			return nil, err
		}
	}
	snapshots := map[string]rulingCollection{}
	for _, row := range rows {
		snapshot, ok := snapshots[row.workspace]
		if !ok {
			snapshot, err = indexRulingProjections(projections, row.workspace)
			if err != nil {
				return nil, err
			}
			snapshots[row.workspace] = snapshot
			warnings = append(warnings, snapshot.warnings...)
		}
		if err := checkRulingWriteNames(snapshot, row.proposal, row.workspace); err != nil {
			return nil, err
		}
	}
	warnings = distinctRulingImportWarnings(warnings)
	if dryRun {
		return previewRulingImport(rows, skipped, warnings), nil
	}
	if len(rows) == 0 {
		return &commandResult{Data: map[string]any{"rulings": []any{}, "submitted": 0, "skipped": skipped}, Warnings: warnings}, nil
	}
	// One answered ask lives in one workspace, and core reads it there.
	base := rows[0].workspace
	for _, row := range rows {
		if row.workspace != base {
			return nil, errnorm.Usage("rulings_import_multiple_workspaces", "one confirmation ask covers one workspace: split the index so each import targets a single workspace")
		}
	}
	cfgBase := workspaces.configs[base]
	revision, existing := "", map[string]bool{}
	for _, projection := range projections {
		if projection.BaseURL == base {
			revision = projection.Revision
			for _, ruling := range projection.Rulings {
				existing[anyString(ruling["ruling_id"])] = true
			}
		}
	}
	// Propose the rows not yet in the workspace, then confirm every row on the
	// one answered ask; core checks each digest. A row an earlier run already
	// proposed or confirmed is only confirmed. The request key is scoped to the
	// projection revision, so a row withdrawn by a failed run is proposed anew.
	ids, proposed := []string{}, []string{}
	for _, row := range rows {
		ids = append(ids, row.proposal.ID)
		if existing[row.proposal.ID] {
			continue
		}
		if _, err := a.sendRulingProposal(ctx, cfgBase, "rulings import", row.proposal, revision); err != nil {
			return nil, a.rollbackImport(ctx, cfgBase, revision, rows, proposed, nil, "import "+row.proposal.ID, err)
		}
		proposed = append(proposed, row.proposal.ID)
	}
	result, _, err := a.confirmRulingIDs(ctx, cfgBase, ids, decision)
	if err != nil {
		context := fmt.Sprintf("confirm imported rulings after %d confirmation(s) (the ask must list every content digest from --dry-run and be answered Confirm all)", len(result))
		return nil, a.rollbackImport(ctx, cfgBase, revision, rows, proposed, result, context, err)
	}
	return &commandResult{Data: map[string]any{"rulings": result, "submitted": len(result), "skipped": skipped}, Warnings: warnings}, nil
}

// rollbackImport withdraws this run's proposals that were not confirmed, so
// none is left as its own Decide card. It withdraws them together first, as
// related proposals must be; if that batch is refused (for example an active
// ruling refers to one of them, or a confirmation committed but its response
// was lost), it retries each group of related proposals and names any it
// could not withdraw.
func (a *App) rollbackImport(ctx context.Context, cfg config.Resolved, revision string, rows []rulingImportRow, proposed []string, confirmed []map[string]any, context string, cause error) error {
	done := map[string]bool{}
	for _, ruling := range confirmed {
		done[anyString(ruling["ruling_id"])] = true
	}
	pending := slices.DeleteFunc(slices.Clone(proposed), func(id string) bool { return done[id] })
	withdraw := func(ids []string) bool {
		key := fmt.Sprintf("withdraw:%x", sha256.Sum256([]byte("import\x00"+strings.Join(ids, ",")+"\x00"+revision)))
		body := map[string]any{"ruling_ids": ids, "idempotency_key": key, "reason": "rulings import was not confirmed"}
		_, err := a.invokeRawJSON(ctx, cfg, "rulings import", http.MethodPost, "/rulings/withdraw", body)
		return err == nil
	}
	withdrawn, kept := 0, []string{}
	groups := [][]string{pending}
	if len(pending) > 0 && !withdraw(pending) {
		groups = relatedRulingGroups(rows, pending)
		if len(groups) == 1 {
			kept, groups = pending, nil
		}
		for _, group := range groups {
			if withdraw(group) {
				withdrawn += len(group)
			} else {
				kept = append(kept, group...)
			}
		}
	} else {
		withdrawn = len(pending)
	}
	context += fmt.Sprintf("; withdrew %d of this run's proposal(s)", withdrawn)
	if len(kept) > 0 {
		context += "; could not withdraw " + strings.Join(kept, ", ") + " (check with anx rulings show, withdraw with anx rulings withdraw)"
	}
	return rulingImportFailure(context, cause)
}

// relatedRulingGroups splits ids into groups connected by the import rows'
// relations, in the order the ids are given.
func relatedRulingGroups(rows []rulingImportRow, ids []string) [][]string {
	parent := map[string]string{}
	for _, id := range ids {
		parent[id] = id
	}
	var find func(string) string
	find = func(id string) string {
		if parent[id] != id {
			parent[id] = find(parent[id])
		}
		return parent[id]
	}
	for _, row := range rows {
		for _, rel := range row.proposal.Relations {
			if _, ok := parent[row.proposal.ID]; ok {
				if _, ok := parent[rel.ID]; ok {
					parent[find(row.proposal.ID)] = find(rel.ID)
				}
			}
		}
	}
	index := map[string]int{}
	var groups [][]string
	for _, id := range ids {
		root := find(id)
		i, ok := index[root]
		if !ok {
			i = len(groups)
			index[root] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], id)
	}
	return groups
}

// rulingImportFailure keeps the server's error code and adds what the import
// already did, so a rerun is an informed retry.
func rulingImportFailure(context string, err error) error {
	var typed *errnorm.Error
	if errors.As(err, &typed) {
		typed.Message = context + ": " + firstNonEmpty(typed.Message, typed.Error())
		return typed
	}
	return fmt.Errorf("%s: %w", context, err)
}

func previewRulingImport(rows []rulingImportRow, skipped []string, warnings []output.Warning) *commandResult {
	type target struct {
		WorkspaceURL string           `json:"workspace_url"`
		Count        int              `json:"count"`
		Rows         []rulingProposal `json:"rows"`
		Digests      []string         `json:"content_digests"`
		ConfirmAsk   string           `json:"confirm_ask"`
	}
	byWorkspace := map[string][]rulingImportRow{}
	positions := map[string]int{}
	targets := []target{}
	for _, row := range rows {
		i, ok := positions[row.workspace]
		if !ok {
			i = len(targets)
			positions[row.workspace] = i
			targets = append(targets, target{WorkspaceURL: row.workspace})
		}
		group := &targets[i]
		group.Count++
		if len(group.Rows) < 3 {
			group.Rows = append(group.Rows, row.proposal)
		}
		group.Digests = append(group.Digests, rulingContentDigest(row.proposal))
		byWorkspace[row.workspace] = append(byWorkspace[row.workspace], row)
	}
	for i := range targets {
		targets[i].ConfirmAsk = rulingImportAsk(byWorkspace[targets[i].WorkspaceURL])
	}
	if skipped == nil {
		skipped = []string{}
	}
	return &commandResult{
		Data:     map[string]any{"dry_run": true, "submitted": 0, "targets": targets, "skipped": skipped},
		Warnings: warnings, SkipScheduledMaintenance: true,
	}
}
