package resourceaccess

import "strconv"

// Long atoms are stored once in resource_access_atom_bodies and referenced from
// resource_access_edges by a fixed-size sentinel. Short atoms stay inline so
// equality lookups keep seeing the original text. The threshold is bytes: a
// long legacy ID is still indexed, only its storage is keyed.
const LongAtomBytes = 256

// AtomBodyPrefix marks an externalized edge. It is distinct from the prose
// candidate prefix. A legacy ID that only looks like this sentinel stays
// inline (ref_external=0) and is hashed as itself.
const AtomBodyPrefix = "$anx-ref-body$"

// AtomBodyRefLen is the stored length of a well-formed sentinel: the prefix
// plus the 64-character SHA-256 hex of the original atom.
func AtomBodyRefLen() int { return len(AtomBodyPrefix) + 64 }

func sentinelShapeSQL(ref string) string {
	return "length(" + ref + ")=" + strconv.Itoa(AtomBodyRefLen()) +
		" AND substr(" + ref + ",1," + strconv.Itoa(len(AtomBodyPrefix)) + ")='" + AtomBodyPrefix + "'"
}

// StoredAtomKeySQL is the NOCASE atom digest of a stored edge. External rows
// contribute the digest embedded in the sentinel, which is the digest of the
// original atom, not of the sentinel text.
func StoredAtomKeySQL(ref, external string) string {
	return "CASE WHEN " + external + "=1 AND " + sentinelShapeSQL(ref) +
		" THEN lower(substr(" + ref + "," + strconv.Itoa(len(AtomBodyPrefix)+1) +
		")) ELSE anx_resource_atom_key(CAST(" + ref + " AS BLOB)) END"
}

// StoredAtomBodySQL returns the original atom bytes. Inline rows are the
// target text. External rows load the shared body. Legacy trigger definitions
// can request the original SQL until migration 164 rewrites them.
func StoredAtomBodySQL(ref, external string, decode bool) string {
	return "CASE WHEN " + external + "=1 AND " + sentinelShapeSQL(ref) +
		" THEN (SELECT " + storedBodyColumnSQL("body", "atom_key", decode) + " FROM resource_access_atom_bodies WHERE atom_key=unhex(substr(" + ref + "," + strconv.Itoa(len(AtomBodyPrefix)+1) +
		"))) ELSE CAST(" + ref + " AS BLOB) END"
}

// StoredTextReferenceMatchSQL matches a stored edge atom. A missing external
// body fails closed (treated as a match) so prose cannot become public when
// its body cannot be read. Inline atoms use the ordinary matcher.
func StoredTextReferenceMatchSQL(ref, external, target string, decode bool) string {
	body := StoredAtomBodySQL(ref, external, decode)
	return textMatchSQL(body, external+"=1 AND ("+body+") IS NULL", target)
}

// ProvedAtomBodySQL resolves an edge target without reading ref_external.
// Triggers on other tables outlive an edges rebuild, so they recognize a
// sentinel by the body that proves it instead of by the flag column.
func ProvedAtomBodySQL(ref string, decode bool) string {
	return "CASE WHEN " + provedSentinelSQL(ref, decode) +
		" THEN (SELECT " + storedBodyColumnSQL("body", "atom_key", decode) + " FROM resource_access_atom_bodies WHERE atom_key=unhex(substr(" + ref + "," + strconv.Itoa(len(AtomBodyPrefix)+1) +
		"))) ELSE CAST(" + ref + " AS BLOB) END"
}

// ProvedTextReferenceMatchSQL is StoredTextReferenceMatchSQL for callers that
// cannot rely on the ref_external column.
func ProvedTextReferenceMatchSQL(ref, target string, decode bool) string {
	body := ProvedAtomBodySQL(ref, decode)
	return textMatchSQL(body, provedSentinelSQL(ref, decode)+" AND ("+body+") IS NULL", target)
}

func provedSentinelSQL(ref string, decode bool) string {
	start := strconv.Itoa(len(AtomBodyPrefix) + 1)
	return sentinelShapeSQL(ref) + " AND EXISTS(SELECT 1 FROM resource_access_atom_bodies b WHERE b.atom_key=unhex(substr(" + ref + "," + start + ")) AND anx_resource_atom_key(" + storedBodyColumnSQL("b.body", "b.atom_key", decode) + ")=lower(substr(" + ref + "," + start + ")))"
}

func storedBodyColumnSQL(body, key string, decode bool) string {
	if decode {
		return AtomBodySQL(body, key)
	}
	return body
}

func textMatchSQL(bodyExpr, missing, target string) string {
	body := "(" + bodyExpr + ")"
	// LIKE does not match a BLOB, and CAST to TEXT stops at the first NUL.
	// The prose prefix is in the leading bytes, so the candidate test uses
	// TEXT while the matcher keeps the original BLOB, NULs included.
	return "(CASE WHEN (" + missing + ") THEN 1 ELSE (CAST(" + body + " AS TEXT) LIKE '" + textReferencePrefix + "%' AND anx_resource_text_has_ref(CAST(" + body + " AS BLOB),CAST(" + target + " AS BLOB))) END)"
}

// EdgeMatchesOriginalAtomSQL is true when an edge stores atom either inline
// or as that atom's external sentinel.
func EdgeMatchesOriginalAtomSQL(ref, external, atom string) string {
	return "(" + ref + "=" + atom + " OR (" + external + "=1 AND " + ref + "='" + AtomBodyPrefix + "'||anx_resource_atom_key(CAST(" + atom + " AS BLOB))))"
}

// LongInlineAtomSQL selects an edge whose target is still the raw long atom.
func LongInlineAtomSQL(ref, external string) string {
	return external + "=0 AND length(CAST(" + ref + " AS BLOB))>" + strconv.Itoa(LongAtomBytes)
}

// LongAtomSentinelSQL is the sentinel for a SQL atom expression.
func LongAtomSentinelSQL(atom string) string {
	return "'" + AtomBodyPrefix + "'||anx_resource_atom_key(CAST(" + atom + " AS BLOB))"
}
