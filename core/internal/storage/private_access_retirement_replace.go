package storage

import (
	"context"
	"database/sql"
	"maps"
	"strconv"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// privateAccessReplacements maps a legacy trigger name to the DDL that
// replaces it. Several legacy triggers can share one replacement; the fence
// transaction installs each named trigger once.
type privateAccessReplacements map[string][]string

const receiptAccessBump = `UPDATE receipt_access_epoch SET version=version+1 WHERE singleton=1;`

// privateAccessRetirementReplacements returns the exact replacement for each
// legacy trigger that still carries live behaviour. Only triggers present in
// this workspace are ever matched, so optional tables need no special case.
func privateAccessRetirementReplacements(ctx context.Context, tx *sql.Tx) (privateAccessReplacements, error) {
	out := privateAccessReplacements{}
	for name, ddl := range briefLoopIndependentTriggers() {
		out[name] = []string{ddl}
	}
	maps.Copy(out, workLifecycleIndependentTriggers())
	receipts, err := sqliteTableExists(ctx, tx, "receipt_access_epoch")
	if err != nil {
		return nil, err
	}
	if !receipts {
		return out, nil
	}
	out["receipt_access_wakeup_insert"] = []string{receiptAccessIndependentWakeupInsert()}
	out["receipt_access_cross_wakeup_mention"] = []string{`CREATE TRIGGER receipt_access_cross_wakeup_match AFTER INSERT ON ra_private_matches
WHEN NEW.source_kind='wakeup' AND NEW.target_kind='wakeup' BEGIN ` + receiptAccessBump + ` END`}
	// The legacy edge, identity, external-edge and tombstone inputs of the
	// receipt closure are all folded into the independent closure, spellings
	// and retained tombstones; a change to any of them invalidates receipts.
	var inputs []string
	for _, table := range []string{"ra_private_closure", "ra_private_spellings", "ra_private_provenance_tombstones"} {
		for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
			inputs = append(inputs, `CREATE TRIGGER receipt_access_`+table+`_`+strings.ToLower(op)+` AFTER `+op+` ON `+table+` BEGIN `+receiptAccessBump+` END`)
		}
	}
	for _, legacy := range []string{"resource_access_edges", "resource_access_identities", "resource_access_external_edges", "resource_access_tombstones"} {
		for _, op := range []string{"insert", "update", "delete"} {
			out["receipt_access_"+legacy+"_"+op] = inputs
		}
	}
	return out, nil
}

// receiptAccessIndependentWakeupInsert keeps the released insert invalidation
// in both directions: a spelling the projection already reached for the new
// wakeup, a navigational ref to it, or a ref from it to a known identity.
func receiptAccessIndependentWakeupInsert() string {
	key := func(value string) string {
		return `unhex(anx_resource_atom_key(CAST(` + value + ` AS BLOB)))`
	}
	return `CREATE TRIGGER receipt_access_wakeup_insert AFTER INSERT ON agent_wakeups WHEN
 EXISTS (SELECT 1 FROM ra_private_spellings WHERE atom IN (` + key("NEW.wakeup_id") + `,` + key("('wakeup:'||NEW.wakeup_id)") + `))
 OR EXISTS (SELECT 1 FROM ref_edges WHERE target_type='wakeup' AND target_id=NEW.wakeup_id COLLATE NOCASE)
 OR EXISTS (SELECT 1 FROM json_each(anx_resource_json_refs(CAST(json_array(json(NEW.refs_json),NEW.trigger_text,NEW.thread_title,NEW.failure_reason) AS BLOB))) j
 CROSS JOIN ra_private_identities i WHERE ` + receiptWakeupIdentityMatch("j.value") + `)
 BEGIN ` + receiptAccessBump + ` END`
}

// privateAccessAtomBodyGCQuery deletes, within one key range, the stored atom
// bodies no card-update manifest node or retained provenance atom names. The
// manifest guard is the one the legacy body GC used (cardUpdateManifestAtomGCGuard).
func privateAccessAtomBodyGCQuery(hasManifest bool) string {
	guard := ""
	if hasManifest {
		guard = cardUpdateManifestAtomGCGuard
	}
	return `DELETE FROM resource_access_atom_bodies WHERE atom_key IN (
 SELECT b.atom_key FROM resource_access_atom_bodies b
 WHERE b.atom_key>?1 AND b.atom_key<=?2
 AND NOT EXISTS(SELECT 1 FROM temp.ra_private_retained_bodies r WHERE r.atom_key=b.atom_key))` + guard
}

// privateAccessRetainedBodiesSQL materializes the externalized keys retained
// provenance names, so the GC probe is one primary-key seek per body.
func privateAccessRetainedBodiesSQL() string {
	prefix := resourceaccess.AtomBodyPrefix
	return `CREATE TEMP TABLE IF NOT EXISTS ra_private_retained_bodies(atom_key BLOB PRIMARY KEY) WITHOUT ROWID;
DELETE FROM temp.ra_private_retained_bodies;
INSERT INTO temp.ra_private_retained_bodies
SELECT DISTINCT unhex(substr(stored_ref,` + strconv.Itoa(len(prefix)+1) + `)) FROM ra_private_provenance_atoms
WHERE length(stored_ref)=` + strconv.Itoa(resourceaccess.AtomBodyRefLen()) + ` AND substr(stored_ref,1,` + strconv.Itoa(len(prefix)) + `)='` + prefix + `'
AND unhex(substr(stored_ref,` + strconv.Itoa(len(prefix)+1) + `)) IS NOT NULL ON CONFLICT DO NOTHING;`
}
