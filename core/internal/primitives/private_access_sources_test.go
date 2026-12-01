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
	exact, published, mentions map[string][]denialTarget
}

func newPrivateShadowMatcher() *privateShadowMatcher {
	return &privateShadowMatcher{
		exact: make(map[string][]denialTarget), published: make(map[string][]denialTarget),
		mentions: make(map[string][]denialTarget),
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
		m.mentions[spelling] = append(m.mentions[spelling], vertex)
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
		if strings.HasPrefix(atom, "$anx-ref-text$") {
			for ref, targets := range m.mentions {
				if resourceaccess.TextHasReference(atom, ref) {
					for _, vertex := range targets {
						found[vertex] = true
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

type privateShadowSource struct {
	table, where, kind, id string
	atoms                  []string
	hasExternal            bool
	historyID              string
}

func privateShadowSources() []privateShadowSource {
	var sources []privateShadowSource
	inventory := append([]resourceaccess.OwnershipSource{}, resourceaccess.OwnershipSources...)
	inventory = append(inventory, resourceaccess.FilterOwnershipSources()...)
	for _, source := range inventory {
		s := privateShadowSource{table: source.Table, kind: source.Kind, id: "r." + source.ID}
		for _, column := range source.Columns {
			value := "r." + column
			if column == "content_refs_json" {
				value = resourceaccess.ManifestSQL(value)
			}
			s.atoms = append(s.atoms, resourceaccess.ReferenceSQLAtoms(value, strings.HasSuffix(column, "_json")))
			if source.Kind == "inbox" {
				kind := map[string]string{"thread_id": "thread", "source_card_id": "card", "source_event_id": "event"}[column]
				if kind != "" {
					s.atoms = append(s.atoms, resourceaccess.ReferenceSQLAtoms("('"+kind+":'||"+value+")", false))
				}
			}
		}
		if _, s.hasExternal = resourceaccess.ExternalKeyPublications[source.Kind]; s.hasExternal {
			s.atoms = append(s.atoms, resourceaccess.ExternalKeyReferenceExpression(source, source.Columns, "r."))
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
		privateShadowSource{table: "pm_records", kind: "pm", id: "r.id", atoms: []string{
			resourceaccess.ReferenceSQLAtoms("r.body", true),
			`(SELECT json_group_array(CAST(j.atom AS TEXT)) FROM json_tree(CASE WHEN json_valid(CAST(r.body AS TEXT)) THEN CAST(r.body AS TEXT) ELSE 'null' END) j WHERE j.atom IS NOT NULL)`,
		}},
		privateShadowSource{table: "events", kind: "brief_loop", id: `'loop-facts/'||substr(json_extract(r.payload_json,'$.subject_ref'),6)`,
			where: `r.type='run_recorded' AND substr(json_extract(r.payload_json,'$.subject_ref'),1,5)='card:' AND EXISTS(SELECT 1 FROM cards WHERE id=substr(json_extract(r.payload_json,'$.subject_ref'),6))`,
			atoms: []string{`json_array('event:'||r.id)`}},
	)
	// Retained contributor provenance can survive these business rows.
	// The oracle reports decisions that depend on unavailable history.
	for _, table := range []string{"series_points", "series_daily", "series_live_daily"} {
		state := "last_state"
		if table == "series_points" {
			state = "state"
		}
		sources = append(sources, privateShadowSource{table: table, kind: "series", id: "json_array(r.series,r.labels)", atoms: []string{
			resourceaccess.ReferenceSQLAtoms("json_array(json(r.labels),r."+state+")", true),
		}})
	}
	return sources
}

func privateShadowScan(ctx context.Context, db *sql.DB, matcher *privateShadowMatcher) error {
	for _, source := range privateShadowSources() {
		if err := privateShadowScanSource(ctx, db, source, matcher); err != nil {
			return fmt.Errorf("scan %s (%s): %w", source.table, source.kind, err)
		}
	}
	return nil
}

func privateShadowScanSource(ctx context.Context, db *sql.DB, source privateShadowSource, matcher *privateShadowMatcher) error {
	history := source.historyID
	if history == "" {
		history = "NULL"
	}
	columns := []string{"r.rowid", "CAST(" + source.id + " AS TEXT)", history}
	columns = append(columns, source.atoms...)
	if source.kind == "artifact" {
		columns = append(columns, resourceaccess.ManifestSQL("r.content_refs_json"))
	}
	base := "SELECT " + strings.Join(columns, ",") + " FROM main." + source.table + " r"
	var after sql.NullInt64
	for {
		n, err := privateShadowScanChunk(ctx, db, source, matcher, base, &after)
		if err != nil {
			return err
		}
		if n < privateShadowChunk {
			return nil
		}
	}
}

func privateShadowScanChunk(ctx context.Context, db *sql.DB, source privateShadowSource, matcher *privateShadowMatcher, base string, after *sql.NullInt64) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var predicates []string
	var args []any
	if after.Valid {
		predicates = append(predicates, "r.rowid>?")
		args = append(args, after.Int64)
	}
	if source.where != "" {
		predicates = append(predicates, source.where)
	}
	if len(predicates) != 0 {
		base += " WHERE " + strings.Join(predicates, " AND ")
	}
	rows, err := tx.QueryContext(ctx, base+" ORDER BY r.rowid LIMIT ?", append(args, privateShadowChunk)...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var id string
	var history, manifest sql.NullString
	fields := make([]string, len(source.atoms))
	dest := []any{after, &id, &history}
	for i := range fields {
		dest = append(dest, &fields[i])
	}
	if source.kind == "artifact" {
		dest = append(dest, &manifest)
	}
	count := 0
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return count, err
		}
		if err := privateShadowMatchRow(ctx, tx, source, matcher, id, history, manifest, fields); err != nil {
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

func privateShadowMatchRow(ctx context.Context, tx *sql.Tx, source privateShadowSource, matcher *privateShadowMatcher, id string, history, manifest sql.NullString, fields []string) error {
	found := map[denialTarget]bool{}
	match := func(encoded string, external bool) error {
		var atoms []string
		if err := json.Unmarshal([]byte(encoded), &atoms); err != nil {
			return err
		}
		for _, atom := range atoms {
			matcher.match(found, source.kind, atom, external)
		}
		return nil
	}
	for i, field := range fields {
		if err := match(field, source.hasExternal && i == len(fields)-1); err != nil {
			return err
		}
	}
	if source.kind == "artifact" && !history.Valid && manifest.Valid {
		restored, err := privateShadowRestoreManifest(ctx, tx, id, manifest.String)
		if err != nil {
			return err
		}
		if restored != "" {
			// The artifact writer extracts atoms from the manifest array too.
			secondPass := resourceaccess.ContentReferenceAtomsJSON(restored, "structured")
			if err := match(string(secondPass), false); err != nil {
				return err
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
