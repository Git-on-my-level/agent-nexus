package storage

import (
	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storagecodec"
)

// Preserve the atoms lost by the exact, verified card manifest prune.
// A later source replacement clears them in the same transaction, matching
// the released rebuild behavior. Encoding-only changes preserve the atoms.
func privateAccessArtifactHistoryTriggers() string {
	oldManifest := resourceaccess.ManifestColumnSQL("OLD.", "content_refs_json")
	newManifest := resourceaccess.ManifestColumnSQL("NEW.", "content_refs_json")
	oldAtoms := resourceaccess.ReferenceSQLAtoms(oldManifest, true)
	newAtoms := resourceaccess.ReferenceSQLAtoms(newManifest, true)
	prune := artifactManifestPruneCondition(true, true)
	rebuild := "NOT (" + prune + ")"
	if storagecodec.StorageCompressionPhase2 {
		rebuild = "NOT (" + artifactManifestEncodingOnly + ") AND " + rebuild
	}
	clear := `DELETE FROM ra_private_provenance_atoms WHERE source_kind='artifact' AND source_id=OLD.id;`
	return `CREATE TRIGGER IF NOT EXISTS ra_private_pruned_artifact_retain
BEFORE UPDATE OF content_refs_json ON artifacts
WHEN instr(` + oldManifest + `,'$anx-ref-text$')>0 AND (` + prune + `) BEGIN
INSERT INTO ra_private_provenance_atoms
SELECT 'artifact',OLD.id,` + resourceaccess.LongAtomSentinelSQL("j.value") + `,CAST(j.value AS BLOB)
FROM (SELECT value FROM json_each(` + oldAtoms + `)
      EXCEPT SELECT value FROM json_each(` + newAtoms + `)) j
WHERE j.value<>'' ON CONFLICT DO NOTHING;
END;
CREATE TRIGGER IF NOT EXISTS ra_private_pruned_artifact_replace
BEFORE UPDATE OF id,refs_json,metadata_json,content_refs_json,trash_reason ON artifacts
WHEN EXISTS(SELECT 1 FROM ra_private_provenance_atoms WHERE source_kind='artifact' AND source_id=OLD.id)
AND (` + rebuild + `) BEGIN ` + clear + ` END;
CREATE TRIGGER IF NOT EXISTS ra_private_pruned_artifact_delete
BEFORE DELETE ON artifacts BEGIN ` + clear + ` END;`
}
