// Threaded inbox routes: GET/POST /inbox/threads, GET /inbox/threads/{id},
// POST /inbox/threads/{id}/{reply|decide|resolve|reopen|snooze|read|reroute|fork}
// and GET/PUT /inbox/settings. Per-request cost: one bounded unsnooze probe,
// at most six indexed page seeks (each LIMIT <= 101), four capped counts
// (<= 1000 rows each), one bounded roster (<= 100 agents) and batched
// page lookups. Detail reads add one timeline seek (<= 200 entries).

package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-core/internal/commandcenter"
	"agent-nexus-core/internal/primitives"
)

var inboxThreadActions = map[string]bool{"reply": true, "decide": true, "resolve": true, "reopen": true, "snooze": true, "read": true, "reroute": true, "fork": true}

func registerInboxThreadRoutes(registerRoute func(string, routeAccessClassifier, http.HandlerFunc), opts handlerOptions) {
	timedRoute := func(pattern string, classify routeAccessClassifier, handler http.HandlerFunc) {
		registerRoute(pattern, classify, func(w http.ResponseWriter, r *http.Request) {
			var finish func()
			w, r, finish = timeInboxRequest(w, r)
			defer finish()
			handler(w, r)
		})
	}
	timedRoute("/inbox/threads", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationNone, supported: true}
		case http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleListInboxThreads(w, r, opts)
		case http.MethodPost:
			handleComposeInboxThread(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and POST are supported")
		}
	})
	timedRoute("/inbox/threads/", func(r *http.Request) routeAccessRequirement {
		id, action := splitInboxThreadPath(r.URL.Path)
		switch {
		case id == "":
			return routeAccessRequirement{}
		case action == "" && r.Method == http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationNone, supported: true}
		case inboxThreadActions[action] && r.Method == http.MethodPost:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) {
		id, action := splitInboxThreadPath(r.URL.Path)
		switch {
		case id == "" || (action != "" && !inboxThreadActions[action]):
			writeError(w, http.StatusNotFound, "not_found", "endpoint not found")
		case action == "" && r.Method == http.MethodGet:
			handleGetInboxThread(w, r, opts, id)
		case action != "" && r.Method == http.MethodPost:
			handleInboxThreadAction(w, r, opts, id, action)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method is not supported")
		}
	})
	registerRoute("/inbox/settings", func(r *http.Request) routeAccessRequirement {
		switch r.Method {
		case http.MethodGet:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationNone, supported: true}
		case http.MethodPut:
			return routeAccessRequirement{bucket: routeAccessWorkspaceBusiness, mutation: routeMutationBusiness, supported: true}
		}
		return routeAccessRequirement{}
	}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleGetInboxSettings(w, r, opts)
		case http.MethodPut:
			handlePutInboxSettings(w, r, opts)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and PUT are supported")
		}
	})
}

// splitInboxThreadPath returns the thread id (without a thread: prefix) and
// the action segment of /inbox/threads/{id}[/{action}].
func splitInboxThreadPath(path string) (string, string) {
	rest := strings.TrimPrefix(path, "/inbox/threads/")
	parts := strings.Split(rest, "/")
	if len(parts) > 2 || parts[0] == "" {
		return "", ""
	}
	id := strings.TrimPrefix(parts[0], "thread:")
	if len(parts) == 2 {
		if parts[1] == "" {
			return "", ""
		}
		return id, parts[1]
	}
	return id, ""
}

func inboxReader(r *http.Request) string {
	if principal, ok := cachedAuthenticatedPrincipal(r); ok && principal != nil {
		return principal.ActorID
	}
	return ""
}

func writeInboxThreadError(w http.ResponseWriter, r *http.Request, err error, message string) {
	switch {
	case errors.Is(err, primitives.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "inbox thread not found")
	case errors.Is(err, primitives.ErrInboxThreadReplayConflict):
		writeError(w, http.StatusConflict, "idempotency_conflict", "request_key was used for another request")
	case errors.Is(err, primitives.ErrInvalidInboxThread), errors.Is(err, primitives.ErrInvalidWorkRequest):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case writePrimitiveQuotaViolationError(w, err):
	default:
		writeInternalError(w, r, err, message)
	}
}

func handleListInboxThreads(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	store, ok := requireInboxThreadStore(w, opts)
	if !ok {
		return
	}
	query := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeError(w, http.StatusBadRequest, "invalid_request", "limit must be between 1 and 100")
			return
		}
		limit = n
	}
	var picker *inboxPicker
	if query.Get("agents") == "all" {
		picker = &inboxPicker{q: strings.TrimSpace(query.Get("agent_q"))}
		if utf8.RuneCountInString(picker.q) > commandcenter.RecipientRosterQueryMax {
			writeError(w, http.StatusBadRequest, "invalid_request", "agent_q must be at most 100 characters")
			return
		}
	}
	now := time.Now().UTC()
	// Expired snoozes return to the inbox before the read. A failure (for
	// example a read-only workspace) leaves them for the next writer.
	endUnsnooze := primitives.InboxPhase(r.Context(), "unsnooze")
	_, _ = store.UnsnoozeDueInboxThreads(r.Context(), now)
	endUnsnooze()
	reader := inboxReader(r)
	endList := primitives.InboxPhase(r.Context(), "list")
	filter := primitives.InboxThreadListFilter{
		ReaderActorID: reader, Mailbox: query.Get("mailbox"), Query: query.Get("q"), Filter: query.Get("filter"),
		SubjectRef: query.Get("subject_ref"), Limit: limit, Cursor: query.Get("cursor"),
	}
	threads, next, err := store.ListInboxThreads(r.Context(), filter)
	endList()
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to list inbox threads")
		return
	}
	endCounts := primitives.InboxPhase(r.Context(), "counts")
	counts, waitingByOwner, err := store.CountInboxThreads(r.Context(), reader)
	endCounts()
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to count inbox threads")
		return
	}
	// A human's inbox also lists proposed operating rulings as ruling:<id>
	// threads (see inbox_threads_rulings.go).
	dbThreads, rulings, backed := threads, map[string]primitives.OperatingRuling{}, map[string]primitives.OperatingRuling{}
	if rs, ok := inboxRulingsForReader(r, opts); ok {
		endRulings := primitives.InboxPhase(r.Context(), "rulings")
		page, err := loadInboxRulingPage(r.Context(), rs, store, filter, threads, next, limit)
		endRulings()
		if err != nil {
			writeInboxThreadError(w, r, err, "failed to list ruling proposals")
			return
		}
		threads, next, rulings, backed = page.threads, page.next, page.rulings, page.backed
		counts["inbox"] = min(counts["inbox"]+page.count, primitives.InboxThreadCountCap)
	}
	endSettings := primitives.InboxPhase(r.Context(), "settings")
	settings, err := store.GetInboxSettings(r.Context())
	endSettings()
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read inbox settings")
		return
	}
	// Liveness is read for the agents this page names (and waiting-thread
	// owners), never the whole workspace roster; agents=all asks for the
	// bounded collection roster a recipient picker needs.
	endRoster := primitives.InboxPhase(r.Context(), "roster")
	actorIDs := inboxPageActors(threads, settings.DefaultRecipientActorID)
	for owner := range waitingByOwner {
		actorIDs = append(actorIDs, owner)
	}
	roster := loadInboxRoster(r.Context(), opts, now, actorIDs, picker)
	if picker != nil {
		// The picker roster may omit page agents beyond its first 100.
		for id, a := range loadInboxRoster(r.Context(), opts, now, actorIDs, nil).byActor {
			if _, ok := roster.byActor[id]; !ok {
				roster.byActor[id] = a
			}
		}
	}
	endRoster()
	counts["waiting_active"] = roster.waitingActive(waitingByOwner)
	endSummaries := primitives.InboxPhase(r.Context(), "summaries")
	summaryThreads := inboxRulingSummaryThreads(dbThreads, inboxRulingPage{threads: threads, backed: backed})
	sc := newInboxSummaryContext(r.Context(), opts, store, reader, summaryThreads, roster, now)
	if len(rulings) > 0 {
		creators := []string{}
		for _, ruling := range rulings {
			creators = append(creators, stripActorID(ruling.CreatedBy))
		}
		sc.roster.loadNames(r.Context(), opts, creators)
	}
	out := make([]map[string]any, 0, len(threads))
	for _, st := range threads {
		if ruling, ok := rulings[st.ThreadID]; ok {
			out = append(out, inboxRulingSummary(sc, ruling, st))
			continue
		}
		if ruling, ok := backed[st.ThreadID]; ok {
			out = append(out, inboxRulingBackedSummary(sc, ruling, st))
			continue
		}
		out = append(out, sc.summary(st))
	}
	endSummaries()
	defer primitives.InboxPhase(r.Context(), "encode")()
	body := map[string]any{
		"threads": out, "counts": counts, "default_recipient_actor_id": settings.DefaultRecipientActorID,
		"agents": roster.recipients(), "next_cursor": next,
	}
	if picker != nil {
		body["agents_total"], body["agents_truncated"] = roster.total, roster.truncated
	}
	writeJSON(w, http.StatusOK, body)
}

func handleGetInboxThread(w http.ResponseWriter, r *http.Request, opts handlerOptions, threadID string) {
	if isInboxRulingThread(threadID) {
		handleGetInboxRulingThread(w, r, opts, threadID)
		return
	}
	store, ok := requireInboxThreadStore(w, opts)
	if !ok {
		return
	}
	end := primitives.InboxPhase(r.Context(), "hydrate")
	detail, err := loadInboxThreadDetail(r.Context(), opts, store, inboxReader(r), threadID)
	end()
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read inbox thread")
		return
	}
	defer primitives.InboxPhase(r.Context(), "encode")()
	writeJSON(w, http.StatusOK, detail)
}

// loadInboxThreadDetail builds InboxThreadDetail for one visible thread.
func loadInboxThreadDetail(ctx context.Context, opts handlerOptions, store inboxThreadStore, reader, threadID string) (map[string]any, error) {
	end := primitives.InboxPhase(ctx, "detail_visibility")
	st, err := store.GetInboxThreadReadable(ctx, threadID, reader)
	end()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	end = primitives.InboxPhase(ctx, "timeline")
	rows, err := store.InboxThreadTimeline(ctx, st.ThreadID)
	end()
	if err != nil {
		return nil, err
	}
	settings, err := store.GetInboxSettings(ctx)
	if err != nil {
		return nil, err
	}
	roster := loadInboxRoster(ctx, opts, now, append(inboxPageActors([]primitives.InboxThreadState{st}, settings.DefaultRecipientActorID), st.Participants...), nil)
	people := []string{}
	for _, row := range rows {
		people = append(people, row.ActorID, anyString(row.Payload["to_actor_id"]))
	}
	roster.loadNames(ctx, opts, people)
	sc := newInboxSummaryContext(ctx, opts, store, reader, []primitives.InboxThreadState{st}, roster, now)
	children, err := store.ListInboxThreadLinks(ctx, reader, st.ThreadID, "", st.ThreadID, 20)
	if err != nil {
		return nil, err
	}
	participants := []map[string]any{}
	for _, id := range st.Participants {
		participants = append(participants, sc.roster.actor(id))
	}
	var resolvedBy any
	if st.ResolvedBy != "" {
		resolvedBy = sc.roster.actor(st.ResolvedBy)
	}
	subjectContext, err := loadInboxSubjectContext(ctx, store, reader, st)
	if err != nil {
		return nil, err
	}
	var blockRefs []string
	for _, row := range rows {
		if row.Kind == "proposal" {
			blockRefs = append(blockRefs, stringSliceAny(row.Payload["blocks"])...)
		}
	}
	cards, err := store.InboxCardSubjects(ctx, blockRefs)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"thread": sc.summary(st), "participants": participants, "summary_text": st.SummaryText, "resolved_at": st.ResolvedAt,
		"resolved_by": resolvedBy, "child_threads": inboxLinks(children), "entries": inboxTimelineEntries(rows, sc.roster, cards),
		"context": subjectContext, "agents": sc.roster.recipients(),
	}, nil
}

func inboxLinks(links []primitives.InboxThreadLink) []map[string]any {
	out := make([]map[string]any, 0, len(links))
	for _, l := range links {
		out = append(out, map[string]any{"thread_id": l.ThreadID, "ref": "thread:" + l.ThreadID, "subject": l.Subject, "mailbox": l.Mailbox})
	}
	return out
}

// loadInboxSubjectContext reads the linked card (primary key), its newest 10
// other threads, and at most 10 active standing rulings that apply to the
// thread's owner agent (or to every requester).
func loadInboxSubjectContext(ctx context.Context, store inboxThreadStore, reader string, st primitives.InboxThreadState) (any, error) {
	if st.SubjectRef == "" {
		return nil, nil
	}
	card, found, err := store.InboxSubjectCardContext(ctx, st.SubjectRef)
	if err != nil {
		return nil, err
	}
	siblings, err := store.ListInboxThreadLinks(ctx, reader, "", st.SubjectRef, st.ThreadID, 10)
	if err != nil {
		return nil, err
	}
	rulings := []map[string]any{}
	if all, err := store.StandingRulings(ctx, false); err == nil {
		owner := strings.TrimPrefix(st.OwnerAgentActorID, "actor:")
		for _, ruling := range all {
			requester := strings.TrimPrefix(ruling.Requester, "actor:")
			if requester != "" && requester != owner {
				continue
			}
			rulings = append(rulings, ruling.JSON())
			if len(rulings) == 10 {
				break
			}
		}
	}
	out := map[string]any{"ref": st.SubjectRef, "title": st.SubjectRef, "state": "", "owner": "", "promise": "", "progress": nil,
		"evidence": []string{}, "sibling_threads": inboxLinks(siblings), "standing_rulings": rulings}
	if found {
		out["ref"], out["title"], out["state"], out["owner"], out["promise"] = card.Ref, card.Title, card.State, card.Owner, card.Promise
		if card.ProgressTotal > 0 {
			out["progress"] = map[string]any{"done": card.ProgressDone, "total": card.ProgressTotal}
		}
	}
	return out, nil
}

func handleGetInboxSettings(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	store, ok := requireInboxThreadStore(w, opts)
	if !ok {
		return
	}
	settings, err := store.GetInboxSettings(r.Context())
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to read inbox settings")
		return
	}
	writeJSON(w, http.StatusOK, inboxSettingsPayload(settings))
}

func inboxSettingsPayload(settings primitives.InboxSettings) map[string]any {
	var recipient any
	if settings.DefaultRecipientActorID != "" {
		recipient = settings.DefaultRecipientActorID
	}
	return map[string]any{"default_recipient_actor_id": recipient, "updated_at": settings.UpdatedAt}
}

func handlePutInboxSettings(w http.ResponseWriter, r *http.Request, opts handlerOptions) {
	principal, ok := requireHumanPrincipal(w, r, opts)
	if !ok {
		return
	}
	store, ok := requireInboxThreadStore(w, opts)
	if !ok {
		return
	}
	var req struct {
		DefaultRecipientActorID *string `json:"default_recipient_actor_id"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	recipient := ""
	if req.DefaultRecipientActorID != nil {
		recipient = strings.TrimSpace(*req.DefaultRecipientActorID)
	}
	if recipient != "" {
		target, ok := resolveInboxAgent(r.Context(), opts, recipient)
		if !ok {
			writeError(w, http.StatusBadRequest, "invalid_request", "default_recipient_actor_id must be a registered agent")
			return
		}
		recipient = target.ActorID
	}
	settings, err := store.PutInboxSettings(r.Context(), principal.ActorID, recipient)
	if err != nil {
		writeInboxThreadError(w, r, err, "failed to update inbox settings")
		return
	}
	writeJSON(w, http.StatusOK, inboxSettingsPayload(settings))
}

// resolveInboxAgent finds an agent by actor id (with or without the actor:
// prefix): the bounded roster first, then the auth store.
func resolveInboxAgent(ctx context.Context, opts handlerOptions, actorID string) (primitives.InboxWakeTarget, bool) {
	actorID = strings.TrimPrefix(strings.TrimSpace(actorID), "actor:")
	if actorID == "" {
		return primitives.InboxWakeTarget{}, false
	}
	if opts.authStore != nil {
		if p, found, err := findAgentPrincipalByActorID(ctx, opts.authStore, actorID); err == nil && found && !p.Revoked && p.PrincipalKind != "human" {
			return primitives.InboxWakeTarget{ActorID: p.ActorID, Handle: p.Username}, true
		}
		return primitives.InboxWakeTarget{}, false
	}
	roster := loadInboxRoster(ctx, opts, time.Now().UTC(), []string{actorID}, nil)
	if a, ok := roster.byActor[actorID]; ok {
		return primitives.InboxWakeTarget{ActorID: a.ActorID, Handle: a.Handle}, true
	}
	return primitives.InboxWakeTarget{}, false
}
