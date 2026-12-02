package primitives

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

type privateShadowPrincipal struct {
	scope                 AccessScope
	name                  string
	trusted               bool
	owner, placement, pin bool
}

type privateShadowActor struct {
	owner, placement, pin bool
}

func privateShadowPrincipals(ctx context.Context, db *sql.DB) ([]privateShadowPrincipal, error) {
	rows, err := db.QueryContext(ctx, `
SELECT actor,max(owner),max(placement),max(pin)
FROM (
  SELECT id actor,0 owner,0 placement,0 pin FROM main.actors
  UNION ALL SELECT actor_id,0,0,0 FROM main.agents
  UNION ALL SELECT owner,1,0,0 FROM shadow.ra_private_roots WHERE unconditional=0 AND typeof(owner)='text'
  UNION ALL SELECT owner,1,0,0 FROM main.resource_access_admission_root_owners WHERE unconditional=0 AND typeof(owner)='text'
  UNION ALL SELECT DISTINCT owner,1,0,0 FROM main.resource_access_admission_owners
  WHERE ledger=`+admissionLedgerSQL+` AND unconditional=0 AND typeof(owner)='text'
  UNION ALL SELECT for_actor,0,1,0 FROM main.attention_placements
  UNION ALL SELECT principal_id,0,0,1 FROM main.dashboard_pins
) GROUP BY actor`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	actors := map[string]privateShadowActor{"": {}}
	for rows.Next() {
		var actor string
		var roles privateShadowActor
		if err := rows.Scan(&actor, &roles.owner, &roles.placement, &roles.pin); err != nil {
			return nil, err
		}
		actors[actor] = roles
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	stranger := "shadow-unrelated-actor"
	for {
		if _, exists := actors[stranger]; !exists {
			break
		}
		stranger += "-"
	}
	actors[stranger] = privateShadowActor{}
	ids := make([]string, 0, len(actors))
	for actor := range actors {
		ids = append(ids, actor)
	}
	sort.Strings(ids)

	principals := []privateShadowPrincipal{{name: "trusted/unrestricted", trusted: true}}
	for _, actor := range ids {
		for _, admin := range []bool{false, true} {
			modes := []bool{false}
			if actor != "" {
				modes = append(modes, true)
			}
			for _, selectedPM := range modes {
				scope := AccessScope{ActorID: actor, AuthAdmin: admin}
				if selectedPM {
					scope.PMActorID = actor
				}
				name := fmt.Sprintf("actor=%q admin=%t pm_self=%t", actor, admin, selectedPM)
				roles := actors[actor]
				principals = append(principals, privateShadowPrincipal{
					scope: scope, name: name, owner: roles.owner, placement: roles.placement, pin: roles.pin,
				})
			}
		}
	}
	return principals, nil
}

// Owner tests only compare equality, and PM-self ignores conditional roots.
// Actor equality is otherwise used by placements and dashboard pins.
type privateShadowScopeClass struct {
	actor                    string
	anonymous, admin, pmSelf bool
}

func (p privateShadowPrincipal) equivalenceClass() privateShadowScopeClass {
	c := privateShadowScopeClass{
		anonymous: p.scope.ActorID == "", admin: p.scope.AuthAdmin,
		pmSelf: p.scope.ActorID != "" && p.scope.ActorID == p.scope.PMActorID,
	}
	if (p.owner && !c.pmSelf) || (p.placement && !c.admin) || p.pin {
		c.actor = p.scope.ActorID
	}
	return c
}

type privateShadowRelation struct {
	kind, table, keys string
}

// Each stored relation is enumerated before applying scope. Include compound
// physical keys where multiple business rows can share a privacy vertex.
func privateShadowRelations() []privateShadowRelation {
	inventory := append([]resourceaccess.OwnershipSource{}, resourceaccess.OwnershipSources...)
	inventory = append(inventory, resourceaccess.FilterOwnershipSources()...)
	var relations []privateShadowRelation
	for _, source := range inventory {
		id := source.ID
		if source.Kind == "brief_progress" {
			id = "card_id"
		}
		relations = append(relations, privateShadowRelation{source.Kind, source.Table, id})
	}
	relations = append(relations,
		privateShadowRelation{"agent_presence", "agent_presence", "agent_id"},
		privateShadowRelation{"agent_progress_note", "agent_progress_notes", "id"},
		privateShadowRelation{"access_request", "access_requests", "id"},
		privateShadowRelation{"ask_delivery_attempt", "ask_delivery_attempts", "delivery_id,attempt"},
		privateShadowRelation{"ask_presentation_head", "ask_presentation_heads", "ask_id"},
		privateShadowRelation{"ask_subject", "ask_subjects", "ask_id"},
		privateShadowRelation{"ask_subject_close", "ask_subject_close_queue", "card_id"},
		privateShadowRelation{"board_projection", "derived_board_views", "board_id"},
		privateShadowRelation{"brief_ask", "brief_asks", "ask_id"},
		privateShadowRelation{"brief_ask_block", "brief_ask_blocks", "ask_id,ref"},
		privateShadowRelation{"brief_dirty", "brief_dirty", "card_id"},
		privateShadowRelation{"brief_loop", "brief_loop_facts", "card_id"},
		privateShadowRelation{"brief_note", "brief_notes", "event_id"},
		privateShadowRelation{"brief_plan_ref", "brief_plan_refs", "card_id,ref"},
		privateShadowRelation{"card_lease", "card_leases", "card_id"},
		privateShadowRelation{"dashboard_pin", "dashboard_pins", "principal_id,position"},
		privateShadowRelation{"handle_alias", "resource_handle_aliases", "resource_type,alias_handle"},
		privateShadowRelation{"human_attention_claim", "human_attention_response_claims", "request_event_id"},
		privateShadowRelation{"human_attention_batch_claim", "human_attention_batch_response_claims", "batch_id"},
		privateShadowRelation{"idempotency_replay", "idempotency_replays", "scope,actor_id,request_key"},
		privateShadowRelation{"inbox_live", "scope_inbox_live", "id"},
		privateShadowRelation{"pm", "pm_records", "kind,id"},
		privateShadowRelation{"ref_edge", "ref_edges", "source_type,source_id,target_type,target_id,edge_type"},
		privateShadowRelation{"series_daily", "series_daily", "series,labels,day"},
		privateShadowRelation{"series_labels", "series_labels", "series,labels"},
		privateShadowRelation{"series_live_daily", "series_live_daily", "series,labels,day"},
		privateShadowRelation{"series_point", "series_points", "series,labels,ts"},
		privateShadowRelation{"topic_dirty", "derived_topic_dirty_queue", "thread_id"},
		privateShadowRelation{"topic_projection", "derived_topic_views", "thread_id"},
		privateShadowRelation{"topic_projection_status", "topic_projection_refresh_status", "thread_id"},
		privateShadowRelation{"watcher_health", "watcher_health", "alarm_key"},
		privateShadowRelation{"work_tracking", "work_tracking", "card_id"},
		privateShadowRelation{"workspace_dashboard", "workspace_dashboard", "singleton"},
	)
	sort.Slice(relations, func(i, j int) bool { return relations[i].kind < relations[j].kind })
	return relations
}

type privateShadowReader struct {
	names []string
	old   context.Context
	new   context.Context
}

func privateShadowReaders(ctx context.Context, principals []privateShadowPrincipal, candidates, grouped bool) []privateShadowReader {
	readers := make([]privateShadowReader, 0, len(principals))
	classes := map[privateShadowScopeClass]int{}
	for _, p := range principals {
		if grouped && !p.trusted {
			class := p.equivalenceClass()
			if i, ok := classes[class]; ok {
				readers[i].names = append(readers[i].names, p.name)
				continue
			}
			classes[class] = len(readers)
		}
		reader := privateShadowReader{names: []string{p.name}, old: ctx, new: ctx}
		if !p.trusted {
			reader.old = WithAccessScope(ctx, p.scope)
			if candidates {
				reader.old = WithRequestAccessScope(ctx, p.scope)
			}
			scopeCtx := WithAccessScope(ctx, p.scope)
			replace := privateShadowReadReplacer(p.scope)
			reader.new = resourceaccess.WithPolicy(scopeCtx, resourceaccess.Policy{
				Read: func(q string) string { return privateShadowReadSQL(scopeCtx, q, candidates, replace) },
			})
		}
		readers = append(readers, reader)
	}
	return readers
}

func privateShadowReadReplacer(scope AccessScope) *strings.Replacer {
	active := "(EXISTS(SELECT 1 FROM shadow.ra_private_roots r WHERE " + candidateRootConstraintSQL(scope, "r") + "))"
	denied := `_anx_denied(kind,id) AS MATERIALIZED (SELECT DISTINCT r.kind,r.id FROM shadow.ra_private_closure r WHERE ` +
		candidateRootConstraintSQL(scope, "r") + `)`

	return strings.NewReplacer(
		admissionLedgerCTE(scope), `_anx_admission_ledger(ledger,active) AS MATERIALIZED (SELECT 2,`+active+`)`,
		ownershipClosure("_anx_denied", deniedRootSQL(scope), false), denied,
		ownershipRefs("_anx_resource_refs", "_anx_denied"), `_anx_resource_refs(kind,id,ref) AS MATERIALIZED (
SELECT s.kind,s.id,s.ref FROM shadow.ra_private_selector_spellings s JOIN _anx_denied d ON d.kind=s.kind AND d.id=s.id WHERE s.is_ref=1)`,
		`SELECT DISTINCT j.value FROM _anx_resource_refs r JOIN json_each(json_array(CASE WHEN r.kind='external_key' OR r.kind='card' AND (r.ref LIKE 'http://%' OR r.ref LIKE 'https://%') THEN r.ref ELSE r.kind||':'||r.ref END,CASE WHEN r.kind='document' THEN 'doc:'||r.ref END)) j WHERE j.value IS NOT NULL`,
		`SELECT DISTINCT ref FROM _anx_resource_refs`,
		"r.ledger=(SELECT ledger FROM _anx_admission_ledger) AND ", "",
		"main.resource_access_admission_owners", "shadow.ra_private_closure",
		"main.resource_access_admission_spellings", "shadow.ra_private_selector_spellings",
		"main.resource_access_admission_prose_prefixes", "shadow.ra_private_prose_prefixes",
	)
}

// Reuse the shipped relation compiler for row-specific conditions. Replace
// only its authorization inputs, leaving keys, joins and predicates in place.
func privateShadowReadSQL(ctx context.Context, query string, candidates bool, replace *strings.Replacer) string {
	var snapshot *denialSnapshot
	if candidates {
		snapshot = &denialSnapshot{candidates: true}
	}
	scoped, _ := scopedReadSnapshotQuery(ctx, query, snapshot, false)
	scoped = replace.Replace(scoped)
	// The unknown-series marker is irrecoverable durable history shared by
	// both models, independent of the raw edge and owner indexes.
	check := strings.ReplaceAll(scoped, "main.resource_access_series_unknown", "")
	if scoped == query || strings.Contains(check, "main.resource_access_") {
		return "SELECT * FROM _private_shadow_unreplaced_policy"
	}
	return scoped
}

type privateShadowCounts struct {
	resources, decisions, evaluated, mismatches int64
}

type privateShadowReport interface {
	count(string, privateShadowCounts) error
	mismatch(kind, id, principal string, old, new bool) error
}

const privateShadowMatrixChunk = 512

func comparePrivateShadow(ctx context.Context, db *sql.DB, readers []privateShadowReader, relations []privateShadowRelation, report privateShadowReport) (privateShadowCounts, error) {
	var total privateShadowCounts
	scoped := resourceaccess.NewDB(db)
	for _, relation := range relations {
		var count privateShadowCounts
		exists := true
		var err error
		if relation.table == "pm_records" {
			exists, err = privateShadowHasPM(ctx, db)
			if err != nil {
				return total, err
			}
		}
		if exists {
			count, err = comparePrivateShadowRelation(ctx, db, scoped, readers, relation, report)
			if err != nil {
				return total, fmt.Errorf("compare %s (%s): %w", relation.kind, relation.table, err)
			}
			var physical int64
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM main."+relation.table).Scan(&physical); err != nil {
				return total, err
			}
			if count.resources != physical {
				return total, fmt.Errorf("%s: enumerated %d of %d stored rows", relation.kind, count.resources, physical)
			}
		}
		if err := report.count(relation.kind, count); err != nil {
			return total, err
		}
		total.resources += count.resources
		total.decisions += count.decisions
		total.evaluated += count.evaluated
		total.mismatches += count.mismatches
	}
	return total, report.count("TOTAL", total)
}

type privateShadowRowQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func comparePrivateShadowRelation(ctx context.Context, db *sql.DB, scoped *resourceaccess.DB, readers []privateShadowReader, relation privateShadowRelation, report privateShadowReport) (privateShadowCounts, error) {
	var count privateShadowCounts
	var last []any
	width := strings.Count(relation.keys, ",") + 1
	bound := func(op string) string {
		if width == 1 {
			return relation.keys + op + "?"
		}
		return "(" + relation.keys + ")" + op + "(" + strings.TrimSuffix(strings.Repeat("?,", width), ",") + ")"
	}
	for {
		physical := "SELECT " + relation.keys + " FROM main." + relation.table
		clause := " WHERE "
		if last != nil {
			clause += bound(">") + " AND "
			physical += " WHERE " + bound(">")
		}
		page, err := privateShadowKeys(ctx, db, width, physical+" ORDER BY "+relation.keys+fmt.Sprintf(" LIMIT %d", privateShadowMatrixChunk), last)
		if err != nil || len(page) == 0 {
			return count, err
		}
		keys := make([]privateShadowRowKey, len(page))
		for i, row := range page {
			keys[i] = privateShadowKey(row)
			if i > 0 && keys[i] == keys[i-1] {
				return count, fmt.Errorf("duplicate comparison key")
			}
		}
		if err := privateShadowComparePage(ctx, scoped, readers, relation, report, width, clause+bound("<="), append(last, page[len(page)-1]...), keys, &count); err != nil {
			return count, err
		}
		last = page[len(page)-1]
		if len(page) < privateShadowMatrixChunk {
			return count, nil
		}
	}
}

func privateShadowComparePage(ctx context.Context, scoped *resourceaccess.DB, readers []privateShadowReader, relation privateShadowRelation, report privateShadowReport, width int, clause string, args []any, keys []privateShadowRowKey, count *privateShadowCounts) error {
	query := "SELECT " + relation.keys + " FROM " + relation.table + clause
	count.resources += int64(len(keys))
	for _, reader := range readers {
		oldRows, err := privateShadowKeys(reader.old, scoped, width, query, args)
		if err != nil {
			return fmt.Errorf("old %s: %w", reader.names[0], err)
		}
		newRows, err := privateShadowKeys(reader.new, scoped, width, query, args)
		if err != nil {
			return fmt.Errorf("shadow %s: %w", reader.names[0], err)
		}
		old, newDecision := privateShadowKeySet(oldRows), privateShadowKeySet(newRows)
		for _, key := range keys {
			a, b := old[key.encoded], newDecision[key.encoded]
			count.decisions += int64(len(reader.names))
			count.evaluated++
			if a != b {
				count.mismatches += int64(len(reader.names))
				for _, name := range reader.names {
					if err := report.mismatch(relation.kind, key.display, name, a, b); err != nil {
						return err
					}
				}
			}
			delete(old, key.encoded)
			delete(newDecision, key.encoded)
		}
		if len(old) != 0 || len(newDecision) != 0 {
			return fmt.Errorf("scoped query returned rows outside the physical page")
		}
	}
	return ctx.Err()
}

func privateShadowKeys(ctx context.Context, q privateShadowRowQuery, width int, query string, args []any) ([][]any, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result [][]any
	for rows.Next() {
		values, dest := make([]any, width), make([]any, width)
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for _, value := range values {
			if value == nil {
				return nil, fmt.Errorf("NULL in comparison key")
			}
		}
		result = append(result, values)
	}
	return result, rows.Err()
}

type privateShadowRowKey struct{ encoded, display string }

func privateShadowKey(row []any) privateShadowRowKey {
	fields := make([]string, len(row))
	for i, value := range row {
		switch value := value.(type) {
		case string:
			fields[i] = "text:" + hex.EncodeToString([]byte(value))
		case []byte:
			fields[i] = "blob:" + hex.EncodeToString(value)
		default:
			fields[i] = fmt.Sprintf("%T:%v", value, value)
		}
	}
	encoded := strings.Join(fields, ",")
	if len(row) == 1 {
		if value, ok := row[0].(string); ok {
			return privateShadowRowKey{encoded, value}
		}
	}
	display, _ := json.Marshal(row)
	return privateShadowRowKey{encoded, string(display)}
}

func privateShadowKeySet(rows [][]any) map[string]bool {
	keys := make(map[string]bool, len(rows))
	for _, row := range rows {
		keys[privateShadowKey(row).encoded] = true
	}
	return keys
}
