package primitives

import (
	"context"
	"database/sql"
	"errors"

	"agent-nexus-core/internal/resourceaccess"
)

// settledPrivateWrite reports whether the independent projection alone may
// decide private ownership inside this write transaction. A pending scan
// (a queued re-match, or a stage-0 rebuild that has cleared the closure)
// unsettles it, also once the legacy ledger is retired: a purge is
// irreversible and must not miss a protected descendant the pass has yet
// to reach. A retired workspace has no legacy path, so it refuses the purge
// with ErrPrivateAccessSettling (retryable) until the scan drains.
func settledPrivateWrite(ctx context.Context, tx *accessTx) (bool, error) {
	var mode string
	var settled bool
	// A workspace without the projection (or its control row) keeps the
	// legacy path; only the retired probe below can refuse.
	if err := tx.QueryRowContext(ctx, resourceaccess.PrivateReadProofSQL).Scan(&mode, &settled); err == nil && settled {
		return true, nil
	}
	var retired bool
	if err := tx.QueryRowContext(ctx, "SELECT "+resourceaccess.PrivateLegacyRetiredSQL).Scan(&retired); err != nil {
		return false, err
	}
	if retired {
		return false, resourceaccess.ErrPrivateAccessSettling
	}
	return false, nil
}

// preserveSettledPurgedAccess proves the protected descendants of a purged
// resource by walking ref_edges from it at purge time, in both directions
// (an event references its thread; a board references its cards), and the
// projection's own reference matches (prose and payload mentions), through
// vertices the projection holds as private to an owner of the purged
// resource. Each descendant keeps its owners and identity spellings as
// tombstones, so its evidence stays hidden after the ownership edges go.
// The walk is bounded by that private subtree; each step is an index seek.
func preserveSettledPurgedAccess(ctx context.Context, tx *accessTx, kind, id string) error {
	const descendants = `WITH RECURSIVE _anx_owners(owner) AS MATERIALIZED (
 SELECT owner FROM main.ra_private_closure WHERE kind=?1 AND id=?2),
_anx_desc(kind,id) AS (
 SELECT ?1,?2
 UNION SELECT e.source_type,e.source_id FROM _anx_desc d
  JOIN main.ref_edges e INDEXED BY idx_ref_edges_access_target ON e.target_type=d.kind AND e.target_id=d.id COLLATE NOCASE
  WHERE EXISTS(SELECT 1 FROM main.ra_private_closure c WHERE c.kind=e.source_type AND c.id=e.source_id AND c.owner IN _anx_owners)
 UNION SELECT e.target_type,e.target_id FROM _anx_desc d
  JOIN main.ref_edges e ON e.source_type=d.kind AND e.source_id=d.id
  WHERE EXISTS(SELECT 1 FROM main.ra_private_closure c WHERE c.kind=e.target_type AND c.id=e.target_id AND c.owner IN _anx_owners)
 UNION SELECT m.source_kind,m.source_id FROM _anx_desc d
  JOIN main.ra_private_matches m ON m.target_kind=d.kind AND m.target_id=d.id
  WHERE EXISTS(SELECT 1 FROM main.ra_private_closure c WHERE c.kind=m.source_kind AND c.id=m.source_id AND c.owner IN _anx_owners)),
_anx_orphans(kind,id,owner) AS MATERIALIZED (
 SELECT DISTINCT c.kind,c.id,c.owner FROM _anx_desc d JOIN main.ra_private_closure c ON c.kind=d.kind AND c.id=d.id),
_anx_orphan_refs(kind,id,ref) AS MATERIALIZED (
 SELECT DISTINCT d.kind,d.id,j.value FROM _anx_orphans d
 LEFT JOIN main.ra_private_identities i ON i.kind=d.kind AND i.resource_id=d.id
 LEFT JOIN main.work_metadata m ON d.kind='card' AND m.card_id=d.id AND m.authority<>'nexus'
 JOIN json_each(json_array(d.id,i.ref,json_extract(m.metadata_json,'$.source.url'))) j
 WHERE d.kind NOT LIKE 'filter/%' AND d.kind NOT IN ('work_evidence_record','work_evidence_alias','document_history') AND j.value IS NOT NULL AND j.value<>'')
`
	maintenance := CanonicalMaintenanceContext(ctx)
	if _, err := tx.ExecContext(maintenance, descendants+`INSERT INTO ra_private_provenance_tombstones(kind,id,ref,owner)
 SELECT p.kind,p.id,r.ref,p.owner FROM _anx_orphans p JOIN _anx_orphan_refs r ON r.kind=p.kind AND r.id=p.id WHERE true
 ON CONFLICT DO NOTHING`, kind, id); err != nil {
		return err
	}
	// Until the legacy ledger is dropped it remains the source the provenance
	// mirror copies from; keep it complete so a rollback reads the same set.
	var legacy string
	err := tx.QueryRowContext(maintenance, `SELECT name FROM sqlite_schema WHERE type='table' AND name='resource_access_tombstones'`).Scan(&legacy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(maintenance, descendants+`INSERT OR IGNORE INTO resource_access_tombstones(kind,id,ref,owner)
 SELECT p.kind,p.id,r.ref,p.owner FROM _anx_orphans p JOIN _anx_orphan_refs r ON r.kind=p.kind AND r.id=p.id`, kind, id)
	return err
}
