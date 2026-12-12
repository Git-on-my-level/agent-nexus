package primitives

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agent-nexus-core/internal/resourceaccess"
	"agent-nexus-core/internal/storage"
	"agent-nexus-core/internal/testutil/legacyaccessguard"
)

// A smoke clone is a restored copy of the fixture for consumers that write.
// The golden copy reads with the released reader; the settled copy keeps the
// switch on. Both start from one snapshot, so equal reads after the same
// mutation prove the settled consumer matches the pre-drop decision.
type privateAccessSmokeClone struct {
	ws    map[string]*storage.Workspace
	store map[string]*Store
}

type privateAccessSmokeMutation func(ctx context.Context, f *privateAccessSmokeFixture, ws *storage.Workspace, s *Store, pass string)

const (
	smokeGoldenPass  = "golden"
	smokeSettledPass = "settled"
)

// clone restores the fixture twice and applies mutate to each copy. The clone
// lives under the fixture's database path so the matrix guard also covers its
// reads.
func (f *privateAccessSmokeFixture) clone(name string, mutate privateAccessSmokeMutation) {
	f.t.Helper()
	ctx := context.Background()
	c := &privateAccessSmokeClone{ws: map[string]*storage.Workspace{}, store: map[string]*Store{}}
	for _, pass := range []string{smokeGoldenPass, smokeSettledPass} {
		root := f.ws.Layout().DatabasePath + "-smoke-" + name + "-" + pass
		f.must(os.MkdirAll(root, 0o755))
		f.exec(`VACUUM INTO ?`, filepath.Join(root, "state.sqlite"))
		content := storage.NewLayout(root).ArtifactContentDir
		f.must(os.MkdirAll(filepath.Dir(content), 0o755))
		f.must(os.CopyFS(content, os.DirFS(f.ws.Layout().ArtifactContentDir)))
		ws, err := storage.InitializeWorkspace(ctx, root)
		f.must(err)
		f.t.Cleanup(func() { ws.Close() })
		privateAccessDrain(f.t, ws)
		mode := map[string]string{smokeGoldenPass: "off", smokeSettledPass: "on"}[pass]
		_, err = ws.DB().Exec(`UPDATE ra_private_control SET mode=?`, mode)
		f.must(err)
		if pass == smokeSettledPass {
			requireSmokeSettled(f, ws)
			if f.dropped {
				f.retire(ws)
			}
		}
		s := NewTestStore(ws.DB(), ws.Layout().ArtifactContentDir)
		if mutate != nil {
			mutate(ctx, f, ws, s, pass)
			privateAccessDrain(f.t, ws)
			if pass == smokeSettledPass {
				requireSmokeSettled(f, ws)
			}
		}
		c.ws[pass], c.store[pass] = ws, s
	}
	if f.clones == nil {
		f.clones = map[string]*privateAccessSmokeClone{}
	}
	f.clones[name] = c
}

// guardSettled runs a settled write that decides access under its own guard:
// a purge must not consult the legacy ledger either.
func (f *privateAccessSmokeFixture) guardSettled(ws *storage.Workspace, pass, name string, write func() error) {
	f.t.Helper()
	if pass != smokeSettledPass {
		f.must(write())
		return
	}
	guard := legacyaccessguard.Enable(ws.Layout().DatabasePath)
	f.must(guard.ExemptWriterCTEs(context.Background(), ws.DB()))
	err := write()
	if denied := guard.Stop(); len(denied) != 0 {
		f.t.Fatalf("settled %s read the legacy ledger: %s", name, strings.Join(denied, "; "))
	}
	f.must(err)
}

func requireSmokeSettled(f *privateAccessSmokeFixture, ws *storage.Workspace) {
	f.t.Helper()
	var mode string
	var settled bool
	f.must(ws.DB().QueryRow(resourceaccess.PrivateReadProofSQL).Scan(&mode, &settled))
	if !settled {
		f.t.Fatalf("smoke clone is not settled (mode %s)", mode)
	}
}

// cloneStore returns the copy for the pass the matrix is running.
func (f *privateAccessSmokeFixture) cloneStore(name string) *Store {
	return f.clones[name].store[f.pass]
}

func (f *privateAccessSmokeFixture) prepareSmokeClones() {
	f.t.Helper()
	f.clone("purge", func(ctx context.Context, f *privateAccessSmokeFixture, ws *storage.Workspace, s *Store, pass string) {
		owner := WithPrivateAccessIndex(context.Background())
		_, _, err := s.TrashDocument(owner, "owner", f.privateDoc, "smoke")
		f.must(err)
		// Trashing can retract a closure label, which queues a pass; the
		// purge under test runs once the projection is settled again.
		privateAccessDrain(f.t, ws)
		if pass == smokeSettledPass {
			requireSmokeSettled(f, ws)
		}
		f.guardSettled(ws, pass, "purge", func() error { return s.PurgeDocument(owner, f.privateDoc) })
		// A board references its cards: its purge must keep them private.
		boardID := f.privateBoard["id"].(string)
		_, err = s.TrashBoard(owner, "owner", boardID, "smoke")
		f.must(err)
		privateAccessDrain(f.t, ws)
		f.guardSettled(ws, pass, "board purge", func() error { return s.PurgeBoard(owner, boardID) })
	})
	f.clone("series", func(ctx context.Context, f *privateAccessSmokeFixture, ws *storage.Workspace, _ *Store, _ string) {
		exec := func(q string, args ...any) {
			f.t.Helper()
			_, err := ws.DB().ExecContext(ctx, q, args...)
			f.must(err)
		}
		exec(`INSERT INTO agents(id,username,actor_id,created_at,updated_at,metadata_json) VALUES('smoke-series','smoke-series','owner','2026-01-01','2026-01-01','{}')`)
		exec(`INSERT INTO hosts(id,slug,display_name,os_user,hostname,discovered_adapters_json,created_at) VALUES('smoke-series','smoke-series','test','test','test','[]','2026-01-01')`)
		ref := "card:" + f.privateCard
		for _, adapter := range []string{"smoke-kept", "smoke-gone"} {
			exec(`INSERT INTO series_adapters(name,description,agent_id,host_id,expected_interval,created_at,last_push) VALUES(?,'smoke','smoke-series','smoke-series',60,'2026-01-01','2026-01-01')`, adapter)
			for _, item := range []struct{ name, labels, state string }{
				{adapter + "-public", "{}", "public"},
				{adapter + "-private-state", "{}", ref},
				{adapter + "-private-label", `{"source":"` + ref + `"}`, "public"},
			} {
				exec(`INSERT INTO series_definitions(name,adapter,unit,kind) VALUES(?,?,'count','gauge')`, item.name, adapter)
				exec(`INSERT INTO series_labels(series,labels) VALUES(?,?)`, item.name, item.labels)
				exec(`INSERT INTO series_points(series,labels,ts,state,received_day) VALUES(?,?,1,?,0)`, item.name, item.labels, item.state)
				exec(`INSERT INTO series_daily(series,labels,day,n,last_ts,last_state) VALUES(?,?,0,1,1,?)`, item.name, item.labels, item.state)
			}
		}
		privateAccessDrain(f.t, ws)
		// Adapter deletion: the series store's dependent deletes, then the
		// shared access-history removal both ledgers use.
		db := resourceaccess.NewDB(ws.DB())
		tx, err := db.BeginTx(ctx, nil)
		f.must(err)
		defer tx.Rollback()
		for _, table := range []string{"series_points", "series_live_daily", "series_daily", "series_labels"} {
			_, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE series IN (SELECT name FROM series_definitions WHERE adapter='smoke-gone')`)
			f.must(err)
		}
		f.must(storage.DeleteAdapterAccessHistory(ctx, tx, "smoke-gone"))
		_, err = tx.ExecContext(ctx, `DELETE FROM series_definitions WHERE adapter='smoke-gone'`)
		f.must(err)
		f.must(tx.Commit())
	})
	f.clone("restore", nil)
}

func (f *privateAccessSmokeFixture) seriesCounts(ctx context.Context, s *Store) (any, error) {
	ctx, done, err := s.BeginResourceRead(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	out := map[string]int{}
	for _, table := range []string{"series_labels", "series_points", "series_daily", "series_live_daily"} {
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM `+table+` WHERE series LIKE 'smoke-%'`).Scan(&n); err != nil {
			return nil, err
		}
		out[table] = n
	}
	return out, nil
}

// smokeHandleReservation checks candidate handles through the shared
// reservation. The golden pass hides the installed-writer marker inside a
// rolled-back transaction, so it takes the legacy tombstone branch exactly as
// a workspace before prepare does; the settled pass takes the projection
// branch under the legacy-read guard.
func (f *privateAccessSmokeFixture) smokeHandleReservation(ws *storage.Workspace, candidates []string) ([]bool, error) {
	ctx := context.Background()
	tx, err := ws.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if f.pass == smokeGoldenPass {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER ra_private_independent_scan_epoch`); err != nil {
			return nil, err
		}
	}
	var independent bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='trigger' AND name='ra_private_independent_scan_epoch')`).Scan(&independent); err != nil {
		return nil, err
	}
	if independent != (f.pass == smokeSettledPass) {
		return nil, fmt.Errorf("%s pass would take the wrong tombstone branch", f.pass)
	}
	var out []bool
	for _, candidate := range candidates {
		free, err := handleCandidateAvailable(ctx, tx, "documents", "document", candidate)
		if err != nil {
			return nil, err
		}
		out = append(out, free)
	}
	return out, nil
}

func smokeStoreRows(ctx context.Context, s *Store, query string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}

func privateAccessSmokeWriteCases() []privateAccessSmokeCase {
	return []privateAccessSmokeCase{
		// S4: purge and handle reservation, live series and adapter deletion, optional PM.
		{"S4", "purge and handle reservation", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			s := f.cloneStore("purge")
			ws := f.clones["purge"].ws[f.pass]
			var handle string
			if err := f.ws.DB().QueryRow(`SELECT handle FROM documents WHERE id=?`, f.privateDoc).Scan(&handle); err != nil {
				return nil, err
			}
			reserved, err := f.smokeHandleReservation(ws, []string{handle, "smoke-free-handle"})
			if err != nil {
				return nil, err
			}
			// Golden reads the legacy tombstone ledger; settled reads the
			// projection copy under the guard. Each copy records its own trash
			// event, so event ids are normalized.
			relation := "ra_private_provenance_tombstones"
			if f.pass == smokeGoldenPass {
				relation = "resource_access_tombstones"
			}
			tombstones, err := smokeStoreRows(context.Background(), NewTestStore(ws.DB(), ""),
				`SELECT CASE WHEN kind='event' THEN 'event '||(ref=id)||' '||owner
				 ELSE kind||' '||id||' '||ref||' '||owner END FROM `+relation+` ORDER BY 1`)
			if err != nil {
				return nil, err
			}
			events, err := smokeStoreRows(ctx, s, `SELECT id FROM events WHERE id LIKE 'smoke-%' ORDER BY id`)
			return []any{reserved, tombstones, events}, err
		}},
		{"S4", "live series, adapter deletion and optional PM", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			return f.seriesCounts(ctx, f.cloneStore("series"))
		}},
		// S5: backup verification and restore, pruned artifact manifests.
		{"S5", "backup verification and restore", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			s := f.cloneStore("restore")
			events, err := smokeStoreRows(ctx, s, `SELECT id FROM events WHERE id LIKE 'smoke-%' ORDER BY id`)
			if err != nil {
				return nil, err
			}
			docs, err := smokeStoreRows(ctx, s, `SELECT id FROM documents ORDER BY id`)
			if err != nil {
				return nil, err
			}
			_, _, docErr := s.GetDocument(ctx, f.privateDoc)
			return []any{events, len(docs), docErr == nil}, nil
		}},
		{"S5", "pruned artifact manifests", func(ctx context.Context, f *privateAccessSmokeFixture) (any, error) {
			artifacts, err := f.rows(ctx, `SELECT id FROM artifacts ORDER BY id`)
			if err != nil {
				return nil, err
			}
			revisions, err := f.rows(ctx, `SELECT revision_id FROM document_revisions ORDER BY revision_id`)
			return []any{len(artifacts), revisions}, err
		}},
	}
}
