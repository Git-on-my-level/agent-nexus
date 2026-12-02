package storage

import (
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

// Keep the released phase-zero predicate as an independent equivalence oracle.
func legacyPrivateAccessUnrebuildable(hasPM bool) string {
	// Compare against the same atoms that the canonical writers extract.
	// CAST keeps legacy BLOB/NUL bytes intact through the driver's SQL functions.
	body := resourceaccess.StoredAtomBodySQL("e.target_ref", "e.ref_external", true)
	match := func(from, condition, value string, structured bool) string {
		// A missed canonical match retains the existing edge atom. The oracle
		// deduplicates it if a canonical contributor supplies it too.
		return `EXISTS(SELECT 1 FROM (SELECT ` + value + ` input FROM ` + from + ` WHERE ` + condition + ` LIMIT 8) s
CROSS JOIN json_each(` + resourceaccess.ReferenceSQLAtoms("s.input", structured) + `) j
WHERE anx_resource_atom_key(CAST(j.value AS BLOB))=anx_resource_atom_key(` + body + `))`
	}
	var series []string
	for _, table := range []string{"series_points", "series_daily", "series_live_daily"} {
		state := "last_state"
		if table == "series_points" {
			state = "state"
		}
		series = append(series, match(table+" s",
			`s.series=json_extract(e.source_id,'$[0]') AND s.labels=json_extract(e.source_id,'$[1]')`,
			`json_array(json(s.labels),s.`+state+`)`, true))
	}
	var cases []string
	cases = append(cases, `WHEN 'series' THEN NOT (`+strings.Join(series, " OR ")+`)`)
	sources := append(append([]resourceaccess.OwnershipSource{}, resourceaccess.OwnershipSources...), resourceaccess.FilterOwnershipSources()...)
	var history []string
	for _, source := range sources {
		condition := `s.` + source.ID + `=e.source_id`
		switch source.Kind {
		case "artifact", "document_revision":
			from, where := source.Table+" s", `s.document_id=e.source_id`
			if source.Kind == "artifact" {
				from = `document_revisions r CROSS JOIN artifacts s ON s.id=r.artifact_id`
				where = `r.document_id=e.source_id`
			}
			for _, column := range source.Columns {
				value := resourceaccess.ManifestColumnSQL("s.", column)
				if source.Kind == "artifact" {
					value = `CASE WHEN NOT EXISTS(SELECT 1 FROM document_revisions other WHERE other.artifact_id=s.id AND other.document_id<>r.document_id)
AND NOT EXISTS(SELECT 1 FROM card_revisions cr WHERE cr.artifact_id=s.id) THEN ` + value + ` END`
				}
				history = append(history, match(from, where, value, strings.HasSuffix(column, "_json")))
			}
			if source.Kind == "artifact" {
				var live []string
				for _, column := range source.Columns {
					live = append(live, match(source.Table+" s", condition, resourceaccess.ManifestColumnSQL("s.", column), strings.HasSuffix(column, "_json")))
				}
				cases = append(cases, `WHEN 'artifact' THEN NOT (`+strings.Join(live, " OR ")+`)`)
				continue
			}
		case "brief_progress":
			cases = append(cases, `WHEN 'brief_progress' THEN NOT `+
				match(source.Table+" s", condition, "s.plan_provenance_json", true))
			continue
		}
		cases = append(cases, `WHEN '`+source.Kind+`' THEN NOT EXISTS(SELECT 1 FROM `+source.Table+` s WHERE `+condition+`)`)
	}
	cases = append(cases, `WHEN 'document_history' THEN NOT (`+strings.Join(history, " OR ")+`)`)
	cases = append(cases, `WHEN 'brief_loop' THEN NOT EXISTS(SELECT 1 FROM events s JOIN cards c ON c.id=substr(json_extract(s.payload_json,'$.subject_ref'),6)
WHERE s.id=substr(CAST(`+body+` AS TEXT),7) AND s.type='run_recorded' AND json_extract(s.payload_json,'$.subject_ref')='card:'||c.id AND 'loop-facts/'||c.id=e.source_id)`)
	if hasPM {
		cases = append(cases, `WHEN 'pm' THEN NOT EXISTS(SELECT 1 FROM pm_records WHERE id=e.source_id)`)
	}
	return `CASE e.source_kind ` + strings.Join(cases, " ") + ` ELSE 1 END`
}
