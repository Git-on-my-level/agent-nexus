package storage

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

var (
	compressionSQLToken = regexp.MustCompile("(?s)--[^\n]*|/\\*.*?(?:\\*/|$)|'(?:''|[^'])*'|\"(?:\"\"|[^\"])*\"|`(?:``|[^`])*`|\\[[^\\]]*\\]|[\\w$]+|[^\\s]")
	manifestColumn      = regexp.MustCompile(`\bcontent_refs_json\b`)
	atomBodyColumn      = regexp.MustCompile(`\bbody\b`)
	artifactRelation    = regexp.MustCompile(`\bartifacts\b`)
	atomBodyRelation    = regexp.MustCompile(`\bresource_access_atom_bodies\b`)
	rawProjection       = regexp.MustCompile(`(?:\bselect (?:distinct |all )?|\breturning |, |\. )\*`)
	triggerUpdateOf     = regexp.MustCompile(`\bupdate of [\w ,.]+? on \b`)
	manifestDecoder     = regexp.MustCompile(`\banx_storage_unz \( cast \( ` + manifestOperand + ` as blob \) , typeof \( ` + manifestOperand + ` \) \)`)
	manifestNullTest    = regexp.MustCompile(`\bcontent_refs_json is (?:not )?null\b`)
	atomBodyDecoder     = regexp.MustCompile(`\banx_storage_atom_body \( cast \( ` + bodyOperand + ` as blob \) , (?:[\w$]+ \. )?atom_key , typeof \( ` + bodyOperand + ` \) \)`)
	atomInsertTarget    = regexp.MustCompile(`\binto resource_access_atom_bodies \( atom_key , body \)`)
)

const (
	manifestOperand = `(?:[\w$]+ \. )?content_refs_json`
	bodyOperand     = `(?:[\w$]+ \. )?body`
)

func normalizeCompressionSQL(program string) string {
	tokens := compressionSQLToken.FindAllString(strings.ToLower(program), -1)
	kept := tokens[:0]
	for _, token := range tokens {
		if strings.HasPrefix(token, "--") || strings.HasPrefix(token, "/*") {
			continue
		}
		switch token[0] {
		case '\'':
			token = "''"
		case '"', '`', '[':
			token = token[1 : len(token)-1]
		}
		kept = append(kept, token)
	}
	return strings.Join(kept, " ")
}

// Verify the installed programs themselves. Rewriting a known expression is
// insufficient if another expression in the same program still reads raw data.
func verifyStorageCompression(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT type,name,sql FROM sqlite_schema
		WHERE type IN ('trigger','view') AND sql IS NOT NULL
		AND (instr(lower(sql),'content_refs_json')>0 OR instr(lower(sql),'artifacts')>0
			OR instr(lower(sql),'resource_access_atom_bodies')>0)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, name, program string
		if err := rows.Scan(&kind, &name, &program); err != nil {
			return err
		}
		if err := verifyCompressionProgram(kind, name, program); err != nil {
			return err
		}
	}
	return rows.Err()
}

func verifyCompressionProgram(kind, name, program string) error {
	program = normalizeCompressionSQL(program)
	if kind == "trigger" {
		// UPDATE OF registers a set of columns and does not read their values.
		if head, rest, ok := strings.Cut(program, " begin "); ok {
			program = triggerUpdateOf.ReplaceAllString(head, "on ") + " begin " + rest
		}
	}
	if name == "access_artifacts_update" || name == "ra_private_pruned_artifact_replace" {
		// The exact encoding-change guard intentionally compares physical bytes.
		program = strings.Replace(program, normalizeCompressionSQL(artifactManifestEncodingOnly), "1", 1)
	}
	wildcard := rawProjection.MatchString(program)
	program = manifestDecoder.ReplaceAllString(program, "decoded_manifest")
	program = manifestNullTest.ReplaceAllString(program, "manifest_present")
	if manifestColumn.MatchString(program) || (wildcard && artifactRelation.MatchString(program)) {
		return fmt.Errorf("%s %s still reads raw content_refs_json", kind, name)
	}
	if atomBodyRelation.MatchString(program) {
		program = atomBodyDecoder.ReplaceAllString(program, "decoded_atom")
		program = atomInsertTarget.ReplaceAllString(program, "into resource_access_atom_bodies")
		if atomBodyColumn.MatchString(program) || wildcard {
			return fmt.Errorf("%s %s still reads raw resource_access_atom_bodies.body", kind, name)
		}
	}
	return nil
}
