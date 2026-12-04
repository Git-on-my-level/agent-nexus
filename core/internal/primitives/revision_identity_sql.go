package primitives

import (
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
	"modernc.org/sqlite"
)

// Keep this residual equality for stored legacy strings. SQLite NOCASE can
// stop at an embedded NUL, whereas the released atom key compares all bytes.
func foldedIdentitySQL(column, value string) string {
	return column + `=` + value + ` COLLATE NOCASE AND ` +
		resourceaccess.AtomKeySQL(column) + `=` + resourceaccess.AtomKeySQL(value)
}

func savedIdentityAliasesSQL(kind, value string) string {
	key := quoteSQLText(kind)
	// The routing view supplies candidate IDs only. The calling query admits
	// the revision and parent before using lifecycle or presentation metadata.
	// Pin the tombstone index so SQLite seeks both kind and ref instead of
	// walking every tombstone of the requested kind via the primary key.
	return `SELECT resource_id FROM revision_alias_positions WHERE resource_type=` + key +
		` AND alias_handle<>'' AND ` + foldedIdentitySQL("alias_handle", value) +
		` UNION ALL SELECT id FROM resource_access_tombstones INDEXED BY idx_resource_access_tombstones_kind_ref WHERE kind=` + key +
		` AND ref<>'' AND ` + foldedIdentitySQL("ref", value)
}

func canonicalParentCandidatesSQL(spec revisionRefKind, value string) string {
	return `SELECT id FROM ` + spec.parents + ` WHERE ` + foldedIdentitySQL("id", value) +
		` UNION ALL SELECT id FROM ` + spec.parents + ` WHERE handle<>'' AND ` + foldedIdentitySQL("handle", value)
}

func canonicalRevisionIdentitySQL(spec revisionRefKind, value string) string {
	// Explicit IDs and aliases do not need a valid virtual handle. A virtual
	// candidate must reproduce the stored spelling, including legacy parents
	// with an empty handle, and seek the revision by (parent, number).
	parent := `CAST(unhex(json_extract(parts.value,'$[0]')) AS TEXT)`
	number := `json_extract(parts.value,'$[1]')`
	return `SELECT revision_id FROM ` + spec.revisions + ` WHERE revision_id<>'' AND ` + foldedIdentitySQL("revision_id", value) +
		` UNION ALL ` + savedIdentityAliasesSQL(spec.parentKind+"_revision", value) +
		` UNION ALL SELECT r.revision_id FROM json_each(anx_stored_revision_handle(CAST(` + value + ` AS BLOB))) parts
CROSS JOIN ` + spec.revisions + ` r ON r.` + spec.parentColumn + ` IN (` + canonicalParentCandidatesSQL(spec, parent) + `)
AND r.revision_number=` + number + `
CROSS JOIN ` + spec.parents + ` p ON p.id=r.` + spec.parentColumn + `
WHERE ` + foldedIdentitySQL(`COALESCE(NULLIF(p.handle,''),p.id)||'-r'||r.revision_number`, value)
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("anx_stored_revision_handle", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		raw, ok := args[0].([]byte)
		if !ok {
			return "[]", nil
		}
		value := string(raw)
		split := max(strings.LastIndex(value, "-r"), strings.LastIndex(value, "-R"))
		if split < 0 {
			return "[]", nil
		}
		n, err := strconv.ParseInt(value[split+2:], 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != value[split+2:] {
			return "[]", nil
		}
		// Encode the parent bytes so historical non-UTF-8 IDs survive JSON.
		out, err := json.Marshal([][2]any{{hex.EncodeToString(raw[:split]), n}})
		return string(out), err
	})
}
