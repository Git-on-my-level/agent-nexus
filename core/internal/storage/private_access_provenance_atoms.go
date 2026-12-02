package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"

	"agent-nexus-core/internal/resourceaccess"
)

var privateAccessProvenanceCandidatesSQL = map[bool]string{
	false: privateAccessProvenanceCandidates(false),
	true:  privateAccessProvenanceCandidates(true),
}

var privateAccessProvenanceInputSQL = privateAccessProvenanceInputs()

// The probes use the original LIMIT and access paths independently per field.
func privateAccessProvenanceInputs() map[string]string {
	const historyKind = resourceaccess.DocumentHistoryKind
	contributors := map[string][]string{}
	addContributor := func(kind, from, condition, value string, structured bool) {
		contributors[kind] = append(contributors[kind], `SELECT CAST(coalesce(input,'') AS BLOB),`+strconv.FormatBool(structured)+`
FROM (SELECT `+value+` input FROM `+from+` WHERE `+condition+` LIMIT 8)`)
	}
	for _, table := range []string{"series_points", "series_daily", "series_live_daily"} {
		state := "last_state"
		if table == "series_points" {
			state = "state"
		}
		addContributor("series", table+" s",
			`s.series=json_extract(?1,'$[0]') AND s.labels=json_extract(?1,'$[1]')`,
			`json_array(json(s.labels),s.`+state+`)`, true)
	}
	for _, source := range resourceaccess.OwnershipSources {
		from, condition := source.Table+" s", "s."+source.ID+"=?1"
		switch source.Kind {
		case "artifact":
			for _, column := range source.Columns {
				value := resourceaccess.ManifestColumnSQL("s.", column)
				structured := strings.HasSuffix(column, "_json")
				addContributor("artifact", from, condition, value, structured)
				addContributor(historyKind, `document_revisions r CROSS JOIN artifacts s ON s.id=r.artifact_id`,
					`r.document_id=?1`,
					`CASE WHEN NOT EXISTS(SELECT 1 FROM document_revisions other WHERE other.artifact_id=s.id AND other.document_id<>r.document_id)
AND NOT EXISTS(SELECT 1 FROM card_revisions cr WHERE cr.artifact_id=s.id) THEN `+value+` END`, structured)
			}
		case "document_revision":
			for _, column := range source.Columns {
				addContributor(historyKind, from, "s.document_id=?1",
					resourceaccess.ManifestColumnSQL("s.", column), strings.HasSuffix(column, "_json"))
			}
		case "brief_progress":
			addContributor(source.Kind, from, condition, "s.plan_provenance_json", true)
		}
	}
	queries := make(map[string]string, len(contributors))
	for kind, probes := range contributors {
		queries[kind] = strings.Join(probes, "\nUNION ALL ")
	}
	return queries
}

func privateAccessProvenanceCandidates(hasPM bool) string {
	var existenceCases []string
	sources := append(append([]resourceaccess.OwnershipSource{}, resourceaccess.OwnershipSources...), resourceaccess.FilterOwnershipSources()...)
	for _, source := range sources {
		switch source.Kind {
		case "artifact", "brief_progress":
			continue
		}
		existenceCases = append(existenceCases, `WHEN '`+source.Kind+`' THEN EXISTS(SELECT 1 FROM `+
			source.Table+` s WHERE s.`+source.ID+`=e.source_id)`)
	}
	if hasPM {
		existenceCases = append(existenceCases, `WHEN 'pm' THEN EXISTS(SELECT 1 FROM pm_records WHERE id=e.source_id)`)
	}
	body := resourceaccess.StoredAtomBodySQL("e.target_ref", "e.ref_external", true)
	return `WITH page AS MATERIALIZED (
 SELECT rowid,source_kind,source_id,target_ref,ref_external
 FROM resource_access_edges WHERE rowid BETWEEN ? AND ?
), sources AS MATERIALIZED (
 SELECT source_kind,source_id,CASE e.source_kind ` + strings.Join(existenceCases, " ") + ` ELSE 0 END rebuilt
 FROM (SELECT DISTINCT source_kind,source_id FROM page) e
)
SELECT e.rowid,e.source_kind,e.source_id,CASE WHEN e.source_kind IN ('series','artifact','document_history','brief_progress')
 THEN anx_resource_atom_key(` + body + `) END
FROM page e JOIN sources s USING(source_kind,source_id)
WHERE NOT s.rebuilt AND CASE e.source_kind WHEN 'brief_loop' THEN NOT EXISTS(
 SELECT 1 FROM events s JOIN cards c ON c.id=substr(json_extract(s.payload_json,'$.subject_ref'),6)
 WHERE s.id=substr(CAST(` + body + ` AS TEXT),7) AND s.type='run_recorded'
 AND json_extract(s.payload_json,'$.subject_ref')='card:'||c.id AND 'loop-facts/'||c.id=e.source_id
) ELSE 1 END
ORDER BY e.source_kind,e.source_id,e.rowid`
}

var privateAccessProvenanceInsertSQL = `INSERT INTO ra_private_provenance_atoms
SELECT e.source_kind,e.source_id,e.target_ref,` + resourceaccess.StoredAtomBodySQL("e.target_ref", "e.ref_external", true) + `
FROM json_each(?) j CROSS JOIN resource_access_edges e ON e.rowid=j.value
WHERE true ON CONFLICT DO NOTHING`

type provenanceSource struct{ kind, id string }

type provenanceInput struct {
	value      string
	structured bool
}

type provenanceSourceKeys struct {
	inputs []provenanceInput
	keys   map[string]struct{}
	bytes  int
}

// The cache is local to one workspace. Every page re-reads the bounded
// canonical inputs inside its write snapshot before reusing a set.
type privateAccessProvenanceCache struct {
	mu      sync.Mutex
	sources map[provenanceSource]provenanceSourceKeys
	bytes   int
}

func (cache *privateAccessProvenanceCache) clear() {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.sources = nil
	cache.bytes = 0
}

func (cache *privateAccessProvenanceCache) keysFor(ctx context.Context, tx *sql.Tx, source provenanceSource, query string) (map[string]struct{}, error) {
	rows, err := tx.QueryContext(ctx, query, source.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var inputs []provenanceInput
	for rows.Next() {
		var in provenanceInput
		if err := rows.Scan(&in.value, &in.structured); err != nil {
			return nil, err
		}
		inputs = append(inputs, in)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	prior, ok := cache.sources[source]
	if ok && slices.Equal(prior.inputs, inputs) {
		return prior.keys, nil
	}

	keys := make(map[string]struct{})
	bytes := len(source.kind) + len(source.id) + 128
	for _, input := range inputs {
		bytes += len(input.value) + 32
		extract := resourceaccess.ReferenceAtoms
		if input.structured {
			extract = resourceaccess.StructuredReferenceAtoms
		}
		for _, atom := range extract(input.value) {
			keys[resourceaccess.AtomKey(atom)] = struct{}{}
		}
	}
	bytes += len(keys) * 96
	const cacheBytes = 8 << 20
	delete(cache.sources, source)
	cache.bytes -= prior.bytes
	if bytes <= cacheBytes {
		if cache.sources == nil || cache.bytes+bytes > cacheBytes {
			cache.sources = make(map[provenanceSource]provenanceSourceKeys)
			cache.bytes = 0
		}
		cache.sources[source] = provenanceSourceKeys{inputs: inputs, keys: keys, bytes: bytes}
		cache.bytes += bytes
	}
	return keys, nil
}

func copyPrivateAccessProvenanceAtoms(ctx context.Context, tx *sql.Tx, first, last int64, hasPM bool, cache *privateAccessProvenanceCache) error {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	rows, err := tx.QueryContext(ctx, privateAccessProvenanceCandidatesSQL[hasPM], first, last)
	if err != nil {
		return err
	}
	defer rows.Close()
	type candidate struct {
		rowid   int64
		source  provenanceSource
		atomKey sql.NullString
	}
	var candidates []candidate
	for rows.Next() {
		var edge candidate
		if err := rows.Scan(&edge.rowid, &edge.source.kind, &edge.source.id, &edge.atomKey); err != nil {
			return err
		}
		candidates = append(candidates, edge)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var retained []int64
	var source provenanceSource
	var keys map[string]struct{}
	for _, edge := range candidates {
		if edge.atomKey.Valid {
			if edge.source != source {
				keys, err = cache.keysFor(ctx, tx, edge.source, privateAccessProvenanceInputSQL[edge.source.kind])
				if err != nil {
					return err
				}
				source = edge.source
			}
			if _, rebuilt := keys[edge.atomKey.String]; rebuilt {
				continue
			}
		}
		retained = append(retained, edge.rowid)
	}
	if len(retained) == 0 {
		return nil
	}
	encoded, err := json.Marshal(retained)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, privateAccessProvenanceInsertSQL, string(encoded))
	return err
}
