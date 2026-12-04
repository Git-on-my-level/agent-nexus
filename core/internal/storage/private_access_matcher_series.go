package storage

import (
	"agent-nexus-core/internal/resourceaccess"
)

func privateAccessSeriesID(row string) string {
	return "json_array(" + row + ".series," + row + ".labels)"
}

func privateAccessRetainIndependentSeriesHistory() string {
	// A scan may have yet to capture a point that predates preparation.
	return "(" + privateAccessRetainHistory() + " OR EXISTS(SELECT 1 FROM ra_private_pending_scan))"
}

// A series retains contributors across point correction and compaction.
// Persist each row's contribution, and probe only that row's atoms on writes.
// A background pass re-evaluates the merged provenance against new spellings.
func privateAccessSeriesMatcherTriggers() []string {
	var programs []string
	for _, source := range privateAccessSeriesSources {
		id := privateAccessSeriesID("NEW")
		atoms := privateAccessSeriesAtoms("NEW", source.state)
		changed := "(OLD.series,OLD.labels,OLD." + source.state + ") IS NOT (NEW.series,NEW.labels,NEW." + source.state + ")"
		retain := privateAccessRetainIndependentSeriesHistory()
		recordNew := "1"
		if source.table != "series_points" {
			// A retention rollup copies the last raw point. When settled and
			// unrestricted, reuse that point's already retained contributions.
			// Standalone rollup writes may still introduce their own atoms.
			recordNew = "(" + retain + " OR NOT EXISTS(SELECT 1 FROM series_points p " +
				"WHERE (p.series,p.labels,p.ts)=(NEW.series,NEW.labels,NEW.last_ts) AND p.state IS NEW.last_state))"
		}
		probe := privateAccessAtomMatches("SELECT j.value,2 FROM json_each(" + atoms + ") j")
		body := privateAccessRecordSeriesAtoms("NEW", source.state, "", "1") + `
INSERT INTO ra_private_matches
SELECT 'series',` + id + `,kind,id FROM (` + probe + `) WHERE true ON CONFLICT DO NOTHING;
INSERT INTO ra_private_refresh_closure SELECT 'series',` + id + ` WHERE changes()>0;`
		programs = append(programs,
			"CREATE TRIGGER ra_private_match_"+source.table+"_insert AFTER INSERT ON "+source.table+" WHEN "+recordNew+" BEGIN "+body+" END",
			"CREATE TRIGGER ra_private_match_"+source.table+"_update AFTER UPDATE OF series,labels,"+source.state+
				" ON "+source.table+" WHEN "+recordNew+" AND "+changed+" BEGIN "+body+" END",
			"CREATE TRIGGER ra_private_match_"+source.table+"_before_update BEFORE UPDATE OF series,labels,"+source.state+
				" ON "+source.table+" WHEN "+retain+" AND "+changed+" BEGIN "+
				privateAccessRecordSeriesAtoms("OLD", source.state, "", "1")+" END",
			"CREATE TRIGGER ra_private_match_"+source.table+"_delete BEFORE DELETE ON "+source.table+" WHEN "+retain+" BEGIN "+
				privateAccessRecordSeriesAtoms("OLD", source.state, "", "1")+" END")
	}
	id := privateAccessSeriesID("OLD")
	programs = append(programs, `CREATE TRIGGER ra_private_match_series_labels_delete AFTER DELETE ON series_labels BEGIN
DELETE FROM ra_private_provenance_atoms WHERE source_kind='series' AND source_id=`+id+`;
DELETE FROM ra_private_matches WHERE source_kind='series' AND source_id=`+id+`;
INSERT INTO ra_private_refresh_closure SELECT 'series',`+id+` WHERE changes()>0;
END`)
	return programs
}

func privateAccessRecordSeriesAtoms(row, state, from, where string) string {
	return `INSERT INTO ra_private_provenance_atoms
SELECT 'series',` + privateAccessSeriesID(row) + "," + resourceaccess.LongAtomSentinelSQL("j.value") + `,CAST(j.value AS BLOB)
FROM ` + from + "json_each(" + privateAccessSeriesAtoms(row, state) + `) j
WHERE ` + where + ` AND j.value<>'' ON CONFLICT DO NOTHING;`
}
