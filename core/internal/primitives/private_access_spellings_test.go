package primitives

import (
	"context"
	"database/sql"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

var (
	privateShadowTrimmedKey  = resourceaccess.TrimSpaceSQL("lookup_key")
	privateShadowExternalKey = "lower(" + resourceaccess.TrimSpaceSQL("substr(lookup_key,1,instr(lookup_key,':')-1)") + ") NOT IN ('card','doc','document','board','topic')"
)

var privateShadowIdentitySources = func() map[string]resourceaccess.OwnershipSource {
	sources := map[string]resourceaccess.OwnershipSource{}
	for _, source := range resourceaccess.OwnershipSources {
		switch source.Kind {
		case "work_evidence_record", "work_evidence_alias", "brief_progress":
			continue
		}
		sources[source.Kind] = source
	}
	return sources
}()

func privateShadowHasHandle(kind string) bool {
	switch kind {
	case "thread", "board", "card", "topic", "document", "event", "artifact", "run":
		return true
	}
	return false
}

func privateShadowAddSpellings(ctx context.Context, tx *sql.Tx, vertex denialTarget, frontier *privateShadowMatcher) error {
	kind, id := vertex.kind, vertex.id
	navigation := !strings.HasPrefix(kind, "filter/") &&
		kind != "work_evidence_record" && kind != "work_evidence_alias" &&
		kind != "external_key" && kind != resourceaccess.DocumentHistoryKind
	selectable := navigation || kind == "external_key"
	insert := func(mode, ref string, isRef bool) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO shadow.ra_private_spellings VALUES(?,?,?,?,?,unhex(`+resourceaccess.AtomKeySQL("?")+
			`),unhex(`+resourceaccess.ProseKeySQL("?")+`)) ON CONFLICT DO NOTHING`, mode, kind, id, ref, isRef, ref, ref)
		if err == nil {
			frontier.add(mode, ref, vertex)
		}
		return err
	}
	selector := func(ref string) error {
		if ref == "" || !selectable {
			return nil
		}
		if kind == "external_key" || kind == "card" && privateShadowURL(ref) {
			return insert("selector", ref, true)
		}
		if err := insert("selector", kind+":"+ref, true); err != nil {
			return err
		}
		if kind == "document" {
			return insert("selector", "doc:"+ref, true)
		}
		return nil
	}
	name := func(ref string) error {
		if !navigation {
			return nil
		}
		if err := insert("exact", kind+":"+ref, true); err != nil {
			return err
		}
		if err := insert("navigation", ref, true); err != nil {
			return err
		}
		if err := privateShadowLink(ctx, tx, vertex, `SELECT source_type,source_id FROM ref_edges WHERE target_type=? AND target_id=? COLLATE NOCASE AND edge_type='ref'`, kind, ref); err != nil {
			return err
		}
		if kind == "topic" {
			return privateShadowLink(ctx, tx, vertex, `SELECT 'card',card_id FROM work_metadata WHERE `+resourceaccess.ReferenceSQL("json_extract(metadata_json,'$.project_ref')")+`=? COLLATE NOCASE`, "topic:"+ref)
		}
		return nil
	}
	if err := name(id); err != nil {
		return err
	}
	if navigation && kind != "plan" {
		if err := insert("exact", id, false); err != nil {
			return err
		}
	}
	if id != "" && !strings.HasPrefix(kind, "filter/") {
		switch kind {
		case "brief_loop", "plan", "work_evidence_record", "work_evidence_alias", "external_key":
		default:
			if err := insert("selector", id, false); err != nil {
				return err
			}
		}
	}
	if err := selector(id); err != nil {
		return err
	}
	if kind == "external_key" {
		if err := insert("published", id, false); err != nil {
			return err
		}
	}

	// A graph vertex has an exact ID even when its business row is absent.
	// Prose matching requires an identity from a live or retained row.
	identityQueries := []string{
		`SELECT alias_handle FROM resource_handle_aliases WHERE resource_type=?1 AND resource_id=?2`,
		`SELECT ref FROM ` + privateShadowTombstones(ctx, tx) + ` WHERE kind=?1 AND id=?2`,
	}
	if source, ok := privateShadowIdentitySources[kind]; ok {
		identityQueries = append(identityQueries, `SELECT `+source.ID+` FROM `+source.Table+` WHERE `+source.ID+`=?2`)
		if privateShadowHasHandle(kind) {
			query := `SELECT handle FROM ` + source.Table + ` WHERE ` + source.ID + `=?2`
			if kind == "run" {
				query += " AND handle<>''"
			}
			identityQueries = append(identityQueries, query)
		}
	}
	if kind == "document_revision" || kind == "card_revision" {
		parent := strings.TrimSuffix(kind, "_revision")
		identityQueries = append(identityQueries, `SELECT COALESCE(NULLIF(p.handle,''),p.id)||'-r'||r.revision_number FROM `+parent+`s p JOIN `+kind+`s r ON r.`+parent+`_id=p.id WHERE r.revision_id=?2`)
	}
	if kind == "wakeup" {
		hasHistory, err := privateShadowHasTable(ctx, tx, "ra_private_provenance_wakeups")
		if err != nil {
			return err
		}
		if hasHistory {
			refs, err := tx.QueryContext(ctx, `SELECT ref FROM ra_private_provenance_wakeups WHERE id=? AND navigation=1`, id)
			if err != nil {
				return err
			}
			defer refs.Close()
			for refs.Next() {
				var ref string
				if err := refs.Scan(&ref); err != nil {
					return err
				}
				if err := name(ref); err != nil {
					return err
				}
			}
			if err := refs.Err(); err != nil {
				return err
			}
		}
	}
	identities := map[string]bool{}
	rows, err := tx.QueryContext(ctx, strings.Join(identityQueries, " UNION "), kind, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ref sql.NullString
		if err := rows.Scan(&ref); err != nil {
			rows.Close()
			return err
		}
		if ref.Valid {
			identities[ref.String] = true
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for ref := range identities {
		if ref != id {
			if err := name(ref); err != nil {
				return err
			}
		}
		if ref == "" {
			continue
		}
		if err := insert("mention", kind+":"+ref, true); err != nil {
			return err
		}
		if err := selector(ref); err != nil {
			return err
		}
	}

	published := `SELECT ref FROM ` + privateShadowTombstones(ctx, tx) + `
WHERE kind=?1 AND id=?2 AND (kind='external_key' OR ref LIKE 'http://%' OR ref LIKE 'https://%')
UNION SELECT json_extract(metadata_json,'$.source.url') FROM work_metadata
WHERE ?1='card' AND card_id=?2 AND authority<>'nexus'`
	urls, err := tx.QueryContext(ctx, published, kind, id)
	if err != nil {
		return err
	}
	defer urls.Close()
	for urls.Next() {
		var ref sql.NullString
		if err := urls.Scan(&ref); err != nil {
			return err
		}
		if ref.Valid {
			if err := insert("published", ref.String, false); err != nil {
				return err
			}
			if kind == "card" {
				if err := selector(ref.String); err != nil {
					return err
				}
			}
		}
	}
	return urls.Err()
}

func privateShadowURL(ref string) bool {
	return len(ref) >= 7 && (strings.EqualFold(ref[:7], "http://") ||
		len(ref) >= 8 && strings.EqualFold(ref[:8], "https://"))
}
