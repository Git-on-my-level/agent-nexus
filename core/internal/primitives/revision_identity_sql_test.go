package primitives

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"agent-nexus-core/internal/resourceaccess"
)

func TestCanonicalRevisionRoutingWithoutLegacyIdentityLedger(t *testing.T) {
	ctx := context.Background()
	ws, err := initializeTestWorkspace(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := ws.InitializePrivateAccessIndex(ctx); err != nil {
		t.Fatal(err)
	}
	privateAccessExec(t, ws, `
INSERT INTO documents(id,handle,title,head_revision_id,head_revision_number,created_at,created_by,updated_at,updated_by,archived_at)
VALUES('doc-id','Legacy._/Name','Legacy','RevisionID',7,'now','owner','now','owner','yesterday'),
      ('empty-handle','','Other','EmptyHandleRevision',8,'now','owner','now','owner',NULL);
INSERT INTO document_revisions(revision_id,document_id,revision_number,artifact_id,created_at,created_by)
VALUES('RevisionID','doc-id',7,'unused','now','owner'),
      ('EmptyHandleRevision','empty-handle',8,'unused','now','owner');
INSERT INTO resource_handle_aliases(id,resource_type,alias_handle,resource_id,canonical_handle,created_at)
VALUES('revision-alias','document_revision','Old-Revision','RevisionID','legacy-name-r7','now');
INSERT INTO resource_access_tombstones(kind,id,ref,owner)
VALUES('document_revision','RevisionID','retained-ref','owner');`)
	spec := revisionRefKinds["document_revision"]
	probes := []string{
		"revisionid", "LEGACY._/NAME-R7", "empty-handle-r8", "old-revision",
		"retained-ref", "doc-id-r7", "legacy._/name-r07", "absent",
	}
	read := func(query, input string) []string {
		t.Helper()
		rows, err := ws.DB().QueryContext(ctx, "SELECT DISTINCT candidate FROM ("+query+") ORDER BY candidate", input)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return ids
	}
	released := `SELECT resource_id AS candidate FROM resource_access_identities
WHERE kind='document_revision' AND ` + resourceaccess.AtomKeySQL("ref") + "=" + resourceaccess.AtomKeySQL("?1")
	want := make(map[string][]string, len(probes))
	for _, value := range probes {
		want[value] = read(released, value)
	}
	if want["old-revision"] == nil || want["LEGACY._/NAME-R7"] == nil || want["empty-handle-r8"] == nil {
		t.Fatalf("released fixtures lack the expected identity facts: %v", want)
	}
	privateAccessExec(t, ws, `DROP TABLE resource_access_identities;`)
	query := "SELECT revision_id AS candidate FROM (" + canonicalRevisionIdentitySQL(spec, "?1") + ")"
	for _, value := range probes {
		if got := read(query, value); !reflect.DeepEqual(got, want[value]) {
			t.Errorf("canonical routing of %q returned %v; released reader returned %v", value, got, want[value])
		}
	}
	for _, ref := range []string{"RevisionID", "LEGACY._/NAME-R7", "Old-Revision", "retained-ref"} {
		var active bool
		err := ws.DB().QueryRowContext(ctx, "SELECT "+nativeReferenceLifecycleSQL(ctx, "?1", true), "document_revision:"+ref).Scan(&active)
		if err != nil || active {
			t.Errorf("archived revision %q produced active=%t with %v", ref, active, err)
		}
	}
	query = "SELECT " + nativeReferenceLifecycleSQL(ctx, "?1", true)
	ctes := accessReaderCTEs(AccessScope{ActorID: "reader"}, query, nil, true, false, true, true)
	rows, err := ws.DB().QueryContext(ctx, "EXPLAIN QUERY PLAN WITH "+ctes+" "+query, "document_revision:legacy-name-r7")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	revisionSeek, parentSeek := false, false
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(detail, "MATERIALIZE documents") || strings.Contains(detail, "MATERIALIZE document_revisions") ||
			strings.Contains(detail, "SCAN access_revision") {
			t.Fatalf("independent routing scanned a canonical relation: %s", detail)
		}
		revisionSeek = revisionSeek || strings.Contains(detail, "idx_document_revisions_routing_id")
		parentSeek = parentSeek || strings.Contains(detail, "idx_documents_revision_routing_handle")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !revisionSeek || !parentSeek {
		t.Fatalf("independent routing omitted revision or parent seeks: revision=%t parent=%t", revisionSeek, parentSeek)
	}
}
