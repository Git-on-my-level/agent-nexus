package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"agent-nexus-core/internal/cardcontent"
	"agent-nexus-core/internal/resourceaccess"
)

const privateShadowChunk = 256

type privateShadowMatcher struct {
	exact, published map[string][]denialTarget
	mentions         map[string][]privateShadowMention
}

type privateShadowMention struct {
	ref    string
	target denialTarget
}

func newPrivateShadowMatcher() *privateShadowMatcher {
	return &privateShadowMatcher{
		exact: make(map[string][]denialTarget), published: make(map[string][]denialTarget),
		mentions: make(map[string][]privateShadowMention),
	}
}

func (m *privateShadowMatcher) add(mode, spelling string, vertex denialTarget) {
	switch mode {
	case "exact":
		key := resourceaccess.AtomKey(spelling)
		m.exact[key] = append(m.exact[key], vertex)
	case "published":
		key := resourceaccess.AtomKey(spelling)
		m.published[key] = append(m.published[key], vertex)
	case "mention":
		key := resourceaccess.ReferenceMentionBucket(spelling)
		m.mentions[key] = append(m.mentions[key], privateShadowMention{spelling, vertex})
	}
}

func (m *privateShadowMatcher) hasAtoms() bool {
	return len(m.exact)+len(m.published)+len(m.mentions) != 0
}

func (m *privateShadowMatcher) match(found map[denialTarget]bool, sourceKind, atom string, external bool) {
	if atom == "" {
		return
	}
	key := resourceaccess.AtomKey(atom)
	if !external {
		for _, vertex := range m.exact[key] {
			found[vertex] = true
		}
		if len(m.mentions) != 0 && strings.HasPrefix(atom, "$anx-ref-text$") {
			for _, bucket := range resourceaccess.ReferenceMentionBuckets(atom) {
				for _, mention := range m.mentions[bucket] {
					if !found[mention.target] && resourceaccess.TextHasReference(atom, mention.ref) {
						found[mention.target] = true
					}
				}
			}
		}
		switch sourceKind {
		case "work_metadata", "work_observation", "work_evidence_record", "work_evidence_alias":
			return
		}
	}
	for _, vertex := range m.published[key] {
		found[vertex] = true
	}
}

type privateShadowField struct {
	value      string
	structured bool
	extracted  bool
	external   bool
}

type privateShadowSource struct {
	table, where, kind, id string
	fields                 []privateShadowField
	historyID              string
	manifestIndex          int
	scanKey                string
}

func privateShadowSources(hasCardUpdateManifest bool) []privateShadowSource {
	var sources []privateShadowSource
	inventory := append([]resourceaccess.OwnershipSource{}, resourceaccess.OwnershipSources...)
	inventory = append(inventory, resourceaccess.FilterOwnershipSources()...)
	for _, source := range inventory {
		s := privateShadowSource{table: source.Table, kind: source.Kind, id: "r." + source.ID, manifestIndex: -1}
		if source.Kind == resourceaccess.CardUpdateManifestSource.Kind {
			if !hasCardUpdateManifest {
				continue
			}
			s.scanKey = s.id // WITHOUT ROWID table, keyed by the content hash.
			s.fields = []privateShadowField{{
				value: `(SELECT json_group_array(CAST(` + resourceaccess.ProvedAtomBodySQL("j.value", true) +
					` AS TEXT)) FROM json_each(r.atoms_json) j)`,
				extracted: true,
			}}
			sources = append(sources, s)
			continue
		}
		for _, column := range source.Columns {
			value := "r." + column
			if hasCardUpdateManifest && source.Kind == "event" {
				switch column {
				case "payload_json":
					value = "CASE WHEN r.card_update_manifest IS NOT NULL THEN json_array(r.card_update_manifest) ELSE " + value + " END"
				case "refs_json":
					value = resourceaccess.CardUpdateManifestRefsSQL("r.")
				}
			}
			if column == "content_refs_json" {
				value = resourceaccess.ManifestSQL(value)
				s.manifestIndex = len(s.fields)
			}
			s.fields = append(s.fields, privateShadowField{value: value, structured: strings.HasSuffix(column, "_json")})
			if source.Kind == "inbox" {
				kind := map[string]string{"thread_id": "thread", "source_card_id": "card", "source_event_id": "event"}[column]
				if kind != "" {
					s.fields = append(s.fields, privateShadowField{value: "('" + kind + ":'||" + value + ")"})
				}
			}
		}
		if _, publishes := resourceaccess.ExternalKeyPublications[source.Kind]; publishes {
			s.fields = append(s.fields, privateShadowField{
				value: resourceaccess.ExternalKeyReferenceExpression(source, source.Columns, "r."), extracted: true, external: true,
			})
		}
		switch s.kind {
		case "document_revision":
			s.historyID = "r.document_id"
		case "artifact":
			s.historyID = `(SELECT CASE WHEN count(DISTINCT document_id)=1 THEN min(document_id) END FROM document_revisions WHERE artifact_id=r.id AND NOT EXISTS(SELECT 1 FROM card_revisions WHERE artifact_id=r.id))`
		}
		sources = append(sources, s)
	}

	sources = append(sources,
		privateShadowSource{table: "pm_records", kind: "pm", id: "r.id", fields: []privateShadowField{
			{value: "r.body", structured: true},
			{value: `(SELECT json_group_array(CAST(j.atom AS TEXT)) FROM json_tree(CASE WHEN json_valid(CAST(r.body AS TEXT)) THEN CAST(r.body AS TEXT) ELSE 'null' END) j WHERE j.atom IS NOT NULL)`, extracted: true},
		}},
		privateShadowSource{table: "events", kind: "brief_loop", id: `'loop-facts/'||substr(json_extract(r.payload_json,'$.subject_ref'),6)`,
			where:  `r.type='run_recorded' AND substr(json_extract(r.payload_json,'$.subject_ref'),1,5)='card:' AND EXISTS(SELECT 1 FROM cards WHERE id=substr(json_extract(r.payload_json,'$.subject_ref'),6))`,
			fields: []privateShadowField{{value: `json_array('event:'||r.id)`, extracted: true}}},
	)
	// Retained contributor provenance can survive these business rows.
	// The oracle reports decisions that depend on unavailable history.
	for _, table := range []string{"series_points", "series_daily", "series_live_daily"} {
		state := "last_state"
		if table == "series_points" {
			state = "state"
		}
		sources = append(sources, privateShadowSource{table: table, kind: "series", id: "json_array(r.series,r.labels)", fields: []privateShadowField{
			{value: "json_array(json(r.labels),r." + state + ")", structured: true},
		}})
	}
	return sources
}

func privateShadowScan(ctx context.Context, db *sql.DB, matcher *privateShadowMatcher) error {
	retained := privateShadowProvenanceComplete(ctx, db)
	hasManifest, err := privateShadowHasTable(ctx, db, resourceaccess.CardUpdateManifestSource.Table)
	if err != nil {
		return err
	}
	for _, source := range privateShadowSources(hasManifest) {
		if retained {
			// The retained atom complement already covers pruned manifests.
			source.manifestIndex = -1
		}
		if source.table == "pm_records" {
			exists, err := privateShadowHasPM(ctx, db)
			if err != nil {
				return err
			}
			if !exists {
				continue
			}
		}
		if err := privateShadowScanSource(ctx, db, source, matcher); err != nil {
			return fmt.Errorf("scan %s (%s): %w", source.table, source.kind, err)
		}
	}
	return privateShadowScanProvenance(ctx, db, matcher)
}

func privateShadowScanSource(ctx context.Context, db *sql.DB, source privateShadowSource, matcher *privateShadowMatcher) error {
	history := source.historyID
	if history == "" {
		history = "NULL"
	}
	key := source.scanKey
	if key == "" {
		key = "r.rowid"
	}
	columns := []string{key, "CAST(" + source.id + " AS TEXT)", history}
	for _, field := range source.fields {
		columns = append(columns, "CAST("+field.value+" AS BLOB)")
	}
	base := "SELECT " + strings.Join(columns, ",") + " FROM main." + source.table + " r"
	var after any
	for {
		n, err := privateShadowScanChunk(ctx, db, source, matcher, base, key, &after)
		if err != nil {
			return err
		}
		if n < privateShadowChunk {
			return nil
		}
	}
}

func privateShadowScanChunk(ctx context.Context, db *sql.DB, source privateShadowSource, matcher *privateShadowMatcher, base, key string, after *any) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var predicates []string
	var args []any
	if *after != nil {
		predicates = append(predicates, key+">?")
		args = append(args, *after)
	}
	if source.where != "" {
		predicates = append(predicates, source.where)
	}
	if len(predicates) != 0 {
		base += " WHERE " + strings.Join(predicates, " AND ")
	}
	rows, err := tx.QueryContext(ctx, base+" ORDER BY "+key+" LIMIT ?", append(args, privateShadowChunk)...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var id string
	var history sql.NullString
	fields := make([]sql.NullString, len(source.fields))
	dest := []any{after, &id, &history}
	for i := range fields {
		dest = append(dest, &fields[i])
	}
	count := 0
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return count, err
		}
		if err := privateShadowMatchRow(ctx, tx, source, matcher, id, history, fields); err != nil {
			return count, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return count, err
	}
	if err := rows.Close(); err != nil {
		return count, err
	}
	return count, tx.Commit()
}

func privateShadowMatchRow(ctx context.Context, tx *sql.Tx, source privateShadowSource, matcher *privateShadowMatcher, id string, history sql.NullString, fields []sql.NullString) error {
	found := map[denialTarget]bool{}
	for i, field := range source.fields {
		value := fields[i].String
		var atoms []string
		switch {
		case field.external && len(matcher.published) == 0:
			continue
		case field.extracted:
			if err := json.Unmarshal([]byte(value), &atoms); err != nil {
				return err
			}
		case field.structured:
			atoms = resourceaccess.StructuredReferenceAtoms(value)
		default:
			atoms = resourceaccess.ReferenceAtoms(value)
		}
		for _, atom := range atoms {
			matcher.match(found, source.kind, atom, field.external)
		}
	}
	if source.kind == "artifact" && source.manifestIndex >= 0 && !history.Valid && fields[source.manifestIndex].Valid {
		restored, err := privateShadowRestoreManifest(ctx, tx, id, fields[source.manifestIndex].String)
		if err != nil {
			return err
		}
		// The artifact writer extracts atoms from the manifest array too.
		if restored != "" {
			for _, atom := range resourceaccess.StructuredReferenceAtoms(restored) {
				matcher.match(found, source.kind, atom, false)
			}
		}
	}
	kind := source.kind
	if history.Valid {
		kind, id = resourceaccess.DocumentHistoryKind, history.String
	}
	for target := range found {
		if _, err := tx.ExecContext(ctx, privateShadowInsertMatch+`VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, kind, id, target.kind, target.id); err != nil {
			return err
		}
	}
	return nil
}

func privateShadowRestoreManifest(ctx context.Context, tx *sql.Tx, id, manifest string) (string, error) {
	if strings.Contains(manifest, "$anx-ref-text$") {
		return "", nil
	}
	var rev, hash string
	err := tx.QueryRowContext(ctx, `SELECT cr.revision_id,cr.content_hash FROM card_revisions cr
JOIN artifacts a ON a.id=cr.artifact_id AND a.content_hash=cr.content_hash
WHERE cr.artifact_id=? AND cr.content_hash<>'' ORDER BY cr.revision_id LIMIT 1`, id).Scan(&rev, &hash)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	contents, err := cardcontent.LoadRevisionContents(ctx, tx, []string{rev})
	if err != nil {
		return "", err
	}
	content, ok := contents[rev]
	if !ok || cardcontent.Hash(content) != hash {
		return "", fmt.Errorf("cannot verify canonical content for card revision %q", rev)
	}
	complete := string(resourceaccess.ContentReferenceAtomsJSON(string(content), "structured"))
	if complete != manifest && resourceaccess.WithoutProse(complete) == manifest {
		return complete, nil
	}
	return "", nil
}
