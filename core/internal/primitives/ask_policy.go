package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-core/internal/askpolicy"
	"agent-nexus-core/internal/auth"
)

const maxAskPolicyVersions = 200

var ErrAskPolicyLimit = errors.New("ask policy version or open proposal limit reached")

type AskPolicyVersion struct {
	Version     int64           `json:"version"`
	Status      string          `json:"status"`
	Rules       askpolicy.Rules `json:"rules"`
	Notes       string          `json:"notes_md"`
	Digest      string          `json:"digest"`
	Base        int64           `json:"base_version"`
	ChangeNote  string          `json:"change_note,omitempty"`
	SourceQuote string          `json:"source_quote,omitempty"`
	Evidence    []string        `json:"evidence,omitempty"`
	Relaxes     bool            `json:"relaxes"`
	CreatedBy   string          `json:"created_by,omitempty"`
	CreatedAt   string          `json:"created_at,omitempty"`
	DecidedBy   string          `json:"decided_by,omitempty"`
	DecidedAt   string          `json:"decided_at,omitempty"`
	DecidedFor  string          `json:"decided_for,omitempty"`
	Archived    bool            `json:"archived,omitempty"`
}

func (p AskPolicyVersion) MarshalJSON() ([]byte, error) {
	type policyFields AskPolicyVersion
	if !p.Archived {
		return json.Marshal(policyFields(p))
	}
	return json.Marshal(struct {
		policyFields
		Rules *askpolicy.Rules `json:"rules,omitempty"`
	}{policyFields: policyFields(p)})
}

type AskPolicyEdit struct {
	Base       int64           `json:"base_version"`
	Rules      json.RawMessage `json:"rules"`
	Notes      string          `json:"notes_md"`
	ChangeNote string          `json:"change_note"`
}

type AskPolicyProposal struct {
	Base        int64          `json:"base_version"`
	Patch       map[string]any `json:"patch"`
	Notes       *string        `json:"notes_md,omitempty"`
	Rationale   string         `json:"rationale"`
	SourceQuote string         `json:"source_quote"`
	Evidence    []string       `json:"evidence"`
	RequestKey  string         `json:"idempotency_key"`
}

const askPolicyColumns = `version,status,rules_json,notes_md,digest,base_version,change_note,source_quote,evidence_json,relaxes,created_by,created_at,decided_by,decided_at,decided_for`

func scanAskPolicy(row interface{ Scan(...any) error }) (AskPolicyVersion, error) {
	var p AskPolicyVersion
	var rules, evidence string
	err := row.Scan(&p.Version, &p.Status, &rules, &p.Notes, &p.Digest, &p.Base, &p.ChangeNote, &p.SourceQuote, &evidence, &p.Relaxes,
		&p.CreatedBy, &p.CreatedAt, &p.DecidedBy, &p.DecidedAt, &p.DecidedFor)
	if err != nil {
		return p, err
	}
	if rules == "" {
		p.Archived = true
		return p, nil
	}
	p.Rules, err = askpolicy.Decode([]byte(rules))
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal([]byte(evidence), &p.Evidence)
}

func defaultAskPolicy() AskPolicyVersion {
	rules := askpolicy.Default()
	raw, _ := json.Marshal(rules)
	return AskPolicyVersion{Status: "active", Rules: rules, Digest: askpolicy.Digest(raw, "")}
}

type askPolicySnapshot struct {
	revision int64
	policy   AskPolicyVersion
}

// activeAskPolicy consumes the revision and a cache-miss row in one indexed
// statement. Readers and transactional filings observe the same snapshot.
func (s *Store) activeAskPolicy(ctx context.Context, q queryRower) (AskPolicyVersion, error) {
	return s.readCachedAskPolicy(ctx, q, "", nil)
}

type askFilingLookup struct{ requester, titleKey, topic, subject, cutoff string }
type askFilingSignals struct {
	skipped  bool
	matchers []matchedAskRuling
}

func (s *Store) readAskPolicySnapshot(ctx context.Context, q queryRower, filing *askFilingLookup) (AskPolicyVersion, askFilingSignals, error) {
	var signals askFilingSignals
	var matcherJSON string
	fields := `, (EXISTS(SELECT 1 FROM ask_skip_signals WHERE requester=? AND title_key=? AND title_key<>'' AND skipped_at>=?)
		OR EXISTS(SELECT 1 FROM ask_skip_signals WHERE topic=? AND topic<>'' AND subject_ref=? AND subject_ref<>'' AND skipped_at>=?)),
		` + scopedAskMatchersJSON
	args := []any{filing.requester, filing.titleKey, filing.cutoff, filing.topic, filing.subject, filing.cutoff}
	p, err := s.readCachedAskPolicy(ctx, q, fields, args, &signals.skipped, &matcherJSON)
	if err != nil {
		return p, signals, err
	}
	signals.matchers, err = s.decodeAskMatchers(matcherJSON)
	return p, signals, err
}

// readCachedAskPolicy can fetch bounded companion projections within the same
// scoped statement. Only the active policy is shared across readers.
func (s *Store) readCachedAskPolicy(ctx context.Context, q queryRower, fields string, args []any, dest ...any) (AskPolicyVersion, error) {
	cached := s.askPolicyCache.Load()
	known := int64(-1)
	if cached != nil {
		known = cached.revision
	}
	var revision int64
	var version int64
	var rules, notes, digest, decidedAt string
	args = append(args, known)
	err := q.QueryRowContext(ctx, `SELECT r.version,COALESCE(p.version,0),COALESCE(p.rules_json,''),COALESCE(p.notes_md,''),
		COALESCE(p.digest,''),COALESCE(p.decided_at,'')`+fields+` FROM ask_policy_revision r
		LEFT JOIN ask_policy p ON r.version<>? AND p.status='active' WHERE r.singleton=1`, args...).
		Scan(append([]any{&revision, &version, &rules, &notes, &digest, &decidedAt}, dest...)...)
	if err != nil {
		return AskPolicyVersion{}, err
	}
	if revision == known {
		return cached.policy, nil
	}
	p := defaultAskPolicy()
	if version != 0 {
		p.Rules, err = askpolicy.Decode([]byte(rules))
		if err != nil {
			return p, err
		}
		p.Version, p.Notes, p.Digest, p.DecidedAt = version, notes, digest, decidedAt
	}
	s.askPolicyCache.CompareAndSwap(cached, &askPolicySnapshot{revision: revision, policy: p})
	return p, nil
}

func (p AskPolicyVersion) brief(now time.Time, cap askpolicy.Level) map[string]any {
	notes := p.Notes
	truncated := utf8.RuneCountInString(notes) > 2000
	if truncated {
		notes = string([]rune(notes)[:2000])
	}
	return map[string]any{
		"version": p.Version, "digest": p.Digest, "rules": p.Rules, "notes_md": notes, "notes_truncated": truncated,
		"lint": map[string]any{"mode": p.Rules.Lint.Effective("", p.Rules.Lint.Mode, now, cap), "enforce_after": p.Rules.Lint.EnforceAfter},
	}
}

func (s *Store) AskPolicy(ctx context.Context, actor auth.Principal, now time.Time) (map[string]any, error) {
	active, err := scanAskPolicy(s.db.QueryRowContext(ctx, `SELECT `+askPolicyColumns+` FROM ask_policy WHERE status='active'`))
	if errors.Is(err, sql.ErrNoRows) {
		active = defaultAskPolicy()
	} else if err != nil {
		return nil, err
	}
	active = policyForReader(active, actor)
	proposed, _, err := s.listAskPolicies(ctx, actor, 0, 50, true)
	if err != nil {
		return nil, err
	}
	lint := active.Rules.Lint
	mode := lint.Effective("", lint.Mode, now, askLintEnvCap())
	enforcing := mode == askpolicy.Enforce
	for code := range lint.Rules {
		if code != "recently_skipped" && code != "duplicate_other_requester" && lint.Effective(code, lint.Mode, now, askLintEnvCap()) == askpolicy.Enforce {
			enforcing = true
		}
	}
	return map[string]any{"active": active, "proposed": proposed, "effective": map[string]any{"mode": mode, "enforce_in_effect": enforcing}}, nil
}

func policyForReader(p AskPolicyVersion, actor auth.Principal) AskPolicyVersion {
	// Approved rules and notes are workspace preferences. Proposal evidence
	// gets its own scoped read before disclosure; history only includes audit metadata.
	p.Evidence, p.SourceQuote = nil, ""
	if p.CreatedBy != actor.ActorID && actor.PrincipalKind != string(auth.PrincipalKindHuman) && p.Status != "active" {
		p.Notes, p.ChangeNote = "", ""
	}
	return p
}

func (s *Store) listAskPolicies(ctx context.Context, actor auth.Principal, before int64, limit int, pending bool) ([]AskPolicyVersion, int64, error) {
	query := `SELECT ` + askPolicyColumns + ` FROM ask_policy WHERE version<?`
	if before == 0 {
		before = 1<<63 - 1
	}
	args := []any{before}
	if pending {
		query += " AND status='proposed'"
	}
	if actor.PrincipalKind != string(auth.PrincipalKindHuman) {
		query += " AND (status IN ('active','superseded') OR created_by=?)"
		args = append(args, actor.ActorID)
	}
	args = append(args, limit+1)
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY version DESC LIMIT ?", args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	versions := make([]AskPolicyVersion, 0, limit)
	var next int64
	for rows.Next() {
		if len(versions) == limit {
			next = versions[limit-1].Version
			break
		}
		p, err := scanAskPolicy(rows)
		if err != nil {
			return nil, 0, err
		}
		versions = append(versions, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	var readable map[string]struct{}
	if pending {
		readable, err = s.readableStoredPolicyEvidence(ctx, versions)
		if err != nil {
			return nil, 0, err
		}
	}
	for i, p := range versions {
		versions[i] = policyForReader(p, actor)
		if !pending || p.Archived {
			continue
		}
		for _, ref := range p.Evidence {
			if _, ok := readable[ref]; ok {
				versions[i].Evidence = append(versions[i].Evidence, ref)
			}
		}
		// The quote may reproduce private evidence verbatim.
		if len(versions[i].Evidence) == len(p.Evidence) {
			versions[i].SourceQuote = p.SourceQuote
		}
	}
	return versions, next, nil
}

// ProposeAskPolicy stores canonical event IDs. Resolve only those IDs so an
// unrelated event with a matching handle cannot stand in for hidden evidence.
func (s *Store) readableStoredPolicyEvidence(ctx context.Context, versions []AskPolicyVersion) (map[string]struct{}, error) {
	var ids []any
	seen := map[string]struct{}{}
	for _, p := range versions {
		for _, ref := range p.Evidence {
			id, err := policyEvidenceID(ref)
			if err != nil {
				return nil, err
			}
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	// Apply lifecycle filtering to the ID seeks instead of driving the query
	// from the index that holds every live event.
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM events WHERE id IN (`+placeholders(len(ids))+`) AND +trashed_at IS NULL`, ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	readable := make(map[string]struct{}, len(ids))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		readable["event:"+id] = struct{}{}
	}
	return readable, rows.Err()
}

func (s *Store) AskPolicyHistory(ctx context.Context, actor auth.Principal, before int64, limit int) (map[string]any, error) {
	versions, next, err := s.listAskPolicies(ctx, actor, before, limit, false)
	out := map[string]any{"versions": versions}
	if next > 0 {
		out["next_before"] = next
	}
	return out, err
}

func readablePolicyEvidence(ctx context.Context, q queryRower, refs []string) ([]string, error) {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		id, err := policyEvidenceID(ref)
		if err != nil {
			return nil, err
		}
		var canonical string
		err = q.QueryRowContext(ctx, `SELECT id FROM events WHERE (id=? OR handle=?) AND trashed_at IS NULL LIMIT 1`, id, id).Scan(&canonical)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, "event:"+canonical)
	}
	return out, nil
}

func policyEvidenceID(ref string) (string, error) {
	id, ok := strings.CutPrefix(ref, "event:")
	if !ok || id == "" || len(ref) > 256 {
		return "", workInvalid("evidence must contain readable event: refs")
	}
	return id, nil
}

func (s *Store) PutAskPolicy(ctx context.Context, actor auth.Principal, edit AskPolicyEdit, now time.Time) (AskPolicyVersion, error) {
	rules, err := askpolicy.Decode(edit.Rules)
	if err != nil {
		return AskPolicyVersion{}, workInvalid(err.Error())
	}
	if err = askpolicy.ValidateNotes(edit.Notes); err != nil {
		return AskPolicyVersion{}, workInvalid(err.Error())
	}
	if utf8.RuneCountInString(edit.ChangeNote) > 500 {
		return AskPolicyVersion{}, workInvalid("change_note must have at most 500 characters")
	}
	p := AskPolicyVersion{Base: edit.Base, Status: "active", Rules: rules, Notes: edit.Notes, ChangeNote: edit.ChangeNote}
	err = s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		if err := auth.RequireHumanTx(ctx, tx, actor); err != nil {
			return err
		}
		return s.insertAskPolicyTx(ctx, tx, actor.ActorID, &p, now)
	})
	return p, err
}

func (s *Store) ProposeAskPolicy(ctx context.Context, actor auth.Principal, proposal AskPolicyProposal, now time.Time) (AskPolicyVersion, error) {
	var p AskPolicyVersion
	if proposal.Patch == nil || strings.TrimSpace(proposal.Rationale) == "" || utf8.RuneCountInString(proposal.Rationale) > 500 ||
		strings.TrimSpace(proposal.SourceQuote) == "" || utf8.RuneCountInString(proposal.SourceQuote) > 8000 || len(proposal.Evidence) < 1 || len(proposal.Evidence) > 8 {
		return p, workInvalid("provide a merge patch, rationale, source quote and one to eight readable event refs")
	}
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		if err := lockAskPolicy(ctx, tx); err != nil {
			return err
		}
		active, err := s.activeAskPolicy(ctx, tx)
		if err != nil {
			return err
		}
		if proposal.Base != active.Version {
			return ErrConflict
		}
		if !active.Rules.Learning.AgentsMayPropose && actor.PrincipalKind != string(auth.PrincipalKindHuman) {
			return auth.ErrHumanRequired
		}
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT version FROM ask_policy WHERE status='proposed' AND created_by=? LIMIT 3)`, actor.ActorID).Scan(&count); err != nil {
			return err
		}
		if count >= 3 {
			return ErrAskPolicyLimit
		}
		evidence, err := readablePolicyEvidence(ctx, tx, proposal.Evidence)
		if err != nil {
			return err
		}
		if len(evidence) != len(proposal.Evidence) {
			return ErrNotFound
		}
		rules, err := askpolicy.Merge(active.Rules, proposal.Patch)
		if err != nil {
			return workInvalid(err.Error())
		}
		notes := active.Notes
		if proposal.Notes != nil {
			notes = *proposal.Notes
		}
		if err := askpolicy.ValidateNotes(notes); err != nil {
			return workInvalid(err.Error())
		}
		p = AskPolicyVersion{Base: proposal.Base, Status: "proposed", Rules: rules, Notes: notes, ChangeNote: proposal.Rationale, SourceQuote: proposal.SourceQuote, Evidence: evidence}
		return s.insertAskPolicyTx(ctx, tx, actor.ActorID, &p, now)
	})
	return p, err
}

func lockAskPolicy(ctx context.Context, tx *accessTx) error {
	_, err := tx.ExecContext(ctx, `UPDATE ask_policy_revision SET version=version WHERE singleton=1`)
	return err
}

func (s *Store) insertAskPolicyTx(ctx context.Context, tx *accessTx, actor string, p *AskPolicyVersion, now time.Time) error {
	if err := lockAskPolicy(ctx, tx); err != nil {
		return err
	}
	active, err := s.activeAskPolicy(ctx, tx)
	if err != nil {
		return err
	}
	if p.Base != active.Version {
		return ErrConflict
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(version),0)+1 FROM ask_policy`).Scan(&p.Version); err != nil {
		return err
	}
	rules, _ := json.Marshal(p.Rules)
	evidence, _ := json.Marshal(p.Evidence)
	p.Digest, p.CreatedAt, p.CreatedBy, p.Relaxes = askpolicy.Digest(rules, p.Notes), now.UTC().Format(time.RFC3339Nano), actor, askpolicy.Relaxes(active.Rules, p.Rules)
	if p.Status == "active" {
		p.DecidedBy, p.DecidedAt = actor, p.CreatedAt
		if err := supersedeAskPolicyTx(ctx, tx, p.Version, actor, p.DecidedAt); err != nil {
			return err
		}
	}
	if err := compactAskPolicyHistory(ctx, tx); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ask_policy(`+askPolicyColumns+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.Version, p.Status, string(rules), p.Notes, p.Digest, p.Base, p.ChangeNote, p.SourceQuote, string(evidence), p.Relaxes, p.CreatedBy, p.CreatedAt, p.DecidedBy, p.DecidedAt, p.DecidedFor)
	return err
}

// Keep digests and version positions indefinitely, while limiting detailed
// history to 200 rows. The newest 50 detailed revisions are always retained.
func compactAskPolicyHistory(ctx context.Context, tx *accessTx) error {
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ask_policy WHERE rules_json<>''`).Scan(&count); err != nil {
		return err
	}
	if count < maxAskPolicyVersions {
		return nil
	}
	result, err := tx.ExecContext(ctx, `UPDATE ask_policy SET rules_json='',notes_md='',source_quote='',evidence_json='[]',decision_ref=''
		WHERE rules_json<>'' AND status IN ('superseded','rejected','withdrawn')
			AND version<(SELECT version FROM ask_policy WHERE rules_json<>'' ORDER BY version DESC LIMIT 1 OFFSET 49)`)
	if err != nil {
		return err
	}
	archived, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if int(archived) <= count-maxAskPolicyVersions {
		return ErrAskPolicyLimit
	}
	return nil
}

func supersedeAskPolicyTx(ctx context.Context, tx *accessTx, keep int64, actor, at string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE ask_policy SET status='superseded' WHERE status='active'`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE ask_policy SET status='withdrawn',decided_by=?,decided_at=? WHERE status='proposed' AND version<>?`, actor, at, keep)
	return err
}

func (s *Store) DecideAskPolicy(ctx context.Context, actor auth.Principal, version int64, confirm bool, ref string, now time.Time) (AskPolicyVersion, error) {
	var p AskPolicyVersion
	err := s.db.WriteTransaction(ctx, func(ctx context.Context, tx *accessTx) error {
		if err := lockAskPolicy(ctx, tx); err != nil {
			return err
		}
		var err error
		p, err = scanAskPolicy(tx.QueryRowContext(ctx, `SELECT `+askPolicyColumns+` FROM ask_policy WHERE version=?`, version))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		direct := ref == ""
		if direct || p.Relaxes {
			if !direct {
				return auth.ErrHumanRequired
			}
			if err := auth.RequireHumanTx(ctx, tx, actor); err != nil {
				return err
			}
		} else {
			if p.CreatedBy != actor.ActorID && actor.PrincipalKind != string(auth.PrincipalKindHuman) {
				return ErrNotFound
			}
			p.DecidedFor, err = policyDecisionHuman(ctx, tx, ref, version, confirm)
			if err != nil {
				return err
			}
		}
		wanted := "rejected"
		if confirm {
			wanted = "active"
		}
		if p.Status == wanted {
			return nil
		}
		if p.Status != "proposed" {
			return ErrConflict
		}
		if confirm {
			if err := supersedeAskPolicyTx(ctx, tx, p.Version, actor.ActorID, now.UTC().Format(time.RFC3339Nano)); err != nil {
				return err
			}
		}
		p.Status, p.DecidedBy, p.DecidedAt = wanted, actor.ActorID, now.UTC().Format(time.RFC3339Nano)
		_, err = tx.ExecContext(ctx, `UPDATE ask_policy SET status=?,decided_by=?,decided_at=?,decision_ref=?,decided_for=? WHERE version=?`,
			p.Status, p.DecidedBy, p.DecidedAt, ref, p.DecidedFor, p.Version)
		return err
	})
	return policyForReader(p, actor), err
}

func policyDecisionHuman(ctx context.Context, tx *accessTx, ref string, version int64, confirm bool) (string, error) {
	refs, err := readablePolicyEvidence(ctx, tx, []string{ref})
	if err != nil {
		return "", err
	}
	if len(refs) != 1 {
		return "", ErrNotFound
	}
	id := strings.TrimPrefix(refs[0], "event:")
	var agentID, actorID, answer, kind, basis string
	err = tx.QueryRowContext(ctx, `SELECT a.id, a.actor_id, COALESCE(json_extract(e.payload_json,'$.payload.response_text'),''),
		COALESCE(json_extract(req.payload_json,'$.payload.kind'),''),COALESCE(json_extract(e.payload_json,'$.payload.basis'),'')
		FROM human_attention_request_resolutions r JOIN events e ON e.id=r.resolution_event_id
		JOIN events req ON req.id=r.request_event_id JOIN agents a ON a.actor_id=r.actor_id
		WHERE r.request_event_id=? AND r.resolution_type='answered' AND json_extract(e.payload_json,'$.payload.outcome')='answered'
		AND NOT EXISTS (SELECT 1 FROM ask_presentation_heads h WHERE h.ask_id=r.request_event_id)`, id).Scan(&agentID, &actorID, &answer, &kind, &basis)
	verb := "Reject"
	if confirm {
		verb = "Confirm"
	}
	expected := verb + " policy v" + strconv.FormatInt(version, 10)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (kind != "ask" || basis != "" || answer != expected)) {
		return "", workInvalid(fmt.Sprintf("cite a never-revised ask a human answered exactly %q", expected))
	}
	if err != nil {
		return "", err
	}
	if err = auth.RequireHumanTx(ctx, tx, auth.Principal{ActorID: actorID, AgentID: agentID, PrincipalKind: string(auth.PrincipalKindHuman)}); err != nil {
		return "", err
	}
	return actorID, nil
}
