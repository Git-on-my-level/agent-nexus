package primitives

import (
	"agent-nexus-core/internal/resourceaccess"
)

// Bound the work for ad hoc inputs that have no source key.
const privateAccessPendingLimit = "128"

func privateAccessReached(kind, id string) string {
	return `EXISTS(SELECT 1 FROM main.resource_access_admission_owners membership
WHERE membership.ledger=2 AND membership.kind=` + kind + ` AND membership.id=CAST(` + id + ` AS TEXT))`
}

func privateAccessSeeded(kind, id string) string {
	// The cursor includes the owner label. An equal vertex may still have
	// unseeded labels, so only strictly earlier vertices have been copied.
	return `NOT EXISTS(SELECT 1 FROM main.ra_private_pending_scan s
WHERE s.phase=0 OR s.phase=1 AND (s.last_kind IS NULL OR (s.last_kind,s.last_id)<=(` + kind + `,CAST(` + id + ` AS TEXT))))`
}

// Exact source labels are written synchronously. A reached source is still
// fenced until its seed cursor and its own spelling job have passed it;
// incoming edges have already contributed their labels in the writer.
func privateAccessPendingVertex(scope AccessScope, kind, id string) string {
	independent := privateAccessPendingLegacyOwnerVisible(scope, kind, id)
	if kind == "'event'" {
		independent = `CASE WHEN ` + privateAccessPendingEventDenied(scope, id) + ` THEN 0 ELSE ` + independent + ` END`
	}
	return `CASE WHEN ` + privateAccessIndependent + ` THEN ` + independent + `
WHEN NOT COALESCE(` + resourceaccess.CompactReaderSQL + `,0) THEN 0
WHEN NOT (` + privateAccessReached(kind, id) + `) THEN 1
ELSE (` + privateAccessSeeded(kind, id) + ` AND NOT (` + privateAccessUnprovenSource(kind, id) + `)) END`
}

// Keep the released row proof during independent comparison. The independent
// scan and writer use canonical inputs even while this serving fence is active.
func privateAccessPendingLegacyOwnerVisible(scope AccessScope, kind, id string) string {
	return `NOT EXISTS(SELECT 1 FROM main.resource_access_admission_owners o
WHERE o.ledger=2 AND (o.kind,o.id)=(` + kind + `,CAST(` + id + ` AS TEXT))
AND (` + candidateRootConstraintSQL(scope, "o") + `))`
}

func privateAccessUnprovenSource(kind, id string) string {
	return `EXISTS(SELECT 1 FROM main.ra_private_change_log j
WHERE (j.kind,j.id)=(` + kind + `,CAST(` + id + ` AS TEXT)) AND j.stage<3)`
}

// Enumerate only dirty sources after seeding. The membership branch covers
// incomplete installs, including a workspace previously switched on mid-seed.
func privateAccessPendingRows(scope AccessScope) string {
	const pending = privateAccessOn + ` AND NOT (` + privateAccessReady + `)`
	const compact = `COALESCE(` + resourceaccess.CompactReaderSQL + `,0)`
	return `SELECT kind,id FROM (
WITH pending AS MATERIALIZED (SELECT 1 WHERE ` + pending + ` AND NOT (` + privateAccessIndependent + `)),
unseeded AS MATERIALIZED (
SELECT 1 FROM pending WHERE NOT ` + compact + ` OR EXISTS(SELECT 1 FROM main.ra_private_pending_scan WHERE phase<2))
SELECT j.kind,j.id FROM pending CROSS JOIN main.ra_private_change_log j INDEXED BY ra_private_unproven
WHERE j.stage<3 AND ` + privateAccessReached("j.kind", "j.id") + `
UNION ALL SELECT a.kind,a.id FROM unseeded CROSS JOIN main.resource_access_admission_owners a
WHERE a.ledger=2 AND (NOT ` + compact + ` OR NOT (` + privateAccessSeeded("a.kind", "a.id") + `))
UNION ALL SELECT o.kind,o.id FROM (SELECT 1 WHERE ` + pending + ` AND ` + privateAccessIndependent + `)
CROSS JOIN main.resource_access_admission_owners o WHERE o.ledger=2 AND (` + candidateRootConstraintSQL(scope, "o") + `))`
}

// Historical wakeups can inherit via canonical parents that predate graph
// entries. The two indexed parent probes use the historical scan's own keys.
func privateAccessPendingWakeup(id, thread, trigger, created, rowID string) string {
	return `NOT EXISTS(SELECT 1 FROM main.ra_private_change_log j
WHERE (j.kind,j.id)=('thread',` + thread + `) AND (j.stage<5 OR j.stage=5 AND
(j.cursor1 IS NULL OR (j.cursor1,j.cursor2)<(` + created + `,` + id + `)))
AND ` + privateAccessReached("'thread'", thread) + `)
AND NOT EXISTS(SELECT 1 FROM main.ra_private_change_log j
WHERE (j.kind,j.id)=('event',` + trigger + `) AND (j.stage<5 OR j.stage=5 AND
(j.cursor1 IS NULL OR j.cursor1<` + rowID + `))
AND ` + privateAccessReached("'event'", trigger) + `)`
}

// Ad hoc JSON and endpoint selectors have no source key. Use the synchronous
// spelling indexes to test the bounded candidates, including spellings that
// the private scan has yet to publish. Any exhausted budget denies the row.
func privateAccessPendingSpelling(scope AccessScope, alias string) string {
	return `CASE WHEN ` + privateAccessIndependent + ` THEN NOT (` +
		privateAccessPendingLegacyOwnerVisible(scope, alias+".kind", alias+".id") + `)
ELSE (` + privateAccessReached(alias+".kind", alias+".id") + ` AND (
NOT (` + privateAccessSeeded(alias+".kind", alias+".id") + `)
OR ` + privateAccessUnprovenSource(alias+".kind", alias+".id") + `
OR NOT (` + privateAccessOwnerVisible(scope, alias+".kind", alias+".id") + `))) END`
}

func privateAccessBoundedSpellings(from, hit string) string {
	return `(SELECT count(*)<=` + privateAccessPendingLimit + ` AND COALESCE(max(` + hit + `),0)=0
FROM (SELECT s.kind,s.id,s.ref ` + from + ` LIMIT 1+` + privateAccessPendingLimit + `) k)`
}

func privateAccessPendingRef(scope AccessScope, value string, folded bool) string {
	match := `s.ref=` + value
	if folded {
		match = `s.atom=unhex(` + resourceaccess.AtomKeySQL(value) + `)`
	}
	return `CASE WHEN ` + value + ` IS NULL OR ` + value + `='' THEN 1
WHEN NOT COALESCE(` + resourceaccess.CompactReaderSQL + `,0) THEN 0
ELSE ` + privateAccessBoundedSpellings(`FROM main.resource_access_admission_spellings s WHERE `+match+` AND s.is_ref=1`,
		privateAccessPendingSpelling(scope, "k")) + ` END`
}

func privateAccessPendingAtom(scope AccessScope, atom string) string {
	hit := privateAccessPendingSpelling(scope, "k")
	exact := privateAccessBoundedSpellings(`FROM main.resource_access_admission_spellings s
WHERE s.atom=unhex(`+resourceaccess.AtomKeySQL(atom)+`)`, hit)
	prose := `(WITH RECURSIVE probes(probe) AS MATERIALIZED (
SELECT value FROM json_each(` + resourceaccess.ProseStartsSQL(atom) + `)
UNION ALL SELECT ` + resourceaccess.ProseNextSQL(atom, "q.probe") + `
FROM probes q CROSS JOIN main.resource_access_admission_prose_prefixes n ON n.atom=unhex(json_extract(q.probe,'$.prefix'))
LIMIT 1+` + privateAccessPendingLimit + `)
SELECT CASE WHEN (SELECT count(*) FROM probes)>` + privateAccessPendingLimit + ` THEN 0 ELSE ` +
		privateAccessBoundedSpellings(`FROM probes q CROSS JOIN json_each(q.probe,'$.keys') b
CROSS JOIN main.resource_access_admission_spellings s ON s.prose_atom=unhex(b.value) AND s.is_ref=1`,
			`CASE WHEN `+resourceaccess.TextReferenceMatchSQL(atom, "k.ref")+` THEN `+hit+` ELSE 0 END`) + ` END)`
	return `(` + exact + ` AND ` + prose + `)`
}

func privateAccessPendingAtoms(scope AccessScope, atoms string) string {
	return `CASE WHEN NOT COALESCE(` + resourceaccess.CompactReaderSQL + `,0) THEN 0
WHEN length(CAST(` + atoms + ` AS BLOB))>262144 THEN 0
ELSE (SELECT count(*)<=` + privateAccessPendingLimit + ` AND COALESCE(min(` +
		privateAccessPendingAtom(scope, "j.value") + `),1)=1
FROM (SELECT value FROM json_each(` + atoms + `) LIMIT 1+` + privateAccessPendingLimit + `) j) END`
}
