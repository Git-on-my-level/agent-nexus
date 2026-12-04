package storage

import (
	"context"
	"database/sql"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

func privateAccessScanMatchQuery(kind, id string) string {
	// Scanning may revisit a reached source with many outgoing navigation
	// edges. Seek it from each restricted spelling with a covering index.
	// The digest check retains the byte-level match after the NOCASE seek.
	return privateAccessMatchQueryWithNavigation(kind, id, `SELECT s.kind,s.id FROM ra_private_spellings s
CROSS JOIN ref_edges r INDEXED BY idx_ref_edges_access_cover
ON r.target_type=s.kind AND r.target_id=s.ref COLLATE NOCASE AND r.edge_type='ref'
AND r.source_type='`+kind+`' AND r.source_id=`+id+`
WHERE s.mode='navigation' AND s.atom=unhex(`+resourceaccess.AtomKeySQL("r.target_id")+`)`)
}

func privateAccessReplaceScanMatches(kind string) string {
	return privateAccessReplaceMatchesWithQuery(kind, "?1", "1", privateAccessScanMatchQuery(kind, "CAST(?1 AS TEXT)"))
}

// A table that contributes only a structural edge for this input can rule
// out unrelated rows before loading the child's canonical fields or history.
// Each kind's own table still covers its canonical fields in the same pass.
func privateAccessScanContributorGuard(table string, input privateAccessMatchInput) string {
	for _, source := range privateAccessMatchSources() {
		if source.Table == table && source.Kind == input.kind {
			return ""
		}
	}
	var parents []string
	for _, edge := range resourceaccess.StructuralOwnershipEdges {
		if edge[1] == input.kind && edge[2] == table && edge[4] == input.key {
			parents = append(parents, "EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='"+edge[0]+"' AND id=CAST(page."+edge[3]+" AS TEXT))")
		}
	}
	switch input.kind {
	case "external_key":
		parents = append(parents, "EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='card' AND id=page.card_id)")
	case "document":
		// History can outlive its canonical document. A surviving revision
		// must still discover the history-to-document edge.
		parents = append(parents, "EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='document_history' AND id=page.document_id)")
	case "card":
		if table == "work_metadata" {
			// The project ref is also a direct source for the card matcher.
			return ""
		}
	}
	if len(parents) == 0 {
		return ""
	}
	return " AND (" + strings.Join(parents, " OR ") + " OR EXISTS(SELECT 1 FROM ra_private_matches WHERE source_kind='" +
		input.kind + "' AND source_id=CAST(" + input.expression("page") + " AS TEXT)))"
}

func (cursor privateAccessCursor) scanNavigation(ctx context.Context, tx *sql.Tx, table *privateAccessMatchTable, end int64) error {
	kinds := make([]string, 0, len(table.inputs))
	for _, input := range table.inputs {
		kinds = append(kinds, "'"+input.kind+"'")
	}
	rangeEnd := "r.rowid<=?1"
	args := []any{end}
	if cursor.first != nil {
		rangeEnd += " AND r.rowid>?2"
		args = append(args, cursor.first)
	}
	// Probe the current edge. Re-running the full source matcher for every
	// navigation row made a source with many outgoing edges quadratic.
	query := `SELECT DISTINCT r.source_type,r.source_id FROM ref_edges r NOT INDEXED WHERE ` + rangeEnd + `
AND r.source_type IN (` + strings.Join(kinds, ",") + `) AND (
	(r.edge_type='ref' AND EXISTS(SELECT 1 FROM ra_private_spellings s WHERE s.mode='navigation'
		AND s.kind=r.target_type AND s.atom=unhex(` + resourceaccess.AtomKeySQL("r.target_id") + `)))
	OR (EXISTS(SELECT 1 FROM ra_private_matches m WHERE (m.source_kind,m.source_id)=(r.source_type,r.source_id))
		AND r.rowid=(SELECT rowid FROM ref_edges first INDEXED BY idx_ref_edges_source
			WHERE (first.source_type,first.source_id)=(r.source_type,r.source_id) ORDER BY rowid LIMIT 1))
)`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var sources [][2]string
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			return err
		}
		sources = append(sources, [2]string{kind, id})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, source := range sources {
		if _, err := tx.ExecContext(ctx, privateAccessReplaceScanMatches(source[0]), source[1]); err != nil {
			return err
		}
	}
	return nil
}

// The published arm can admit a candidate for a source which publishes
// external keys itself. The full matcher makes that ownership decision.
var privateAccessRetainedAtomMatch = `CASE WHEN length(a.atom)<=(SELECT n FROM spelling_width) THEN EXISTS(
	SELECT 1 FROM ra_private_spellings p WHERE p.atom=unhex(` + resourceaccess.AtomKeySQL("a.atom") + `)
	AND p.mode IN ('exact','published')
) ELSE 0 END OR CASE WHEN ` + resourceaccess.TextReferenceCandidateSQL("CAST(a.atom AS TEXT)") + ` THEN EXISTS(
	SELECT 1 FROM json_each(anx_resource_mention_buckets(a.atom)) b
	CROSS JOIN ra_private_spellings p ON p.prose_atom=unhex(` + resourceaccess.AtomKeySQL("b.value") + `)
	AND p.mode='mention'
	WHERE ` + resourceaccess.TextReferenceMatchSQL("CAST(a.atom AS TEXT)", "p.ref") + `
) ELSE 0 END`
