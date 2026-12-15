package storage

import (
	"slices"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// The candidate rows live only inside the statement that replaces a source's
// outgoing edges. A failed trigger rolls back both the edges and its scratch.
var privateAccessMatcherSchema = []string{
	`CREATE INDEX ra_private_matches_source ON ra_private_matches(source_kind,source_id,target_kind,target_id)`,
	`CREATE TABLE ra_private_match_candidates(
	kind TEXT NOT NULL,id TEXT NOT NULL,PRIMARY KEY(kind,id)
) WITHOUT ROWID`,
}

var privateAccessReceiptVisibility = []string{
	`CREATE TRIGGER ra_private_receipt_visibility_insert AFTER INSERT ON ra_private_closure
WHEN NEW.kind IN ('thread','wakeup') AND (SELECT mode FROM ra_private_control WHERE singleton=1)='on' BEGIN
	UPDATE receipt_visibility_epoch SET version=version+1 WHERE singleton=1;
END`,
	`CREATE TRIGGER ra_private_receipt_visibility_delete AFTER DELETE ON ra_private_closure
WHEN OLD.kind IN ('thread','wakeup') AND (SELECT mode FROM ra_private_control WHERE singleton=1)='on' BEGIN
	UPDATE receipt_visibility_epoch SET version=version+1 WHERE singleton=1;
END`,
}

type privateAccessMatchInput struct {
	kind, key, sourceType string
}

type privateAccessMatchTable struct {
	name    string
	columns []string
	inputs  []privateAccessMatchInput
}

func privateAccessMatchSources(hasPM bool) []resourceaccess.OwnershipSource {
	sources := append(slices.Clone(resourceaccess.OwnershipSources), resourceaccess.FilterOwnershipSources()...)
	if !hasPM {
		return sources
	}
	return append(sources, resourceaccess.OwnershipSource{
		Table: "pm_records", Kind: "pm", ID: "id", Columns: []string{"body"},
	})
}

// privateAccessColumnSQL is the authority of a source column. Events defer to
// their card update manifest exactly as the legacy edge writer does.
func privateAccessColumnSQL(kind, prefix, column string) string {
	if kind == "event" {
		return resourceaccess.EventAccessColumnSQL(prefix, column)
	}
	return resourceaccess.ManifestColumnSQL(prefix, column)
}

func privateAccessMatchTables(hasPM bool) []*privateAccessMatchTable {
	tables := map[string]*privateAccessMatchTable{}
	var ordered []*privateAccessMatchTable
	add := func(table string, input privateAccessMatchInput, columns ...string) {
		t := tables[table]
		if t == nil {
			t = &privateAccessMatchTable{name: table}
			tables[table] = t
			ordered = append(ordered, t)
		}
		if !slices.Contains(t.inputs, input) {
			t.inputs = append(t.inputs, input)
		}
		for _, column := range columns {
			if !slices.Contains(t.columns, column) {
				t.columns = append(t.columns, column)
			}
		}
	}
	for _, source := range privateAccessMatchSources(hasPM) {
		input := privateAccessMatchInput{kind: source.Kind, key: source.ID}
		add(source.Table, input, source.ID)
		if source.Kind == "event" {
			// The manifest replaces the raw columns it covers.
			add(source.Table, input, "card_update_manifest")
		}
		add(source.Table, input, source.Columns...)
	}
	add("document_revisions", privateAccessMatchInput{kind: resourceaccess.DocumentHistoryKind, key: "document_id"},
		"document_id", "artifact_id", "refs_json", "prev_revision_id")
	add("artifacts", privateAccessMatchInput{kind: resourceaccess.DocumentHistoryKind, key: "artifact_documents"},
		"id", "refs_json", "metadata_json", "content_refs_json", "trash_reason")
	add("events", privateAccessMatchInput{kind: "brief_loop"}, "type", "payload_json")
	add("work_evidence_index", privateAccessMatchInput{kind: "external_key"}, "lookup_key", "card_id")
	for _, series := range privateAccessSeriesSources {
		// Series rows are paged by key, but their immutable contributions
		// are matched by stream during the retained-atom pass.
		add(series.table, privateAccessMatchInput{kind: "series", key: series.state})
	}
	for _, edge := range resourceaccess.StructuralOwnershipEdges {
		add(edge[2], privateAccessMatchInput{kind: edge[1], key: edge[4]}, edge[3], edge[4])
	}
	for _, kind := range []string{"thread", "board", "topic", "card", "document", "event", "artifact", "card_revision", "document_revision", "wakeup", "plan", "inbox", "run"} {
		add("ref_edges", privateAccessMatchInput{kind: kind, key: "source_id", sourceType: kind},
			"source_type", "source_id", "target_type", "target_id", "edge_type")
	}
	return ordered
}

func (t privateAccessMatchTable) inputKind() string {
	for _, input := range t.inputs {
		if input.kind == "event" {
			return "event"
		}
	}
	return ""
}

func (t privateAccessMatchTable) triggers() []string {
	if len(t.inputs) == 1 && t.inputs[0].kind == "series" {
		return nil
	}
	var programs []string
	for _, change := range []struct{ suffix, event string }{
		{"insert", "INSERT"}, {"update", "UPDATE OF " + strings.Join(t.columns, ",")}, {"delete", "DELETE"},
	} {
		var body strings.Builder
		for _, input := range t.inputs {
			if change.suffix == "insert" && t.name == "document_revisions" && input.kind == resourceaccess.DocumentHistoryKind {
				body.WriteString(privateAccessAppendDocumentHistory())
				continue
			}
			// Source keys are stable for most updates. Visit the old key only
			// on deletion or when a row changes its source identity.
			if change.suffix != "insert" {
				id := input.expression("OLD")
				guard := id + " IS NOT NULL"
				if change.suffix == "update" {
					replaced := id + " IS NOT " + input.expression("NEW")
					if input.sourceType != "" {
						replaced += " OR OLD.source_type IS NOT NEW.source_type"
					}
					guard += " AND (" + replaced + ")"
				}
				guard += input.typeGuard("OLD")
				body.WriteString(privateAccessReplaceMatches(input.kind, id, guard))
			}
			if change.suffix != "delete" {
				id := input.expression("NEW")
				body.WriteString(privateAccessReplaceMatches(input.kind, id, id+" IS NOT NULL"+input.typeGuard("NEW")))
			}
		}
		guard := "(EXISTS(SELECT 1 FROM ra_private_roots) OR EXISTS(SELECT 1 FROM ra_private_closure))"
		if change.suffix == "update" {
			// Compare each column's authority, so a raw column the manifest
			// shadows cannot trigger or suppress a rebuild on its own.
			var changes []string
			for _, column := range t.columns {
				old := privateAccessColumnSQL(t.inputKind(), "OLD.", column)
				next := privateAccessColumnSQL(t.inputKind(), "NEW.", column)
				changes = append(changes, old+" IS NOT "+next)
			}
			if t.name == "events" {
				// The loop key reads the raw subject, which no manifest covers.
				changes = append(changes, "json_extract(OLD.payload_json,'$.subject_ref') IS NOT json_extract(NEW.payload_json,'$.subject_ref')")
			}
			guard += " AND (" + strings.Join(changes, " OR ") + ")"
		}
		programs = append(programs, "CREATE TRIGGER ra_private_match_"+t.name+"_"+change.suffix+
			" AFTER "+change.event+" ON "+t.name+" WHEN "+guard+" BEGIN "+body.String()+" END")
	}
	return programs
}

func (input privateAccessMatchInput) expression(row string) string {
	if input.key == "artifact_documents" {
		return "(SELECT document_id FROM document_revisions WHERE artifact_id=" + row + ".id AND (" +
			privateAccessArtifactInHistory(row+".id") + ") LIMIT 1)"
	}
	switch input.kind {
	case "external_key":
		return resourceaccess.TrimSpaceSQL(row + ".lookup_key")
	case "brief_loop":
		return "CASE WHEN " + row + ".type='run_recorded' AND substr(json_extract(" + row +
			".payload_json,'$.subject_ref'),1,5)='card:' THEN 'loop-facts/'||substr(json_extract(" + row +
			".payload_json,'$.subject_ref'),6) END"
	default:
		return row + "." + input.key
	}
}

func privateAccessKnownKind(kind string) bool {
	switch kind {
	case "series", "document_history", "brief_loop", "external_key", "pm":
		return true
	}
	for _, source := range privateAccessMatchSources(false) {
		if kind == source.Kind {
			return true
		}
	}
	return false
}

func (input privateAccessMatchInput) typeGuard(row string) string {
	if input.sourceType == "" {
		return ""
	}
	return " AND " + row + ".source_type='" + input.sourceType + "'"
}

func privateAccessReplaceMatches(kind, id, guard string) string {
	return privateAccessReplaceMatchesWithQuery(kind, id, guard, privateAccessMatchQuery(kind, "CAST("+id+" AS TEXT)"))
}

func privateAccessReplaceMatchesWithQuery(kind, id, guard, candidates string) string {
	key := "source_kind='" + kind + "' AND source_id=CAST(" + id + " AS TEXT)"
	source := "(SELECT '" + kind + "' kind,CAST(" + id + " AS TEXT) id WHERE " + guard + ") v"
	// Recompute after applying both edge deltas. Unchanged edges avoid any
	// closure walk, even when a write changes the representation of an atom.
	return `INSERT INTO ra_private_match_candidates
SELECT candidate.kind,candidate.id FROM ` + source + ` CROSS JOIN (` + candidates + `) candidate
WHERE true ON CONFLICT DO NOTHING;` +
		`INSERT INTO ra_private_match_updates SELECT kind,id FROM ` + source + ` WHERE
EXISTS(SELECT 1 FROM ra_private_match_candidates c WHERE NOT EXISTS(
	SELECT 1 FROM ra_private_matches m WHERE ` + key + ` AND (m.target_kind,m.target_id)=(c.kind,c.id)
)) OR EXISTS(SELECT 1 FROM ra_private_matches m WHERE ` + key + ` AND NOT EXISTS(
	SELECT 1 FROM ra_private_match_candidates c WHERE (c.kind,c.id)=(m.target_kind,m.target_id)
)); DELETE FROM ra_private_match_candidates;`
}

func privateAccessMatchQuery(kind, id string) string {
	return privateAccessMatchQueryWithNavigation(kind, id, `SELECT s.kind,s.id FROM ref_edges r
CROSS JOIN ra_private_spellings s ON s.atom=unhex(`+resourceaccess.AtomKeySQL("r.target_id")+`)
AND s.mode='navigation' AND s.kind=r.target_type
WHERE r.source_type='`+kind+`' AND r.source_id=`+id+` AND r.edge_type='ref'`)
}

func privateAccessMatchQueryWithNavigation(kind, id, navigation string) string {
	var queries []string
	for _, edge := range resourceaccess.StructuralOwnershipEdges {
		if edge[1] == kind {
			queries = append(queries, `SELECT c.kind,c.id FROM `+edge[2]+
				` r JOIN ra_private_closure c ON c.kind='`+edge[0]+`' AND c.id=CAST(r.`+edge[3]+
				` AS TEXT) WHERE r.`+edge[4]+`=`+id)
		}
	}

	switch kind {
	case "brief_loop":
		queries = append(queries, `SELECT s.kind,s.id FROM ra_private_spellings s
CROSS JOIN events e ON e.id=substr(s.ref,7)
WHERE s.kind='event' AND s.mode='exact' AND s.is_ref=1
AND e.type='run_recorded' AND json_extract(e.payload_json,'$.subject_ref')='card:'||substr(`+id+`,12)
AND EXISTS(SELECT 1 FROM cards WHERE id=substr(`+id+`,12))`)
	case "external_key":
		queries = append(queries, `SELECT c.kind,c.id FROM ra_private_closure c
CROSS JOIN work_evidence_index r ON r.card_id=c.id
WHERE c.kind='card' AND `+resourceaccess.TrimSpaceSQL("r.lookup_key")+"="+id+
			" AND lower("+resourceaccess.TrimSpaceSQL("substr(r.lookup_key,1,instr(r.lookup_key,':')-1)")+
			") NOT IN ('card','doc','document','board','topic')")
	case "document":
		queries = append(queries, `SELECT kind,id FROM ra_private_closure
WHERE kind='document_history' AND id=`+id,
			`SELECT c.kind,c.id FROM documents d
CROSS JOIN ra_private_closure c ON c.kind='event'
CROSS JOIN events e ON e.id=c.id AND e.thread_id=d.thread_id AND e.type='message_posted'
WHERE d.id=`+id)
	case "card":
		queries = append(queries, `SELECT p.kind,p.id FROM work_metadata r
CROSS JOIN ra_private_spellings p ON p.mode='exact' AND p.kind='topic'
AND p.atom=unhex(`+resourceaccess.AtomKeySQL(resourceaccess.ReferenceSQL("json_extract(r.metadata_json,'$.project_ref')"))+`)
WHERE r.card_id=`+id)
	}
	queries = append(queries, navigation, privateAccessAtomMatches(privateAccessSourceAtoms(kind, id)))
	return strings.Join(queries, " UNION ALL ")
}

func privateAccessAtomMatches(atoms string) string {
	data := `WITH atoms(atom,external) AS MATERIALIZED (` + atoms + `)
SELECT p.kind,p.id FROM atoms a CROSS JOIN ra_private_spellings p
ON p.atom=unhex(` + resourceaccess.AtomKeySQL("a.atom") + `)
WHERE (a.external IN (0,2) AND p.mode='exact') OR (a.external IN (1,2) AND p.mode='published')
UNION ALL
SELECT p.kind,p.id FROM atoms a
CROSS JOIN json_each(anx_resource_mention_buckets(CAST(a.atom AS BLOB))) b
CROSS JOIN ra_private_spellings p ON p.prose_atom=unhex(` + resourceaccess.AtomKeySQL("b.value") + `)
AND p.mode='mention'
WHERE a.external<>1 AND ` + resourceaccess.TextReferenceMatchSQL("CAST(a.atom AS TEXT)", "p.ref")
	return "SELECT m.kind,m.id FROM (" + data + ") m"
}

func privateAccessSourceAtoms(kind, id string) string {
	external := "2"
	if _, publishes := resourceaccess.ExternalKeyPublications[kind]; publishes {
		external = "0"
	}
	retained := `SELECT atom,` + external + ` FROM ra_private_provenance_atoms WHERE source_kind='` + kind + `' AND source_id=` + id
	atoms := []string{retained}
	for _, source := range privateAccessMatchSources(kind == "pm") {
		if source.Kind == kind && kind != "document_revision" {
			from := source.Table + " r"
			where := "r." + source.ID + "=" + id
			if kind == "artifact" {
				where += " AND NOT (" + privateAccessArtifactInHistory("r.id") + ")"
			}
			atoms = append(atoms, privateAccessFieldAtoms(source, from, where)...)
		}
		if kind == resourceaccess.DocumentHistoryKind {
			switch source.Kind {
			case "document_revision":
				atoms = append(atoms, privateAccessFieldAtoms(source, "document_revisions r", "r.document_id="+id)...)
			case "artifact":
				from := "document_revisions revisions CROSS JOIN artifacts r ON r.id=revisions.artifact_id"
				where := "revisions.document_id=" + id + " AND (" + privateAccessArtifactInHistory("r.id") + ")"
				atoms = append(atoms, privateAccessFieldAtoms(source, from, where)...)
			}
		}
	}
	return strings.Join(atoms, " UNION ALL ")
}

// Appending a revision only adds contributors to the document's history.
// Use the full scan's field and sharing rules, but never decode earlier rows.
// Updates and deletes still replace the complete set to retract lost matches.
func privateAccessAppendDocumentHistory() string {
	var atoms []string
	for _, source := range resourceaccess.OwnershipSources {
		switch source.Kind {
		case "document_revision":
			atoms = append(atoms, privateAccessFieldAtoms(source, "document_revisions r", "r.rowid=NEW.rowid")...)
		case "artifact":
			where := "r.id=NEW.artifact_id AND (" + privateAccessArtifactInHistory("NEW.artifact_id") + ")"
			atoms = append(atoms, privateAccessFieldAtoms(source, "artifacts r", where)...)
		}
	}
	probe := privateAccessAtomMatches(strings.Join(atoms, " UNION ALL "))
	return `INSERT INTO ra_private_matches
SELECT 'document_history',NEW.document_id,kind,id FROM (` + probe + `) WHERE true ON CONFLICT DO NOTHING;
INSERT INTO ra_private_refresh_closure SELECT 'document_history',NEW.document_id WHERE changes()>0;`
}

func privateAccessArtifactInHistory(id string) string {
	return `(SELECT count(*) FROM (
SELECT DISTINCT document_id FROM document_revisions WHERE artifact_id=` + id + ` LIMIT 2))=1
AND NOT EXISTS(SELECT 1 FROM card_revisions WHERE artifact_id=` + id + `)`
}

func privateAccessFieldAtoms(source resourceaccess.OwnershipSource, from, where string) []string {
	_, publishes := resourceaccess.ExternalKeyPublications[source.Kind]
	external := "2" // Check exact graph names and external publications.
	if publishes {
		external = "0"
	}
	var atoms []string
	for _, column := range source.Columns {
		value := privateAccessColumnSQL(source.Kind, "r.", column)
		extract := resourceaccess.ReferenceSQLAtoms(value, strings.HasSuffix(column, "_json") || source.Kind == "pm")
		atoms = append(atoms, "SELECT j.value,"+external+" FROM "+from+" CROSS JOIN json_each("+extract+") j WHERE "+where)
		if source.Kind == "inbox" {
			parent := map[string]string{"thread_id": "thread", "source_card_id": "card", "source_event_id": "event"}[column]
			if parent != "" {
				atoms = append(atoms, "SELECT '"+parent+":'||"+value+",2 FROM "+from+" WHERE "+where+" AND "+value+" IS NOT NULL")
			}
		}
	}
	if publishes {
		extract := resourceaccess.ExternalKeyReferenceExpression(source, source.Columns, "r.")
		atoms = append(atoms, "SELECT j.value,1 FROM "+from+" CROSS JOIN json_each("+extract+") j WHERE "+where)
	}
	if source.Kind == "pm" {
		atoms = append(atoms, "SELECT CAST(j.atom AS TEXT),2 FROM "+from+` CROSS JOIN json_tree(
CASE WHEN json_valid(CAST(r.body AS TEXT)) THEN CAST(r.body AS TEXT) ELSE 'null' END) j WHERE `+where+" AND j.atom IS NOT NULL")
	}
	return atoms
}

// The reverse edge seek brings in surviving labels from outside the affected
// region. UNION cuts cycles both when finding that region and when
// propagating the surviving labels through it.
func privateAccessRefreshPrograms() []string {
	const affected = `WITH RECURSIVE affected(kind,id) AS MATERIALIZED (
	VALUES(NEW.kind,NEW.id)
	UNION
	SELECT m.source_kind,m.source_id FROM affected a CROSS JOIN ra_private_matches m
	ON (m.target_kind,m.target_id)=(a.kind,a.id)
), labels(kind,id,unconditional,owner) AS (
	SELECT a.kind,a.id,r.unconditional,r.owner FROM affected a
	CROSS JOIN ra_private_roots r ON (r.kind,r.id)=(a.kind,a.id)
	UNION
	SELECT a.kind,a.id,r.unconditional,r.owner FROM affected a
	CROSS JOIN ra_private_matches m ON (m.source_kind,m.source_id)=(a.kind,a.id)
	CROSS JOIN ra_private_closure r ON (r.kind,r.id)=(m.target_kind,m.target_id)
	WHERE NOT EXISTS(SELECT 1 FROM affected inside WHERE (inside.kind,inside.id)=(m.target_kind,m.target_id))
	UNION
	SELECT m.source_kind,m.source_id,r.unconditional,r.owner
	FROM labels r CROSS JOIN ra_private_matches m ON (m.target_kind,m.target_id)=(r.kind,r.id)
)`
	return []string{
		`CREATE VIEW ra_private_refresh_closure(kind,id) AS SELECT '', '' WHERE 0`,
		`CREATE TRIGGER ra_private_refresh_closure_insert INSTEAD OF INSERT ON ra_private_refresh_closure BEGIN
DELETE FROM ra_private_closure WHERE (kind,id,unconditional,owner) IN (
` + affected + `
SELECT c.kind,c.id,c.unconditional,c.owner FROM affected a CROSS JOIN ra_private_closure c
ON (c.kind,c.id)=(a.kind,a.id)
EXCEPT SELECT * FROM labels);
INSERT INTO ra_private_closure SELECT * FROM (` + affected + ` SELECT * FROM labels)
WHERE true ON CONFLICT DO NOTHING;
END`,
		`CREATE VIEW ra_private_match_updates(kind,id) AS SELECT '', '' WHERE 0`,
		`CREATE TRIGGER ra_private_match_updates_insert INSTEAD OF INSERT ON ra_private_match_updates BEGIN
DELETE FROM ra_private_matches WHERE source_kind=NEW.kind AND source_id=NEW.id
AND NOT EXISTS(SELECT 1 FROM ra_private_match_candidates c WHERE (c.kind,c.id)=(target_kind,target_id));
INSERT INTO ra_private_matches SELECT NEW.kind,NEW.id,kind,id FROM ra_private_match_candidates
WHERE true ON CONFLICT DO NOTHING;
INSERT INTO ra_private_refresh_closure VALUES(NEW.kind,NEW.id);
END`,
	}
}
