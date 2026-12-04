package primitives

import "agent-nexus-core/internal/resourceaccess"

// Follow exact typed references from a bounded event ancestry to a current
// independent thread root. This proves a denial before the sparse scan labels
// existing dependents. Unresolved spellings and exhausted walks still need
// the pending fence's released proof.
func privateAccessPendingEventDenied(scope AccessScope, id string) string {
	const atoms = `json_each(CASE WHEN
COALESCE(length(CAST(source.refs_json AS BLOB)),0)+COALESCE(length(CAST(source.payload_json AS BLOB)),0)+
COALESCE(length(CAST(source.trash_reason AS BLOB)),0)<=8192 THEN
CASE field.value WHEN 2 THEN `
	const fields = ` CROSS JOIN json_each('[0,1,2]') field
CROSS JOIN `
	refs := fields + atoms + resourceaccess.ReferenceSQLAtoms("source.trash_reason", false) + " ELSE " +
		resourceaccess.ReferenceSQLAtoms("CASE field.value WHEN 0 THEN source.refs_json ELSE source.payload_json END", true) + " END ELSE '[]' END) atom"
	targetIDs := func(kind, key string) string {
		// Exact binary seeks prove a subset of the released case-folded
		// spelling matches. Match the canonical handle's partial index.
		return `SELECT ` + key + ` UNION ALL SELECT id FROM main.` + kind + `s
WHERE handle IS NOT NULL AND trim(handle)<>'' AND handle=` + key
	}
	return `EXISTS(WITH RECURSIVE walk(id) AS (
SELECT CAST(` + id + ` AS TEXT)
UNION
SELECT target.id FROM walk w CROSS JOIN main.events source ON source.id=w.id` + refs + `
CROSS JOIN main.events target ON target.id IN (` + targetIDs("event", "substr(atom.value,7)") + `)
WHERE substr(atom.value,1,6)='event:' AND length(atom.value)>6
LIMIT 16
), thread_keys(id) AS (
SELECT source.thread_id FROM walk w CROSS JOIN main.events source ON source.id=w.id
UNION ALL SELECT target.id FROM walk w CROSS JOIN main.events source ON source.id=w.id` + refs + `
CROSS JOIN main.threads target ON target.id IN (` + targetIDs("thread", "substr(atom.value,8)") + `)
WHERE substr(atom.value,1,7)='thread:' AND length(atom.value)>7
)
SELECT 1 FROM thread_keys k CROSS JOIN main.threads current ON current.id=k.id
CROSS JOIN main.ra_private_roots o ON o.kind='thread' AND o.id=k.id
AND o.unconditional=0 AND o.owner IS json_extract(current.body_json,'$.pm_actor_id')
WHERE ` + candidateRootConstraintSQL(scope, "o") + `)`
}
