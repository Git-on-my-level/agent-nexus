package storage

import (
	"context"
	"database/sql"
	"fmt"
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

// privateAccessScanRevisionParents names revision tables whose parent key
// repeats on every revision. The scan matcher for a parent-keyed input reads
// all of the parent's revisions, so paging by rowid and matching the parent on
// every page re-ran it once per page: a document with 4,503 revisions re-read
// its whole history (and its artifacts' content refs) about 90 times per pass.
// The scan emits each parent once, on its first revision. Document history
// appends can instead match only the new revision in the write trigger.
var privateAccessScanRevisionParents = map[string][2]string{
	"document_revisions": {"document_id", "idx_document_revisions_document_id_revision_number"},
	"card_revisions":     {"card_id", "idx_card_revisions_card_id_revision_number"},
}

func privateAccessScanDedupsParent(table string, input privateAccessMatchInput) bool {
	parent, ok := privateAccessScanRevisionParents[table]
	return ok && input.key == parent[0] && input.sourceType == ""
}

// privateAccessScanFirstRevisionGuard keeps one row per parent: a covering
// index seek for the parent's lowest revision number.
func privateAccessScanFirstRevisionGuard(table string, input privateAccessMatchInput) string {
	if !privateAccessScanDedupsParent(table, input) {
		return ""
	}
	parent := privateAccessScanRevisionParents[table]
	return " AND page.revision_number=(SELECT min(first.revision_number) FROM " + table + " first INDEXED BY " +
		parent[1] + " WHERE first." + parent[0] + "=page." + parent[0] + ")"
}

// privateAccessScanSkipsInput drops the artifact half of document history
// from the scan. Its key is the document of a revision that names the
// artifact, so the document_revisions input of the same pass reaches that
// document, and the history matcher reads every revision's artifact. The
// artifacts trigger still rebuilds the history on an artifact write.
func privateAccessScanSkipsInput(table string, input privateAccessMatchInput) bool {
	return table == "artifacts" && input.key == "artifact_documents"
}

// A table that contributes only a structural edge for this input can rule
// out unrelated rows before loading the child's canonical fields or history.
// Each kind's own table still covers its canonical fields in the same pass.
func privateAccessScanContributorGuard(table string, input privateAccessMatchInput) string {
	for _, source := range privateAccessMatchSources(true) {
		if source.Table == table && source.Kind == input.kind {
			return ""
		}
	}
	var parents []string
	for _, edge := range resourceaccess.StructuralOwnershipEdges {
		if edge[1] == input.kind && edge[2] == table && edge[4] == input.key {
			parent := "EXISTS(SELECT 1 FROM ra_private_closure WHERE kind='" + edge[0] + "' AND id=CAST(page." + edge[3] + " AS TEXT))"
			if privateAccessScanDedupsParent(table, input) {
				// Only the first revision is emitted, so any revision of
				// the parent must admit it.
				parent = "EXISTS(SELECT 1 FROM " + table + " sibling CROSS JOIN ra_private_closure c ON c.kind='" + edge[0] +
					"' AND c.id=CAST(sibling." + edge[3] + " AS TEXT) WHERE sibling." + input.key + "=page." + input.key + ")"
			}
			parents = append(parents, parent)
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

func (cursor privateAccessCursor) scanNavigation(ctx context.Context, tx *sql.Tx, table *privateAccessMatchTable, page privateAccessPage) error {
	kinds := make([]string, 0, len(table.inputs))
	for _, input := range table.inputs {
		kinds = append(kinds, "'"+input.kind+"'")
	}
	page.key = "r." + strings.TrimPrefix(page.key, "page.")
	rangeEnd, args := page.where()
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
	var sources [][2]string
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			rows.Close()
			return err
		}
		sources = append(sources, [2]string{kind, id})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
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

func (cursor privateAccessCursor) scanRetained(ctx context.Context, tx *sql.Tx, limit int) error {
	query := `SELECT DISTINCT source_kind,source_id FROM ra_private_provenance_atoms`
	var args []any
	if cursor.first != nil {
		query += ` WHERE (source_kind,source_id)>(?,?)`
		args = append(args, cursor.first, cursor.last)
	}
	// The canonical pages already checked canonical inputs. A retained group
	// needs a full refresh only when it has a match to recheck or one of its
	// own atoms matches. Keep the limit inside the CTE so sparse matches still
	// advance the cursor by a bounded number of source groups.
	query = `WITH page(source_kind,source_id) AS MATERIALIZED (` + query + ` ORDER BY source_kind,source_id LIMIT ?),
spelling_width(n) AS MATERIALIZED (
	SELECT max(length(CAST(ref AS BLOB))) FROM ra_private_spellings WHERE mode IN ('exact','published')
)
SELECT v.source_kind,v.source_id,EXISTS(
	SELECT 1 FROM ra_private_matches m WHERE (m.source_kind,m.source_id)=(v.source_kind,v.source_id)
) OR EXISTS(
	SELECT 1 FROM ra_private_provenance_atoms a
	WHERE (a.source_kind,a.source_id)=(v.source_kind,v.source_id) AND (` + privateAccessRetainedAtomMatch + `)
)
FROM page v ORDER BY v.source_kind,v.source_id`
	rows, err := tx.QueryContext(ctx, query, append(args, limit)...)
	if err != nil {
		return err
	}
	type group struct {
		kind, id string
		matched  bool
	}
	var page []group
	for rows.Next() {
		var g group
		if err := rows.Scan(&g.kind, &g.id, &g.matched); err != nil {
			rows.Close()
			return err
		}
		page = append(page, g)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, g := range page {
		if !privateAccessKnownKind(g.kind) {
			return fmt.Errorf("unsupported retained private access source kind %q", g.kind)
		}
		if g.matched {
			if _, err := tx.ExecContext(ctx, privateAccessReplaceScanMatches(g.kind), g.id); err != nil {
				return err
			}
		}
	}
	if len(page) < limit {
		return cursor.advance(ctx, tx)
	}
	return cursor.save(ctx, tx, page[len(page)-1].kind, page[len(page)-1].id)
}
