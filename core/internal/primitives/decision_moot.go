package primitives

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"agent-nexus-core/internal/cardref"
)

// Machine codes for an open ask overtaken by a decision made elsewhere. Both
// are evidence on PossiblyMoot, never a close.
const (
	// subjectDecidedCode: the ask's subject card has a human decision note
	// (anx note --decided-by) newer than the ask that cites the ask or its
	// subject_key, or the unkeyed ask is the card's only open ask.
	subjectDecidedCode = "subject_decided"
	// linkedRulingCode: an active ruling whose source is this ask's event
	// was decided after the ask was filed.
	linkedRulingCode = "linked_ruling"
)

// decisionMootLimit bounds one lookup: a page never resolves more asks or
// subject refs than this, so the read stays a few indexed probes.
const decisionMootLimit = 200

// DecisionMootCandidate is one open ask to check. AskID is the ask event id
// with or without the event: prefix. SubjectRef is the ask's subject in any
// card spelling (card:<id>, card:<handle>, or a retired alias).
type DecisionMootCandidate struct {
	Key        string
	AskID      string
	SubjectRef string
}

// DecisionMoot returns, by candidate Key, the asks whose subject card has a
// newer human decision note (subject_decided) or that a newer active ruling
// cites as its source (linked_ruling). The ask time is the ask event's ts.
// Every read runs under the caller's access scope: an ask, card, note or
// ruling the reader cannot see never flags and is never named.
func (s *Store) DecisionMoot(ctx context.Context, candidates []DecisionMootCandidate) (map[string]PossiblyMoot, error) {
	out := map[string]PossiblyMoot{}
	if s == nil || s.db == nil || len(candidates) == 0 {
		return out, nil
	}
	if len(candidates) > decisionMootLimit {
		candidates = candidates[:decisionMootLimit]
	}
	askIDs, subjects := []string{}, []string{}
	for i := range candidates {
		candidates[i].AskID = strings.TrimPrefix(strings.TrimSpace(candidates[i].AskID), "event:")
		candidates[i].SubjectRef = strings.TrimSpace(candidates[i].SubjectRef)
		if candidates[i].AskID != "" {
			askIDs = append(askIDs, candidates[i].AskID)
		}
		if strings.HasPrefix(candidates[i].SubjectRef, "card:") {
			subjects = append(subjects, candidates[i].SubjectRef)
		}
	}
	askedAt, err := s.decisionMootAskTimes(ctx, uniqueSortedStrings(askIDs))
	if err != nil || len(askedAt) == 0 {
		return out, err
	}
	cardIDs, err := s.decisionMootCardIDs(ctx, uniqueSortedStrings(subjects))
	if err != nil {
		return out, err
	}
	decisions, err := s.latestCardDecisions(ctx, cardIDs)
	if err != nil {
		return out, err
	}
	rulings, err := s.linkedRulings(ctx, askedAt)
	if err != nil {
		return out, err
	}
	for _, c := range candidates {
		ask, ok := askedAt[c.AskID]
		if !ok || c.Key == "" {
			continue
		}
		at := ask.at
		if note, ok := decisions[cardIDs[c.SubjectRef]]; ok && note.at.After(at) && note.concerns(ask) {
			out[c.Key] = PossiblyMoot{
				Flagged: true, Code: subjectDecidedCode,
				Reason:  "a decision by " + note.by + " was recorded on this card after the ask",
				NoteRef: "event:" + note.event, DecidedBy: note.by, DecidedAt: note.at.UTC().Format(time.RFC3339),
			}
			continue
		}
		if ruling, ok := rulings[ask.id]; ok && ruling.at.After(at) {
			out[c.Key] = PossiblyMoot{
				Flagged: true, Code: linkedRulingCode,
				Reason:    "ruling " + ruling.id + " citing this ask was decided after it",
				RulingRef: "ruling:" + ruling.id, DecidedAt: ruling.at.UTC().Format(time.RFC3339),
			}
		}
	}
	return out, nil
}

type cardDecisionNote struct {
	by, event string
	at        time.Time
	// refs are the note's refs and evidence refs; soleAsk is true when the card has at most
	// one open ask, so a card-level decision can only be about that ask.
	refs    map[string]bool
	soleAsk bool
}

// concerns reports whether a card's decision note can be about ask: it cites
// the ask (event or inbox thread ref, by id or handle) or the ask's
// subject_key, or the ask carries no key and is the card's only open ask. A
// keyed ask names the thing it decides, so a card-level decision is about it
// only when the note cites that thing. An unrelated decision on a shared
// card, or on a catch-all card full of asks, never flags its other asks.
func (n cardDecisionNote) concerns(ask decisionMootAsk) bool {
	if ask.subjectKey != "" && n.refs[ask.subjectKey] {
		return true
	}
	if n.soleAsk && ask.subjectKey == "" {
		return true
	}
	for _, spelling := range []string{ask.id, ask.handle} {
		if spelling != "" && (n.refs["event:"+spelling] || n.refs["thread:"+spelling]) {
			return true
		}
	}
	return false
}

type decisionMootAsk struct {
	id, handle, subjectKey string
	at                     time.Time
}

type linkedRulingFact struct {
	id string
	at time.Time
}

// decisionMootAskTimes resolves each ask spelling (event id or public event
// handle) the reader can see to the ask, keyed by that spelling.
func (s *Store) decisionMootAskTimes(ctx context.Context, ids []string) (map[string]decisionMootAsk, error) {
	out := map[string]decisionMootAsk{}
	if len(ids) == 0 {
		return out, nil
	}
	raw, _ := json.Marshal(ids)
	rows, err := s.db.QueryContext(ctx, `SELECT j.value, e.id, COALESCE(e.handle,''), e.ts,
		COALESCE(json_extract(e.payload_json,'$.payload.subject_key'),'') FROM json_each(?) j
		JOIN events e ON e.id=j.value OR e.handle=j.value
		WHERE e.type='human_attention_requested'`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var spelling, id, handle, ts, key string
		if err = rows.Scan(&spelling, &id, &handle, &ts, &key); err != nil {
			return nil, err
		}
		if prior, seen := out[spelling]; seen && prior.id == spelling {
			continue // an exact id wins over a handle spelled the same
		}
		if at, ok := parseMootTime(ts); ok {
			out[spelling] = decisionMootAsk{id: id, handle: handle, subjectKey: strings.TrimSpace(key), at: at}
		}
	}
	return out, rows.Err()
}

// decisionMootCardIDs resolves each subject spelling to the canonical card id
// with the same rule migration 173's trigger used when it indexed the note.
func (s *Store) decisionMootCardIDs(ctx context.Context, refs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(refs) == 0 {
		return out, nil
	}
	raw, _ := json.Marshal(refs)
	rows, err := s.db.QueryContext(ctx, `SELECT j.value, `+cardref.IDSQL("j.value")+` FROM json_each(?) j`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		var id *string
		if err = rows.Scan(&ref, &id); err != nil {
			return nil, err
		}
		if id != nil && *id != "" {
			out[ref] = *id
		}
	}
	return out, rows.Err()
}

// latestCardDecisions reads the newest live, visible decision note per card:
// one seek on idx_card_human_decisions_latest per card.
func (s *Store) latestCardDecisions(ctx context.Context, cardIDs map[string]string) (map[string]cardDecisionNote, error) {
	out := map[string]cardDecisionNote{}
	ids := make([]string, 0, len(cardIDs))
	for _, id := range cardIDs {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}
	raw, _ := json.Marshal(uniqueSortedStrings(ids))
	// The sibling count stops at two open asks: one ask_subjects_card_open
	// seek per card, never a scan of a busy card's asks.
	rows, err := s.db.QueryContext(ctx, `SELECT d.card_id, d.event_id, d.decided_by, d.decided_at,
		COALESCE((SELECT e.refs_json FROM events e WHERE e.id=d.event_id),'[]'),
		COALESCE((SELECT json_extract(e.payload_json,'$.payload.evidence_refs') FROM events e WHERE e.id=d.event_id),'[]'),
		(SELECT count(*) FROM (SELECT 1 FROM ask_subjects a WHERE a.card_id=j.value AND a.open=1 LIMIT 2))
		FROM json_each(?) j JOIN card_human_decisions d ON d.card_id=j.value AND d.event_id=(
		  SELECT n.event_id FROM card_human_decisions n
		  WHERE n.card_id=j.value AND EXISTS(SELECT 1 FROM events e WHERE e.id=n.event_id AND COALESCE(e.trashed_at,'')='' AND COALESCE(e.archived_at,'')='')
		  ORDER BY n.decided_at DESC, n.event_id DESC LIMIT 1)`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var card, event, by, at, rawRefs, rawEvidence string
		var openAsks int
		if err = rows.Scan(&card, &event, &by, &at, &rawRefs, &rawEvidence, &openAsks); err != nil {
			return nil, err
		}
		// A note cites through its refs or its evidence refs: `anx note
		// --evidence <subject_key>` is how a decision names the keyed thing.
		refs := map[string]bool{}
		for _, raw := range []string{rawRefs, rawEvidence} {
			var refList []string
			_ = json.Unmarshal([]byte(raw), &refList)
			for _, ref := range refList {
				refs[strings.TrimSpace(ref)] = true
			}
		}
		if parsed, ok := parseMootTime(at); ok {
			out[card] = cardDecisionNote{by: by, event: event, at: parsed, refs: refs, soleAsk: openAsks <= 1}
		}
	}
	return out, rows.Err()
}

// linkedRulings reads the newest active ruling whose source is each ask's
// event ref, spelled by id or handle, through idx_standing_rulings_source.
// The result is keyed by ask event id.
func (s *Store) linkedRulings(ctx context.Context, asks map[string]decisionMootAsk) (map[string]linkedRulingFact, error) {
	out := map[string]linkedRulingFact{}
	sources := make([]string, 0, 2*len(asks))
	askBySource := map[string]string{}
	for _, ask := range asks {
		for _, spelling := range []string{ask.id, ask.handle} {
			if spelling != "" {
				sources = append(sources, "event:"+spelling)
				askBySource["event:"+spelling] = ask.id
			}
		}
	}
	raw, _ := json.Marshal(uniqueSortedStrings(sources))
	rows, err := s.db.QueryContext(ctx, `SELECT source, ruling_id, decided_at FROM standing_rulings
		WHERE status='active' AND source<>'' AND source IN (SELECT value FROM json_each(?))
		ORDER BY decided_at DESC`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var source, id, at string
		if err = rows.Scan(&source, &id, &at); err != nil {
			return nil, err
		}
		ask := askBySource[source]
		if _, seen := out[ask]; seen || ask == "" {
			continue
		}
		if parsed, ok := parseMootTime(at); ok {
			out[ask] = linkedRulingFact{id: id, at: parsed}
		}
	}
	return out, rows.Err()
}

// annotateDecisionMoot adds possibly_moot to brief decisions (brief.v1,
// GET /brief/decisions and GET /brief/decisions/{id}) whose subject card or
// linked ruling has overtaken them. metas is parallel to items.
func (b *briefBuild) annotateDecisionMoot(items []map[string]any, metas []briefDecisionMeta) error {
	candidates := make([]DecisionMootCandidate, 0, len(metas))
	for i, meta := range metas {
		if i < len(items) {
			candidates = append(candidates, DecisionMootCandidate{Key: strconv.Itoa(i), AskID: meta.askID, SubjectRef: meta.subject})
		}
	}
	flags, err := b.s.DecisionMoot(b.groupingContext(), candidates)
	if err != nil {
		return err
	}
	for key, flag := range flags {
		if i, err := strconv.Atoi(key); err == nil && i < len(items) {
			items[i]["possibly_moot"] = possiblyMootJSON(flag)
		}
	}
	return nil
}

// carryBatchDecisionMoot copies a later member's possibly_moot onto the
// collapsed decision. collapseBatches keeps the first rendered member, so a
// decision or ruling that overtook only a later ask would otherwise vanish
// from GET /brief, GET /brief/decisions and GET /brief/decisions/{id}.
func carryBatchDecisionMoot(items []map[string]any, group []int) {
	if len(group) == 0 || decisionMootFlagged(items[group[0]]["possibly_moot"]) {
		return
	}
	for _, mi := range group[1:] {
		if flag := items[mi]["possibly_moot"]; decisionMootFlagged(flag) {
			items[group[0]]["possibly_moot"] = flag
			return
		}
	}
}

func decisionMootFlagged(value any) bool {
	flag, _ := value.(map[string]any)
	return flag["flagged"] == true
}
