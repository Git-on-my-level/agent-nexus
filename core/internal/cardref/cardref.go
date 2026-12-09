// Package cardref holds the one SQL rule that turns a card ref spelling into
// the canonical card id. Storage triggers and primitive reads share it, so a
// decision written under card:<id> and an ask naming card:<handle> meet.
package cardref

// IDSQL resolves a card:<id|handle|alias> ref expression to cards.id, or NULL
// for anything else. An exact id wins, then the normalized handle, then a
// retired handle alias. anx_normalize_handle is the long-standing scalar
// function every supported binary registers.
func IDSQL(ref string) string {
	suffix := `substr(` + ref + `,6)`
	return `CASE WHEN substr(` + ref + `,1,5)='card:' THEN COALESCE(
	   (SELECT id FROM cards WHERE id=` + suffix + `),
	   (SELECT id FROM cards WHERE handle=anx_normalize_handle(` + suffix + `) AND trim(COALESCE(handle,''))<>''),
	   (SELECT resource_id FROM resource_handle_aliases WHERE resource_type='card' AND alias_handle=anx_normalize_handle(` + suffix + `))) END`
}
