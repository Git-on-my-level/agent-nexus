package commandcenter

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"agent-nexus-core/internal/requesttiming"
	"agent-nexus-core/internal/resourceaccess"
)

func wakeWebhooksEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("ANX_WAKE_WEBHOOKS")), "off")
}

// SQLIdentities reads the canonical host-agent relation. Standalone principals
// remain visible while they await adoption, but cannot report runs or presence.
type SQLIdentities struct{ DB *sql.DB }

func (s SQLIdentities) ListAgents(ctx context.Context) ([]Identity, error) {
	return s.listAgents(ctx, 0)
}
func (s SQLIdentities) ListAgentsBounded(ctx context.Context, limit int) ([]Identity, error) {
	return s.listAgents(ctx, limit)
}

// ListAgentsByActor reads only the named actors through idx_agents_actor, so
// a caller that knows its agents never scans the workspace agent table.
func (s SQLIdentities) ListAgentsByActor(ctx context.Context, actorIDs []string) ([]Identity, error) {
	if len(actorIDs) == 0 {
		return []Identity{}, nil
	}
	raw, _ := json.Marshal(actorIDs)
	return s.listAgentsWhere(ctx, ` AND a.actor_id IN (SELECT value FROM json_each(?))`, []any{string(raw)}, "a.username", 0)
}
func (s SQLIdentities) listAgents(ctx context.Context, limit int) ([]Identity, error) {
	return s.listAgentsWhere(ctx, "", nil, "a.username", limit)
}
func (s SQLIdentities) listAgentsWhere(ctx context.Context, filter string, args []any, order string, limit int) ([]Identity, error) {
	suffix := ""
	if limit > 0 {
		suffix = " LIMIT ?"
		args = append(args, limit)
	}
	return s.readAgents(ctx, agentSelect+" FROM agents a"+agentJoins+agentWhere+filter+" ORDER BY "+order+suffix, args, nil)
}

const agentSelect = `SELECT a.id,a.username,a.actor_id,a.metadata_json,
		COALESCE(x.display_name,a.username),COALESCE(a.revoked_at,''),
		COALESCE(ha.name,''),COALESCE(ha.identity_kind,''),
		COALESCE(h.id,''),COALESCE(h.slug,''),COALESCE(h.display_name,''),
		CASE WHEN bj.actor_id IS NOT NULL THEN COALESCE(bp.last_seen_at,'') ELSE '' END,CASE WHEN bj.enabled=1 AND bj.ready=1 THEN COALESCE(bp.expires_at,'') ELSE '' END,
		COALESCE(h.revoked_at,''),CASE WHEN hx.name IS NULL THEN 0 ELSE 1 END,
		COALESCE(ha.archived_at,''),COALESCE(ha.archived_reason,''),
		COALESCE((SELECT MAX(t.created_at) FROM auth_access_tokens t WHERE t.agent_id=a.id),'') AS used,
		` + webhookOnlineSQL + ` AS hook`
const agentJoins = `
		LEFT JOIN actors x ON x.id=a.actor_id
		LEFT JOIN host_agents ha ON ha.agent_id=a.id
		LEFT JOIN hosts h ON h.id=ha.host_id
        LEFT JOIN host_bridge_presence bp ON bp.host_id=h.id
        LEFT JOIN host_bridge_jobs bj ON bj.host_id=h.id AND bj.actor_id=a.actor_id AND bj.kind='wake'
		LEFT JOIN host_exclusions hx ON hx.host_id=ha.host_id AND hx.name=ha.name
		`
const agentWhere = ` WHERE COALESCE(json_extract(a.metadata_json,'$.principal_kind'),'agent')='agent'`

func (s SQLIdentities) readAgents(ctx context.Context, query string, args []any, live *[]liveSignal) ([]Identity, error) {
	rows, e := resourceaccess.NewDB(s.DB).QueryContext(ctx, query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Identity{}
	for rows.Next() {
		var v Identity
		var meta, hostRevoked string
		var excluded int
		dest := []any{&v.AgentID, &v.Handle, &v.ActorID, &meta, &v.DisplayName, &v.RevokedAt,
			&v.Name, &v.Kind, &v.HostID, &v.HostSlug, &v.HostDisplay, &v.BridgeCheckedInAt, &v.BridgeExpiresAt,
			&hostRevoked, &excluded, &v.ArchivedAt, &v.ArchivedReason, &v.LastUsedAt, &v.WebhookOnline}
		var signal liveSignal
		if live != nil {
			dest = append(dest, &signal.card, &signal.note, &signal.presence, &signal.run, &signal.event, &signal.seen, &signal.expires, &signal.total, &signal.active)
		}
		if e = rows.Scan(dest...); e != nil {
			return nil, e
		}
		if !wakeWebhooksEnabled() {
			v.WebhookOnline = false
		}
		if v.HostID != "" {
			v.DisplayName = v.Name + " on " + v.HostSlug
			v.Adapter = defaultAdapter(v.Name)
			if hostRevoked != "" || v.RevokedAt != "" || excluded != 0 || v.ArchivedAt != "" {
				v.BridgeCheckedInAt, v.BridgeExpiresAt = "", ""
			}
		} else {
			var m map[string]any
			_ = json.Unmarshal([]byte(meta), &m)
			if registration, ok := m["wake_registration"].(map[string]any); ok {
				v.BridgeCheckedInAt = str(registration["bridge_checked_in_at"])
				v.BridgeExpiresAt = str(registration["bridge_expires_at"])
			}
			v.Kind = "standalone"
			v.Name = v.Handle
		}
		if live != nil {
			signal.identity = v
			*live = append(*live, signal)
		} else {
			out = append(out, v)
		}
	}
	return out, rows.Err()
}
func (s SQLIdentities) ResolveAgent(ctx context.Context, id string) (Identity, error) {
	id = strings.TrimPrefix(id, "actor:")
	all, err := s.listAgentsWhere(ctx, ` AND (a.id=? OR a.actor_id=? OR a.username=? COLLATE BINARY)`, []any{id, id, id}, "a.username", 1)
	if err != nil {
		return Identity{}, err
	}
	if len(all) == 0 {
		return Identity{}, ErrNotFound
	}
	return all[0], nil
}
func str(v any) string { s, _ := v.(string); return s }

// webhookOnlineSQL is one indexed seek (ask_subscriptions_actor) for an
// enabled standing wake webhook of an eligible agent. It needs the roster's
// a (agents), ha (host_agents), h (hosts) and hx (host_exclusions) aliases.
const webhookOnlineSQL = `(COALESCE(a.revoked_at,'')='' AND COALESCE(ha.archived_at,'')='' AND COALESCE(h.revoked_at,'')='' AND hx.name IS NULL
 AND EXISTS(SELECT 1 FROM ask_subscriptions s WHERE s.actor_id=a.actor_id AND s.ask_id='' AND s.enabled=1 AND s.kind='webhook'))`

// Wake transports reported with an online agent. A fresh bridge wake job
// takes precedence over a standing webhook when both are active.
const (
	WakeTransportBridge  = "bridge"
	WakeTransportWebhook = "webhook"
)

// WakeTransport names the transport that makes an agent wake-online, or "".
func WakeTransport(bridgeOnline, webhookOnline bool) string {
	switch {
	case bridgeOnline:
		return WakeTransportBridge
	case webhookOnline:
		return WakeTransportWebhook
	}
	return ""
}

func defaultAdapter(name string) string {
	switch name {
	case "claude", "codex", "cursor", "hermes", "omp", "generic":
		return name
	default:
		return "generic"
	}
}

type ActiveRun struct {
	RunID           string  `json:"run_id"`
	Adapter         string  `json:"adapter"`
	Model           *string `json:"model"`
	DurationSeconds int64   `json:"duration_seconds"`
}
type OpenAsk struct {
	Total            int     `json:"-"`
	ID               string  `json:"id"`
	InboxItemID      *string `json:"inbox_item_id"`
	Title            string  `json:"title"`
	Severity         *string `json:"severity"`
	CreatedAt        string  `json:"created_at"`
	Kind             string  `json:"kind,omitempty"`
	Delivery         string  `json:"delivery,omitempty"`
	SubjectRef       *string `json:"subject_ref,omitempty"`
	SubjectTitle     string  `json:"subject_title,omitempty"`
	RequesterActorID string  `json:"requester_actor_id,omitempty"`
	RequesterAgentID *string `json:"requester_agent_id,omitempty"`
}
type Summary struct {
	Grants   *[]string `json:"grants,omitempty"`
	ID       string    `json:"id"`
	Ref      string    `json:"ref"`
	ActorID  string    `json:"actor_id"`
	HostID   *string   `json:"host_id"`
	HostSlug *string   `json:"host_slug"`
	// HostDisplay is the host's friendly display name, when it differs from
	// the slug (renamed with PATCH /hosts/{host_id}).
	HostDisplay  *string `json:"host_display,omitempty"`
	Name         string  `json:"name"`
	Handle       string  `json:"handle"`
	DisplayName  string  `json:"display_name"`
	IdentityKind string  `json:"identity_kind"`
	State        string  `json:"state"`
	BridgeOnline bool    `json:"bridge_online"`
	// WebhookOnline is wake-online through a standing webhook; BridgeOnline
	// stays strictly host bridge presence. WakeTransport names the transport
	// that wakes an online agent ("bridge" wins when both are active).
	WebhookOnline    bool       `json:"-"`
	WakeTransport    string     `json:"wake_transport,omitempty"`
	CurrentCardRef   *string    `json:"current_card_ref"`
	CurrentCardTitle *string    `json:"current_card_title"`
	LastProgressNote *string    `json:"last_progress_note"`
	LastProgressAt   *string    `json:"last_progress_at"`
	ActiveRun        *ActiveRun `json:"active_run"`
	OpenAsksCount    int        `json:"open_asks_count"`
	WaitingAsk       *OpenAsk   `json:"waiting_ask"`
	LastSignalAt     *string    `json:"last_signal_at"`
	RevokedAt        *string    `json:"revoked_at"`
	// LastUsedAt is the principal's own last authenticated use (newest access
	// token), never host bridge presence. ArchivedAt marks an archived persona.
	LastUsedAt     *string `json:"last_used_at"`
	ArchivedAt     *string `json:"archived_at"`
	ArchivedReason *string `json:"archived_reason"`
}
type Detail struct {
	Agent       Summary          `json:"agent"`
	RecentCards []map[string]any `json:"recent_cards"`
	RecentRuns  []Run            `json:"recent_runs"`
	OpenAsks    []OpenAsk        `json:"open_asks"`
	RecentNotes []map[string]any `json:"recent_notes"`
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
func later(a, b string) string {
	if a == "" {
		return b
	}
	left, leftErr := parseTime(a)
	right, rightErr := parseTime(b)
	if leftErr == nil && rightErr == nil && right.After(left) {
		return b
	}
	return a
}
func (s *Store) Roster(ctx context.Context, now time.Time) ([]Summary, error) {
	out, _, err := s.roster(ctx, now, 0)
	return out, err
}
func (s *Store) OverviewRoster(ctx context.Context, now time.Time) ([]Summary, bool, error) {
	return s.roster(ctx, now, 100)
}

// CollectionRoster is the bounded roster projection for collection panels. It
// needs only ask existence, never an aggregate over all workspace asks.
func (s *Store) CollectionRoster(ctx context.Context, now time.Time) ([]Summary, bool, error) {
	return s.rosterMode(ctx, now, 100, true)
}
func (s *Store) roster(ctx context.Context, now time.Time, limit int) ([]Summary, bool, error) {
	return s.rosterMode(ctx, now, limit, false)
}

// RosterForActors returns liveness (bridge, presence, latest run and event) for
// at most limit named actors. It seeks each actor by index and skips the ask
// and card enrichment, so its cost follows the caller's actor set, never the
// workspace roster. Unknown or human actors are omitted.
func (s *Store) RosterForActors(ctx context.Context, actorIDs []string, limit int, now time.Time) ([]Summary, error) {
	byActor, ok := s.Identities.(interface {
		ListAgentsByActor(context.Context, []string) ([]Identity, error)
	})
	if !ok || len(actorIDs) == 0 || limit <= 0 {
		return []Summary{}, nil
	}
	if len(actorIDs) > limit {
		actorIDs = actorIDs[:limit]
	}
	if source, ok := s.liveSource(); ok {
		keys := slices.Clone(actorIDs)
		slices.Sort(keys)
		raw, _ := json.Marshal(slices.Compact(keys))
		rows, _, err := s.liveRoster(ctx, source, now, string(raw), 0)
		return rows, err
	}
	identities, e := byActor.ListAgentsByActor(ctx, actorIDs)
	if e != nil {
		return nil, e
	}
	out, _, e := s.enrichRoster(ctx, now, identities, limit, true, false, true)
	return out, e
}
func (s *Store) rosterMode(ctx context.Context, now time.Time, limit int, collection bool) ([]Summary, bool, error) {
	var identities []Identity
	var e error
	if bounded, ok := s.Identities.(interface {
		ListAgentsBounded(context.Context, int) ([]Identity, error)
	}); ok && limit > 0 {
		identities, e = bounded.ListAgentsBounded(ctx, limit+1)
	} else {
		identities, e = s.Identities.ListAgents(ctx)
	}
	if e != nil {
		return nil, false, e
	}
	partial := false
	if limit > 0 && len(identities) > limit {
		partial = true
		identities = identities[:limit]
	}
	return s.enrichRoster(ctx, now, identities, limit, collection, partial, false)
}

func identitySummary(v Identity, now time.Time) Summary {
	row := Summary{ID: v.AgentID, Ref: "actor:" + v.ActorID, ActorID: v.ActorID, HostID: stringPtr(v.HostID), HostSlug: stringPtr(v.HostSlug), Name: v.Name, Handle: v.Handle, DisplayName: v.DisplayName, IdentityKind: v.Kind, State: "stale", RevokedAt: stringPtr(v.RevokedAt), BridgeOnline: bridgeOnline(v.BridgeExpiresAt, now), WebhookOnline: v.WebhookOnline}
	row.WakeTransport = WakeTransport(row.BridgeOnline, row.WebhookOnline)
	row.LastSignalAt = stringPtr(v.BridgeCheckedInAt)
	if v.HostDisplay != v.HostSlug {
		row.HostDisplay = stringPtr(v.HostDisplay)
	}
	row.LastUsedAt, row.ArchivedAt, row.ArchivedReason = stringPtr(v.LastUsedAt), stringPtr(v.ArchivedAt), stringPtr(v.ArchivedReason)
	return row
}

// enrichRoster adds presence, run and event liveness to identities; liveOnly
// skips the ask and card enrichment that only the roster state needs.
func (s *Store) enrichRoster(ctx context.Context, now time.Time, identities []Identity, limit int, collection, partial, liveOnly bool) ([]Summary, bool, error) {
	if len(identities) == 0 {
		return []Summary{}, partial, nil
	}
	var e error
	ids, actors := []string{}, []string{}
	for _, v := range identities {
		ids = append(ids, v.AgentID)
		actors = append(actors, v.ActorID)
	}
	idJSON, _ := json.Marshal(ids)
	actorJSON, _ := json.Marshal(actors)
	out := make([]Summary, len(identities))
	index := map[string]int{}
	for i, v := range identities {
		out[i] = identitySummary(v, now)
		index[v.AgentID] = i
	}
	presenceQuery := `SELECT agent_id,current_card_ref,note,observed_at FROM agent_presence WHERE agent_id IN (SELECT value FROM json_each(?))`
	endPresence := requesttiming.Phase(ctx, "roster_presence")
	var presenceRowsRead int
	defer func() { endPresence(); requesttiming.RecordRows(ctx, "roster_presence", presenceRowsRead) }()
	rows, e := resourceaccess.NewDB(s.DB).QueryContext(ctx, presenceQuery, string(idJSON))
	if e != nil {
		return nil, false, e
	}
	for rows.Next() {
		presenceRowsRead++
		var id, at string
		var card, note sql.NullString
		if e = rows.Scan(&id, &card, &note, &at); e != nil {
			rows.Close()
			return nil, false, e
		}
		if i, ok := index[id]; ok {
			v := &out[i]
			v.CurrentCardRef = ptr(card)
			v.LastProgressNote = ptr(note)
			v.LastProgressAt = stringPtr(at)
			v.LastSignalAt = stringPtr(later(value(v.LastSignalAt), at))
		}
	}
	e = rows.Err()
	rows.Close()
	endPresence()
	if e != nil {
		return nil, false, e
	}
	runQuery := "SELECT " + runColumns + " FROM runs" + ` WHERE id IN (
 SELECT (SELECT id FROM runs r WHERE r.agent_id=j.value ORDER BY anx_timestamp_key(r.last_observed_at) DESC,r.id DESC LIMIT 1) FROM json_each(?) j
 UNION SELECT (SELECT id FROM runs r WHERE r.agent_id=j.value AND r.state NOT IN ('completed','failed','cancelled') AND r.liveness='alive' AND anx_timestamp_key(r.last_observed_at) BETWEEN anx_timestamp_key(?) AND anx_timestamp_key(?) ORDER BY anx_timestamp_key(r.last_observed_at) DESC,r.id DESC LIMIT 1) FROM json_each(?) j) ORDER BY anx_timestamp_key(last_observed_at) DESC`
	endRuns := requesttiming.Phase(ctx, "roster_runs")
	var runsRowsRead int
	defer func() { endRuns(); requesttiming.RecordRows(ctx, "roster_runs", runsRowsRead) }()
	runRows, e := resourceaccess.NewDB(s.DB).QueryContext(ctx, runQuery, string(idJSON), now.Add(-ActiveRunFreshness).Format(time.RFC3339Nano), now.Add(RunObservationFutureSkew).Format(time.RFC3339Nano), string(idJSON))
	if e != nil {
		return nil, false, e
	}
	for runRows.Next() {
		runsRowsRead++
		r, scanErr := readRun(runRows)
		if scanErr != nil {
			runRows.Close()
			return nil, false, scanErr
		}
		if i, ok := index[r.AgentID]; ok {
			v := &out[i]
			v.LastSignalAt = stringPtr(later(value(v.LastSignalAt), r.LastObservedAt))
			if activeAt(r, now) && v.ActiveRun == nil {
				start := r.LastObservedAt
				if r.StartedAt != nil {
					start = *r.StartedAt
				}
				t, _ := parseTime(start)
				secs := int64(now.Sub(t).Seconds())
				if secs < 0 {
					secs = 0
				}
				v.ActiveRun = &ActiveRun{r.ID, r.Adapter, r.Model, secs}
				if v.CurrentCardRef == nil {
					v.CurrentCardRef = r.CardRef
				}
			}
		}
	}
	e = runRows.Err()
	runRows.Close()
	endRuns()
	if e != nil {
		return nil, false, e
	}
	eventQuery := `SELECT actor_id,ts FROM events WHERE id IN (SELECT (SELECT id FROM events e WHERE e.actor_id=j.value ORDER BY anx_timestamp_key(e.ts) DESC,e.id DESC LIMIT 1) FROM json_each(?) j)`
	endEvents := requesttiming.Phase(ctx, "roster_events")
	var eventsRowsRead int
	defer func() { endEvents(); requesttiming.RecordRows(ctx, "roster_events", eventsRowsRead) }()
	rows, e = resourceaccess.NewDB(s.DB).QueryContext(ctx, eventQuery, string(actorJSON))
	if e != nil {
		return nil, false, e
	}
	actorIndex := map[string]int{}
	for i, v := range out {
		actorIndex[v.ActorID] = i
	}
	for rows.Next() {
		eventsRowsRead++
		var id, at string
		if e = rows.Scan(&id, &at); e != nil {
			rows.Close()
			return nil, false, e
		}
		if i, ok := actorIndex[id]; ok {
			out[i].LastSignalAt = stringPtr(later(value(out[i].LastSignalAt), at))
		}
	}
	e = rows.Err()
	rows.Close()
	endEvents()
	if e != nil {
		return nil, false, e
	}
	if liveOnly {
		return out, partial, nil
	}
	identityJSON, _ := json.Marshal(identities)
	var asks []OpenAsk
	if collection {
		asks, e = s.collectionAsks(ctx, actors)
	} else {
		asks, e = s.openAsksLimit(ctx, limit, string(idJSON), string(identityJSON))
	}
	if e != nil {
		return nil, false, e
	}
	for _, ask := range asks {
		i, ok := index[value(ask.RequesterAgentID)]
		if !ok {
			i, ok = actorIndex[ask.RequesterActorID]
		}
		if ok {
			out[i].OpenAsksCount += ask.Total
			if out[i].WaitingAsk == nil {
				copy := ask
				out[i].WaitingAsk = &copy
			}
		}
	}
	refs := []string{}
	for _, v := range out {
		if v.CurrentCardRef != nil {
			refs = append(refs, strings.TrimPrefix(*v.CurrentCardRef, "card:"))
		}
	}
	raw, _ := json.Marshal(refs)
	cardQuery := `SELECT id,handle,title FROM cards WHERE id IN (SELECT value FROM json_each(?)) OR (handle IN (SELECT value FROM json_each(?)) AND handle IS NOT NULL AND trim(handle)<>'')`
	endCards := requesttiming.Phase(ctx, "roster_cards")
	var cardsRowsRead int
	defer func() { endCards(); requesttiming.RecordRows(ctx, "roster_cards", cardsRowsRead) }()
	cardRows, e := resourceaccess.NewDB(s.DB).QueryContext(ctx, cardQuery, string(raw), string(raw))
	if e != nil {
		return nil, false, e
	}
	cardTitles := map[string]string{}
	for cardRows.Next() {
		cardsRowsRead++
		var id, handle, title string
		if e = cardRows.Scan(&id, &handle, &title); e != nil {
			cardRows.Close()
			return nil, false, e
		}
		cardTitles[id] = title
		cardTitles[handle] = title
	}
	e = cardRows.Err()
	cardRows.Close()
	endCards()
	if e != nil {
		return nil, false, e
	}
	for i := range out {
		v := &out[i]
		if v.CurrentCardRef != nil {
			v.CurrentCardTitle = stringPtr(cardTitles[strings.TrimPrefix(*v.CurrentCardRef, "card:")])
		}
		if v.OpenAsksCount > 0 {
			v.State = "waiting_on_human"
			continue
		}
		if v.ActiveRun != nil || fresh(value(v.LastProgressAt), now, PresenceFreshness) {
			v.State = "working"
			continue
		}
		if fresh(value(v.LastSignalAt), now, SignalStaleness) {
			v.State = "idle"
		}
	}
	return out, partial, nil
}
func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
func fresh(raw string, now time.Time, d time.Duration) bool {
	if raw == "" {
		return false
	}
	t, e := parseTime(raw)
	return e == nil && !t.After(now) && now.Sub(t) <= d
}
func bridgeOnline(expires string, now time.Time) bool {
	t, err := parseTime(expires)
	return err == nil && t.After(now) && t.Sub(now) <= BridgeFreshness
}
func (s *Store) openAsks(ctx context.Context) ([]OpenAsk, error) {
	return s.openAsksLimit(ctx, 0, "", "")
}
func (s *Store) openAsksLimit(ctx context.Context, limit int, ids, identities string) ([]OpenAsk, error) {
	query := `SELECT req.id,req.ts,COALESCE(json_extract(req.payload_json,'$.summary'),''),req.payload_json,
		COALESCE((SELECT di.id FROM derived_inbox_items di WHERE di.source_event_id=req.id AND di.category IN ('ask','review','escalate') ORDER BY di.id LIMIT 1),''),
		COALESCE((SELECT di.data_json FROM derived_inbox_items di WHERE di.source_event_id=req.id AND di.category IN ('ask','review','escalate') ORDER BY di.id LIMIT 1),'')
		FROM events req WHERE req.type='human_attention_requested' AND req.trashed_at IS NULL AND NOT EXISTS (SELECT 1 FROM human_attention_request_resolutions r WHERE r.request_event_id=req.id) AND NOT EXISTS (SELECT 1 FROM events resp WHERE resp.type='human_attention_responded' AND resp.trashed_at IS NULL AND (json_extract(resp.payload_json,'$.payload.request_event_id')=req.id OR json_extract(resp.payload_json,'$.payload.request_event_ref')='event:'||req.id OR json_extract(resp.payload_json,'$.payload.request_event_ref')='event:'||req.handle)) AND NOT EXISTS (SELECT 1 FROM events withdrawn WHERE withdrawn.type='human_attention_withdrawn' AND withdrawn.trashed_at IS NULL AND (json_extract(withdrawn.payload_json,'$.payload.request_event_id')=req.id OR json_extract(withdrawn.payload_json,'$.payload.request_event_ref')='event:'||req.id OR json_extract(withdrawn.payload_json,'$.payload.request_event_ref')='event:'||req.handle))
		 ORDER BY anx_timestamp_key(req.ts),req.id`
	args := []any{}
	if limit > 0 {
		query = `WITH candidates AS (SELECT req.id,req.ts,
 CASE WHEN json_extract(req.payload_json,'$.payload.requester_agent_id') IN (SELECT value FROM json_each(?)) THEN json_extract(req.payload_json,'$.payload.requester_agent_id') WHEN EXISTS(SELECT 1 FROM agents known WHERE known.id=json_extract(req.payload_json,'$.payload.requester_agent_id')) THEN NULL ELSE (SELECT json_extract(j.value,'$.AgentID') FROM json_each(?) j WHERE json_extract(j.value,'$.ActorID')=json_extract(req.payload_json,'$.payload.requester_actor_id') ORDER BY j.key DESC LIMIT 1) END AS target
 FROM events req WHERE req.type='human_attention_requested' AND req.trashed_at IS NULL AND NOT EXISTS (SELECT 1 FROM human_attention_request_resolutions r WHERE r.request_event_id=req.id) AND NOT EXISTS (SELECT 1 FROM events resp WHERE resp.type='human_attention_responded' AND resp.trashed_at IS NULL AND (json_extract(resp.payload_json,'$.payload.request_event_id')=req.id OR json_extract(resp.payload_json,'$.payload.request_event_ref')='event:'||req.id OR json_extract(resp.payload_json,'$.payload.request_event_ref')='event:'||req.handle)) AND NOT EXISTS (SELECT 1 FROM events withdrawn WHERE withdrawn.type='human_attention_withdrawn' AND withdrawn.trashed_at IS NULL AND (json_extract(withdrawn.payload_json,'$.payload.request_event_id')=req.id OR json_extract(withdrawn.payload_json,'$.payload.request_event_ref')='event:'||req.id OR json_extract(withdrawn.payload_json,'$.payload.request_event_ref')='event:'||req.handle))), ranked AS (SELECT id,count(*) OVER(PARTITION BY target) AS total,row_number() OVER(PARTITION BY target ORDER BY anx_timestamp_key(ts),id) AS n FROM candidates WHERE target IS NOT NULL)
 SELECT req.id,req.ts,COALESCE(json_extract(req.payload_json,'$.summary'),''),req.payload_json,
		COALESCE((SELECT di.id FROM derived_inbox_items di WHERE di.source_event_id=req.id AND di.category IN ('ask','review','escalate') ORDER BY di.id LIMIT 1),''),
		COALESCE((SELECT di.data_json FROM derived_inbox_items di WHERE di.source_event_id=req.id AND di.category IN ('ask','review','escalate') ORDER BY di.id LIMIT 1),''),ranked.total FROM ranked JOIN events req ON req.id=ranked.id WHERE ranked.n=1 ORDER BY anx_timestamp_key(req.ts),req.id`
		args = append(args, ids, identities)
	}
	rows, e := resourceaccess.NewDB(s.DB).QueryContext(ctx, query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []OpenAsk{}
	for rows.Next() {
		var id, at, summary, raw, inboxID, inboxRaw string
		total := 1
		scan := []any{&id, &at, &summary, &raw, &inboxID, &inboxRaw}
		if limit > 0 {
			scan = append(scan, &total)
		}
		if e = rows.Scan(scan...); e != nil {
			return nil, e
		}
		var wrapped map[string]any
		if json.Unmarshal([]byte(raw), &wrapped) != nil {
			continue
		}
		p, ok := wrapped["payload"].(map[string]any)
		if !ok {
			continue
		}
		var inbox map[string]any
		if inboxRaw != "" {
			_ = json.Unmarshal([]byte(inboxRaw), &inbox)
		}
		ask := OpenAsk{Total: total, ID: id, InboxItemID: stringPtr(inboxID), CreatedAt: at,
			Kind: str(p["kind"]), Delivery: str(p["delivery"]), SubjectRef: stringPtr(str(p["subject_ref"])),
			SubjectTitle: str(p["subject_title"]), RequesterActorID: str(p["requester_actor_id"]),
			RequesterAgentID: stringPtr(str(p["requester_agent_id"]))}
		ask.Title = str(p["title"])
		if ask.Title == "" {
			ask.Title = str(inbox["title"])
		}
		if ask.Title == "" {
			ask.Title = ask.SubjectTitle
		}
		if ask.Title == "" {
			ask.Title = summary
		}
		if ask.Title == "" {
			ask.Title = "Open ask"
		}
		ask.Severity = stringPtr(str(p["severity"]))
		if ask.Severity == nil {
			ask.Severity = stringPtr(str(inbox["severity"]))
		}
		out = append(out, ask)
	}
	return out, rows.Err()
}
func (s *Store) AgentDetail(ctx context.Context, id string, now time.Time) (Detail, error) {
	identity, e := s.Identities.ResolveAgent(ctx, strings.TrimPrefix(id, "actor:"))
	if e != nil {
		return Detail{}, e
	}
	summaries, _, e := s.enrichRoster(ctx, now, []Identity{identity}, 1, false, false, false)
	if e != nil {
		return Detail{}, e
	}
	d := Detail{Agent: summaries[0]}
	d.RecentCards = []map[string]any{}
	d.RecentRuns = []Run{}
	d.OpenAsks = []OpenAsk{}
	d.RecentNotes = []map[string]any{}
	runs, _, e := s.ListRuns(ctx, Filter{AgentID: d.Agent.ID, Limit: 50})
	if e != nil {
		return d, e
	}
	d.RecentRuns = runs
	asks, e := s.openAsks(ctx)
	if e != nil {
		return d, e
	}
	for _, v := range asks {
		if value(v.RequesterAgentID) == d.Agent.ID || v.RequesterActorID == d.Agent.ActorID {
			d.OpenAsks = append(d.OpenAsks, v)
		}
	}
	rows, e := resourceaccess.NewDB(s.DB).QueryContext(ctx, `SELECT text,observed_at,card_ref FROM agent_progress_notes WHERE agent_id=? ORDER BY observed_at DESC LIMIT 50`, d.Agent.ID)
	if e != nil {
		return d, e
	}
	for rows.Next() {
		var text, at string
		var card sql.NullString
		if e = rows.Scan(&text, &at, &card); e != nil {
			rows.Close()
			return d, e
		}
		d.RecentNotes = append(d.RecentNotes, map[string]any{"text": text, "at": at, "card_ref": ptr(card)})
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return d, e
	}
	if d.Agent.CurrentCardRef != nil {
		var id, title, handle string
		e = resourceaccess.NewDB(s.DB).QueryRowContext(ctx, `SELECT id,title,handle FROM cards WHERE handle=? OR id=?`, strings.TrimPrefix(*d.Agent.CurrentCardRef, "card:"), strings.TrimPrefix(*d.Agent.CurrentCardRef, "card:")).Scan(&id, &title, &handle)
		if e == nil {
			d.RecentCards = append(d.RecentCards, map[string]any{"id": id, "ref": "card:" + handle, "handle": handle, "title": title})
		} else if !errors.Is(e, sql.ErrNoRows) {
			return d, e
		}
	}
	return d, nil
}

// One indexed open-ask existence seek per admitted actor. No historical window
// or workspace inbox is materialized to compute the collection's stuck state.
func (s *Store) collectionAsks(ctx context.Context, actors []string) ([]OpenAsk, error) {
	raw, _ := json.Marshal(actors)
	rows, err := resourceaccess.NewDB(s.DB).QueryContext(ctx, `SELECT j.value,EXISTS(SELECT 1 FROM brief_asks a JOIN events e ON e.id=a.ask_id JOIN threads t ON t.id=e.thread_id WHERE a.requester IN (j.value,'actor:'||j.value) AND a.state='open' AND COALESCE(e.trashed_at,'')='' LIMIT 1) FROM json_each(?) j`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OpenAsk{}
	for rows.Next() {
		var actor string
		var yes bool
		if err = rows.Scan(&actor, &yes); err != nil {
			return nil, err
		}
		if yes {
			out = append(out, OpenAsk{Total: 1, RequesterActorID: actor})
		}
	}
	return out, rows.Err()
}
