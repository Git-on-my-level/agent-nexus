package primitives

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agent-nexus-core/internal/resourceaccess"
)

var privateShadowSchema = `
CREATE TABLE shadow.ra_private_roots(
  kind TEXT NOT NULL, id TEXT NOT NULL, unconditional INTEGER NOT NULL, owner NOT NULL,
  PRIMARY KEY(kind,id,unconditional,owner)
) WITHOUT ROWID;
CREATE TABLE shadow.ra_private_closure(
  kind TEXT NOT NULL, id TEXT NOT NULL, unconditional INTEGER NOT NULL, owner NOT NULL,
  PRIMARY KEY(kind,id,unconditional,owner)
) WITHOUT ROWID;
CREATE TABLE shadow.ra_private_spellings(
  mode TEXT NOT NULL, kind TEXT NOT NULL, id TEXT NOT NULL, ref TEXT NOT NULL,
  is_ref INTEGER NOT NULL, atom BLOB NOT NULL, prose_atom BLOB NOT NULL,
  PRIMARY KEY(kind,id,mode,ref,is_ref)
) WITHOUT ROWID;
CREATE INDEX shadow.ra_private_spelling_atom ON ra_private_spellings(atom,mode,kind,id);
CREATE INDEX shadow.ra_private_spelling_ref ON ra_private_spellings(ref,is_ref,mode,kind,id);
CREATE INDEX shadow.ra_private_spelling_prose ON ra_private_spellings(prose_atom,is_ref,mode,kind,id,ref);
CREATE VIEW shadow.ra_private_selector_spellings AS
SELECT kind,id,ref,is_ref,atom,prose_atom FROM ra_private_spellings WHERE mode='selector';
CREATE VIEW shadow.ra_private_prose_prefixes AS
SELECT DISTINCT unhex(p.value) atom FROM ra_private_selector_spellings s
JOIN json_each(` + resourceaccess.ProsePrefixesSQL("s.ref") + `) p WHERE s.is_ref=1;
CREATE TABLE shadow.ra_private_matches(
  source_kind TEXT NOT NULL, source_id TEXT NOT NULL, target_kind TEXT NOT NULL, target_id TEXT NOT NULL,
  PRIMARY KEY(target_kind,target_id,source_kind,source_id)
) WITHOUT ROWID;
`

func openPrivateShadowSource(path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(absolute, "/tmp/") {
		return nil, fmt.Errorf("source path must be under /tmp")
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(resolved, "/tmp/") {
		return nil, fmt.Errorf("source must resolve to a regular SQLite copy under /tmp")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("source must be a regular file under /tmp")
	}
	// immutable avoids creating WAL/SHM files or updating read marks. A
	// checkpointed, stationary copy is required for a complete snapshot.
	if wal, err := os.Stat(resolved + "-wal"); err == nil && wal.Size() != 0 {
		return nil, fmt.Errorf("source has a nonempty WAL; provide a checkpointed copy")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	db, err := sql.Open("sqlite", privateShadowURI(resolved, "mode=ro&immutable=1"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func privateShadowURI(path, options string) string {
	return (&url.URL{Scheme: "file", Path: path, RawQuery: options}).String()
}

type privateShadowQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type privateShadowBuild struct {
	elapsed time.Duration
	rounds  int
}

func buildPrivateShadow(ctx context.Context, db *sql.DB, outputDir string) (privateShadowBuild, error) {
	timer := time.Now()
	var result privateShadowBuild
	path := filepath.Join(outputDir, "shadow.sqlite")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return result, err
	}
	if err := file.Close(); err != nil {
		return result, err
	}
	if _, err := db.ExecContext(ctx, `ATTACH ? AS shadow`, privateShadowURI(path, "mode=rw")); err != nil {
		return result, err
	}
	if _, err := db.ExecContext(ctx, privateShadowSchema); err != nil {
		return result, err
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO shadow.ra_private_roots
SELECT 'thread',id,0,json_extract(body_json,'$.pm_actor_id') FROM threads
WHERE COALESCE(json_extract(body_json,'$.pm_actor_id'),'')<>''
UNION SELECT kind,id,0,owner FROM resource_access_tombstones
UNION SELECT 'artifact',id,1,'' FROM artifacts WHERE content_refs_json IS NULL;`); err != nil {
		return result, err
	}

	expanded := map[denialTarget]bool{}
	for {
		frontier := newPrivateShadowMatcher()
		for {
			vertices, err := privateShadowVertices(ctx, db, expanded)
			if err != nil {
				return result, err
			}
			if len(vertices) == 0 {
				break
			}
			if err := privateShadowExpand(ctx, db, vertices, frontier); err != nil {
				return result, err
			}
			for _, vertex := range vertices {
				expanded[vertex] = true
			}
		}
		if !frontier.hasAtoms() {
			break
		}
		if err := privateShadowScan(ctx, db, frontier); err != nil {
			return result, err
		}
		result.rounds++
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO shadow.ra_private_closure
WITH RECURSIVE reached(kind,id,unconditional,owner) AS (
  SELECT kind,id,unconditional,owner FROM shadow.ra_private_roots
  UNION
  SELECT m.source_kind,m.source_id,r.unconditional,r.owner
  FROM reached r JOIN shadow.ra_private_matches m ON m.target_kind=r.kind AND m.target_id=r.id
)
SELECT * FROM reached;`); err != nil {
		return result, err
	}
	result.elapsed = time.Since(timer)
	return result, nil
}

func privateShadowVertices(ctx context.Context, db *sql.DB, expanded map[denialTarget]bool) ([]denialTarget, error) {
	rows, err := db.QueryContext(ctx, `
SELECT kind,id FROM shadow.ra_private_roots
UNION SELECT source_kind,source_id FROM shadow.ra_private_matches`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var vertices []denialTarget
	for rows.Next() {
		var vertex denialTarget
		if err := rows.Scan(&vertex.kind, &vertex.id); err != nil {
			return nil, err
		}
		if !expanded[vertex] {
			vertices = append(vertices, vertex)
		}
	}
	return vertices, rows.Err()
}

func privateShadowExpand(ctx context.Context, db *sql.DB, vertices []denialTarget, frontier *privateShadowMatcher) error {
	for start := 0; start < len(vertices); start += privateShadowChunk {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		for _, vertex := range vertices[start:min(start+privateShadowChunk, len(vertices))] {
			if err := privateShadowExpandVertex(ctx, tx, vertex, frontier); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("expand %s: %w", vertex.kind, err)
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func privateShadowExpandVertex(ctx context.Context, tx *sql.Tx, vertex denialTarget, frontier *privateShadowMatcher) error {
	for _, edge := range resourceaccess.StructuralOwnershipEdges {
		if edge[0] == vertex.kind {
			query := `SELECT '` + edge[1] + `',` + edge[4] + ` FROM main.` + edge[2] + ` WHERE ` + edge[3] + `=? AND COALESCE(` + edge[4] + `,'')<>''`
			if err := privateShadowLink(ctx, tx, vertex, query, vertex.id); err != nil {
				return err
			}
		}
	}
	switch vertex.kind {
	case "event":
		if err := privateShadowLink(ctx, tx, vertex, `SELECT 'document',d.id FROM events e JOIN documents d ON d.thread_id=e.thread_id WHERE e.id=? AND e.type='message_posted' AND COALESCE(e.thread_id,'')<>''`, vertex.id); err != nil {
			return err
		}
	case "card":
		if err := privateShadowLink(ctx, tx, vertex, `SELECT 'external_key',`+privateShadowTrimmedKey+` FROM work_evidence_index WHERE card_id=? AND `+privateShadowExternalKey, vertex.id); err != nil {
			return err
		}
	case resourceaccess.DocumentHistoryKind:
		if err := privateShadowLink(ctx, tx, vertex, `SELECT 'document',?`, vertex.id); err != nil {
			return err
		}
	}
	return privateShadowAddSpellings(ctx, tx, vertex, frontier)
}

const privateShadowInsertMatch = `INSERT INTO shadow.ra_private_matches(source_kind,source_id,target_kind,target_id) `

func privateShadowLink(ctx context.Context, q privateShadowQuery, target denialTarget, from string, args ...any) error {
	_, err := q.ExecContext(ctx, privateShadowInsertMatch+`SELECT child.*,?,? FROM (`+from+`) child WHERE true ON CONFLICT DO NOTHING`,
		append([]any{target.kind, target.id}, args...)...)
	return err
}

// The optional PM store initializes separately from the canonical workspace.
func privateShadowHasPM(ctx context.Context, db *sql.DB) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM main.sqlite_schema WHERE type='table' AND name='pm_records')").Scan(&exists)
	return exists, err
}
