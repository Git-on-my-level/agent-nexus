package storage

import (
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// Neither identity expansion nor root derivation reads the admission ledger.
// Canonical aliases and retained tombstones remain available after purges.
func privateAccessMatcherSpellingTriggers() string {
	const absent = `NOT EXISTS(SELECT 1 FROM ra_private_closure
WHERE (kind,id)=(OLD.kind,OLD.id))`
	return `CREATE TRIGGER ra_private_matcher_spelling_insert AFTER INSERT ON ra_private_closure
WHEN (SELECT count(*) FROM (SELECT 1 FROM ra_private_closure WHERE (kind,id)=(NEW.kind,NEW.id) LIMIT 2))=1
BEGIN ` + privateAccessPublishSpellings("NEW.kind", "NEW.id") + ` END;
CREATE TRIGGER ra_private_matcher_spelling_delete AFTER DELETE ON ra_private_closure
WHEN ` + absent + ` BEGIN
DELETE FROM ra_private_spellings WHERE (kind,id)=(OLD.kind,OLD.id);
END;`
}

func privateAccessPublishSpellings(kind, id string) string {
	const navigable = `k NOT LIKE 'filter/%'
AND k NOT IN ('work_evidence_record','work_evidence_alias','external_key','document_history','brief_progress')`
	const rawSelector = `k NOT LIKE 'filter/%'
AND k NOT IN ('brief_loop','plan','work_evidence_record','work_evidence_alias','external_key')`
	identities := privateAccessIdentityValues(kind, id)
	publications := `SELECT ` + id + ` v WHERE ` + kind + `='external_key'
UNION SELECT ref FROM ra_private_provenance_tombstones WHERE (kind,id)=(` + kind + `,` + id + `)
AND (kind='external_key' OR ref LIKE 'http://%' OR ref LIKE 'https://%')
UNION SELECT json_extract(metadata_json,'$.source.url') FROM work_metadata
WHERE ` + kind + `='card' AND card_id=` + id + ` AND authority<>'nexus'`
	spellings := `WITH
vertex(k,i) AS (VALUES(` + kind + `,` + id + `)),
identities(v) AS MATERIALIZED (` + identities + `),
publications(v) AS MATERIALIZED (` + publications + `),
names(v) AS (SELECT ` + id + ` UNION SELECT v FROM identities),
spellings(mode,ref,is_ref) AS (
	SELECT 'exact',i,0 FROM vertex WHERE ` + navigable + ` AND k<>'plan'
	UNION ALL SELECT 'exact',k||':'||v,1 FROM vertex CROSS JOIN names WHERE ` + navigable + `
	UNION ALL SELECT 'navigation',v,1 FROM vertex CROSS JOIN names WHERE ` + navigable + `
	UNION ALL SELECT 'mention',k||':'||v,1 FROM vertex CROSS JOIN identities WHERE ` + navigable + ` AND v<>''
	UNION ALL SELECT 'published',v,0 FROM publications
	UNION ALL SELECT 'selector',i,0 FROM vertex WHERE ` + rawSelector + `
	UNION ALL SELECT 'selector',CASE WHEN k='external_key' OR k='card' AND (v LIKE 'http://%' OR v LIKE 'https://%')
	THEN v ELSE k||':'||v END,1 FROM vertex CROSS JOIN names
	WHERE (` + navigable + ` OR k='external_key') AND v<>''
	UNION ALL SELECT 'selector','doc:'||v,1 FROM vertex CROSS JOIN names WHERE k='document' AND v<>''
	UNION ALL SELECT 'selector',v,1 FROM vertex CROSS JOIN publications WHERE k='card' AND v<>''
)
SELECT k kind,i id,mode,ref,is_ref FROM vertex CROSS JOIN spellings WHERE ref IS NOT NULL AND ref<>''
AND EXISTS(SELECT 1 FROM ra_private_closure c WHERE (c.kind,c.id)=(vertex.k,vertex.i))`
	// Mention matching and selector matching use distinct candidate keys. Both
	// confirm the full Unicode boundary with the shared text matcher.
	mentionBucket := `substr(ref,1,instr(ref,':'))||anx_resource_mention_bucket(CAST(substr(ref,instr(ref,':')+1) AS BLOB))`
	return `INSERT INTO ra_private_spellings(kind,id,mode,ref,is_ref,atom,prose_atom)
SELECT kind,id,mode,ref,is_ref,unhex(` + privateAccessAtomSQL + `),
unhex(CASE WHEN mode='mention' THEN ` + resourceaccess.AtomKeySQL(mentionBucket) + ` ELSE ` + privateAccessProseSQL + ` END)
FROM (` + spellings + `) WHERE true ON CONFLICT DO NOTHING;`
}

func privateAccessIdentityValues(kind, id string) string {
	values := []string{
		`SELECT a.alias_handle FROM resource_handle_aliases a WHERE (a.resource_type,a.resource_id)=(` + kind + `,` + id + `)`,
		`SELECT t.ref FROM ra_private_provenance_tombstones t WHERE (t.kind,t.id)=(` + kind + `,` + id + `)`,
		`SELECT w.ref FROM ra_private_provenance_wakeups w WHERE ` + kind + `='wakeup' AND w.id=` + id + ` AND w.navigation=1`,
	}
	for _, source := range resourceaccess.OwnershipSources {
		switch source.Kind {
		case "work_evidence_record", "work_evidence_alias", "brief_progress":
			continue
		}
		from := " FROM " + source.Table + " WHERE " + kind + "='" + source.Kind + "' AND " + source.ID + "=" + id
		values = append(values, "SELECT CAST("+source.ID+" AS TEXT)"+from)
		switch source.Kind {
		case "thread", "board", "card", "topic", "document", "event", "artifact", "run":
			values = append(values, "SELECT handle"+from)
		case "document_revision", "card_revision":
			parent := strings.TrimSuffix(source.Kind, "_revision")
			values = append(values, "SELECT COALESCE(NULLIF(p.handle,''),p.id)||'-r'||r.revision_number FROM "+
				parent+"s p JOIN "+source.Table+" r ON r."+parent+"_id=p.id WHERE "+
				kind+"='"+source.Kind+"' AND r.revision_id="+id)
		}
	}
	return strings.Join(values, " UNION ")
}

func privateAccessMatcherRootTriggers() []string {
	var programs []string
	for _, source := range []struct{ table, kind, columns string }{
		{"threads", "'thread'", "id,body_json"},
		{"artifacts", "'artifact'", "id,content_refs_json"},
		{"ra_private_provenance_tombstones", "@kind", "kind,id,owner"},
	} {
		for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
			event := op
			if op == "UPDATE" {
				event += " OF " + source.columns
			}
			body := ""
			changes := []string{}
			if op != "INSERT" {
				body += privateAccessRefreshRoot(strings.ReplaceAll(source.kind, "@", "OLD."), "OLD.id")
			}
			if op != "DELETE" {
				body += privateAccessRefreshRoot(strings.ReplaceAll(source.kind, "@", "NEW."), "NEW.id")
			}
			if op == "UPDATE" {
				for _, column := range strings.Split(source.columns, ",") {
					old, next := "OLD."+column, "NEW."+column
					if source.table == "threads" && column == "body_json" {
						old, next = "json_extract("+old+",'$.pm_actor_id')", "json_extract("+next+",'$.pm_actor_id')"
					}
					if source.table == "artifacts" && column == "content_refs_json" {
						old, next = "("+old+" IS NULL)", "("+next+" IS NULL)"
					}
					changes = append(changes, old+" IS NOT "+next)
				}
				event += " ON " + source.table + " WHEN " + strings.Join(changes, " OR ")
			} else {
				event += " ON " + source.table
			}
			programs = append(programs, "CREATE TRIGGER ra_private_matcher_roots_"+source.table+"_"+strings.ToLower(op)+
				" AFTER "+event+" BEGIN "+body+" END")
		}
	}
	return programs
}

func privateAccessRefreshRoot(kind, id string) string {
	key := "(kind,id)=(" + kind + ",CAST(" + id + " AS TEXT))"
	roots := `SELECT 0 unconditional,json_extract(body_json,'$.pm_actor_id') owner FROM threads
WHERE id=` + id + ` AND ` + kind + `='thread' AND COALESCE(json_extract(body_json,'$.pm_actor_id'),'')<>''
UNION SELECT 1,'' FROM artifacts WHERE id=` + id + ` AND ` + kind + `='artifact' AND content_refs_json IS NULL
UNION SELECT 0,owner FROM ra_private_provenance_tombstones WHERE ` + key
	return `DELETE FROM ra_private_roots WHERE ` + key + ` AND (unconditional,owner) NOT IN (` + roots + `);
INSERT INTO ra_private_roots SELECT ` + kind + `,CAST(` + id + ` AS TEXT),unconditional,owner FROM (` + roots + `)
WHERE true ON CONFLICT DO NOTHING;
INSERT INTO ra_private_refresh_closure SELECT ` + kind + `,CAST(` + id + ` AS TEXT)
WHERE ` + id + ` IS NOT NULL AND (changes()>0 OR EXISTS(SELECT 1 FROM ra_private_closure WHERE ` + key + `));`
}
