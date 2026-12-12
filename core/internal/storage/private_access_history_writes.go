package storage

import (
	"context"
	"database/sql"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
)

const privateAccessRetainHistory = `(EXISTS(SELECT 1 FROM ra_private_roots)
OR EXISTS(SELECT 1 FROM ra_private_closure)
OR NOT EXISTS(SELECT 1 FROM ra_private_migration WHERE phase=3))`

var privateAccessSeriesSources = []struct{ table, state string }{
	{"series_points", "state"},
	{"series_daily", "last_state"},
	{"series_live_daily", "last_state"},
}

func privateAccessSeriesAtoms(row, state string) string {
	return resourceaccess.ReferenceSQLAtoms("json_array(json("+row+".labels),"+row+"."+state+")", true)
}

// Replace only Release A's own triggers when upgrading an early build.
// The independent writer installs its own captures with its matcher programs.
func upgradePrivateAccessHistoryTriggers(ctx context.Context, tx *sql.Tx) error {
	var upgraded bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema
WHERE name='ra_private_history_series_points_delete' AND instr(sql,?)>0)
OR EXISTS(SELECT 1 FROM ra_private_independent WHERE enabled=1)`, privateAccessRetainHistory).Scan(&upgraded); err != nil || upgraded {
		return err
	}
	for _, trigger := range privateAccessHistoryTriggers() {
		name := strings.Fields(trigger)[2]
		if _, err := tx.ExecContext(ctx, "DROP TRIGGER IF EXISTS "+name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, trigger); err != nil {
			return err
		}
	}
	return nil
}

// A retained atom can become unrebuildable after the backfill passes its key.
// Capture outgoing contributors before losing their canonical values. The
// released writer still determines the lifetime of the aggregate edge.
func privateAccessHistoryTriggers() []string {
	return privateAccessHistoryPrograms(retainPrivateAccessAtoms)
}

// privateAccessIndependentHistoryTriggers capture the same contributors from
// the outgoing row itself rather than from the legacy edge ledger, so they
// keep working once resource_access_edges is retired. Every extracted atom is
// retained: an atom the legacy ledger never stored can only add a match.
func privateAccessIndependentHistoryTriggers() []string {
	// Series contributors are already retained by the independent series
	// matcher (ra_private_match_series_*), so only revisions and pruned
	// card manifests need a capture here.
	var triggers []string
	for _, trigger := range privateAccessHistoryPrograms(retainPrivateAccessAtomsIndependent) {
		if !strings.HasPrefix(strings.Fields(trigger)[2], "ra_private_history_series_") {
			triggers = append(triggers, trigger)
		}
	}
	return triggers
}

func privateAccessHistoryPrograms(retain func(kind, id, atoms string) string) []string {
	retainPrivateAccessAtoms := retain
	var triggers []string
	for _, series := range privateAccessSeriesSources {
		capture := retainPrivateAccessAtoms("series", `json_array(OLD.series,OLD.labels)`, privateAccessSeriesAtoms("OLD", series.state))
		for _, change := range []struct{ op, guard string }{
			{"DELETE", ""},
			{"UPDATE OF series,labels," + series.state,
				" AND (OLD.series IS NOT NEW.series OR OLD.labels IS NOT NEW.labels OR OLD." + series.state + " IS NOT NEW." + series.state + ")"},
		} {
			op, _, _ := strings.Cut(change.op, " ")
			triggers = append(triggers, `CREATE TRIGGER ra_private_history_`+series.table+"_"+strings.ToLower(op)+
				` BEFORE `+change.op+` ON `+series.table+` WHEN `+privateAccessRetainHistory+change.guard+` BEGIN `+capture+` END`)
		}
	}

	var revision []string
	for _, source := range resourceaccess.OwnershipSources {
		if source.Kind != "document_revision" && source.Kind != "artifact" {
			continue
		}
		for _, column := range source.Columns {
			value := resourceaccess.ManifestColumnSQL("OLD.", column)
			if source.Kind == "artifact" {
				value = `(SELECT ` + resourceaccess.ManifestColumnSQL("a.", column) + ` FROM artifacts a WHERE a.id=OLD.artifact_id)`
			}
			revision = append(revision, retainPrivateAccessAtoms("document_history", "OLD.document_id",
				resourceaccess.ReferenceSQLAtoms(value, strings.HasSuffix(column, "_json"))))
		}
	}
	triggers = append(triggers, `CREATE TRIGGER ra_private_history_revision_delete BEFORE DELETE ON document_revisions WHEN `+
		privateAccessRetainHistory+` BEGIN `+strings.Join(revision, "\n")+` END`)

	oldManifest := resourceaccess.ManifestColumnSQL("OLD.", "content_refs_json")
	newManifest := resourceaccess.ManifestColumnSQL("NEW.", "content_refs_json")
	triggers = append(triggers, `CREATE TRIGGER ra_private_history_card_prune
BEFORE UPDATE OF content_refs_json ON artifacts
WHEN CASE WHEN `+privateAccessRetainHistory+` THEN (
OLD.content_refs_json IS NOT NULL AND NEW.content_refs_json IS NOT NULL
AND instr(`+oldManifest+`,'$anx-ref-text$')>0 AND instr(`+newManifest+`,'$anx-ref-text$')=0
AND EXISTS(SELECT 1 FROM card_revisions cr WHERE cr.artifact_id=OLD.id AND cr.content_hash=OLD.content_hash)
) ELSE 0 END
BEGIN `+retainPrivateAccessAtoms("artifact", "OLD.id", resourceaccess.ReferenceSQLAtoms(oldManifest, true))+` END`)
	return triggers
}

func retainPrivateAccessAtoms(kind, id, atoms string) string {
	body := resourceaccess.StoredAtomBodySQL("e.target_ref", "e.ref_external", true)
	return `INSERT INTO ra_private_provenance_atoms
SELECT e.source_kind,e.source_id,e.target_ref,` + body + `
FROM json_each(` + atoms + `) j CROSS JOIN resource_access_edges e
WHERE e.source_kind='` + kind + `' AND e.source_id=` + id + `
AND e.target_ref IN (j.value,` + resourceaccess.LongAtomSentinelSQL("j.value") + `)
AND (e.ref_external=1 OR e.target_ref=j.value) ON CONFLICT DO NOTHING;`
}

func retainPrivateAccessAtomsIndependent(kind, id, atoms string) string {
	return `INSERT INTO ra_private_provenance_atoms
SELECT '` + kind + `',` + id + `,` + resourceaccess.LongAtomSentinelSQL("j.value") + `,CAST(j.value AS BLOB)
FROM json_each(` + atoms + `) j WHERE j.value<>'' ON CONFLICT DO NOTHING;`
}
