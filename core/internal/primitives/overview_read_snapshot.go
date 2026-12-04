package primitives

import (
	"context"
	"database/sql"
	"errors"

	"agent-nexus-core/internal/resourceaccess"
)

type pinnedDenialKey struct{}

var errOverviewSnapshotUnavailable = errors.New("Overview snapshot epoch unavailable")

type pinnedDenial struct {
	db        resourceaccess.QueryRower
	snapshot  *denialSnapshot
	scope     AccessScope
	privateDB *resourceaccess.DB
}

func (s *Store) pinnedPrivateAccessSettled(ctx context.Context) bool {
	pin, pinned := ctx.Value(pinnedDenialKey{}).(pinnedDenial)
	scope, scoped := accessScopeFrom(ctx)
	return pinned && scoped && pin.scope == scope && pin.privateDB != nil && pin.privateDB == s.db &&
		privateAccessReader(ctx) && !s.db.InWriteTransaction(ctx)
}

// BeginResourceRead pins a read-only resource page and uses constant-time
// identity membership where its SQL needs no reference/prose expansion. Queries
// needing the complete policy retain it in the same admitted transaction.
func (s *Store) BeginResourceRead(ctx context.Context) (context.Context, func(), error) {
	if s == nil || s.db == nil {
		return ctx, func() {}, errors.New("resource store database is not initialized")
	}
	return s.beginSummaryRead(ctx)
}

// BeginOverviewRead admits a bounded phase to an immutable SQLite snapshot.
// Candidate ancestry and roots remain consistent throughout that transaction.
// Internal callers of the retained closure policy revalidate that proof here.
func (s *Store) BeginOverviewRead(ctx context.Context) (context.Context, func(), error) {
	if _, pinned := ctx.Value(pinnedDenialKey{}).(pinnedDenial); pinned {
		return ctx, func() {}, nil
	}
	if _, ok := ctx.Value(denialRequestKey{}).(*denialRequestState); !ok {
		return ctx, func() {}, nil
	}
	var pointToken int64
	next, close, err := s.db.PinReads(ctx, func(ctx context.Context, db resourceaccess.QueryRower) (context.Context, error) {
		scope, _ := accessScopeFrom(ctx)
		if read := privateAccessReadContext(ctx, db); privateAccessSettledRead(read) && !s.db.InWriteTransaction(ctx) {
			// The transaction pins the private index and epoch. The row
			// compiler can seek labels lazily without capturing any legacy set.
			return context.WithValue(ctx, pinnedDenialKey{}, pinnedDenial{
				db: db, snapshot: &denialSnapshot{candidates: true}, scope: scope, privateDB: s.db,
			}), nil
		}
		inventory, _ := ctx.Value(inventoryAdmissionKey{}).(bool)
		if inventory && !s.db.InWriteTransaction(ctx) {
			snapshot := &denialSnapshot{inventory: true, epochTable: "resource_access_epoch"}
			query := `WITH ` + admissionLedgerCTE(scope) + ` SELECT COALESCE((SELECT version FROM main.resource_access_epoch WHERE singleton=1),-1),total_changes(),CASE WHEN active=0 THEN '[]' ELSE COALESCE((SELECT json_group_array(json_array(kind,id)) FROM (SELECT DISTINCT r.kind,r.id FROM main.resource_access_admission_owners r WHERE r.ledger=(SELECT ledger FROM _anx_admission_ledger) AND (` + candidateRootConstraintSQL(scope, "r") + `))),'[]') END FROM _anx_admission_ledger WHERE ledger<>-2`
			if err := db.QueryRowContext(ctx, query).Scan(&snapshot.epoch, &snapshot.candidateChanges, &snapshot.rows); err != nil {
				return ctx, err
			}
			snapshot.preparePointIndex()
			snapshot.candidates = true
			snapshot.candidateIndex = make(map[denialTarget]bool)
			snapshot.candidateComplete = snapshot.pointIndex
			snapshot.candidateAllPublic = snapshot.pointIndex != nil && len(snapshot.pointIndex) == 0
			pointToken = pointSnapshotSequence.Add(1)
			snapshot.pointToken = pointToken
			pointSnapshots.Store(pointToken, snapshot)
			return context.WithValue(ctx, pinnedDenialKey{}, pinnedDenial{db: db, snapshot: snapshot, scope: scope}), nil
		}
		cached := denialSnapshotFrom(ctx)
		state, _ := ctx.Value(denialRequestKey{}).(*denialRequestState)
		if cached == nil || cached.candidates || state != nil && state.candidateMode {
			// Candidate admission evaluates current indexed ancestry inside this
			// transaction; no workspace closure needs capturing before the page.
			inventory, _ := ctx.Value(inventoryAdmissionKey{}).(bool)
			seek, _ := ctx.Value(seekAdmissionKey{}).(bool)
			snapshot := &denialSnapshot{inventory: inventory, candidateSeek: seek, candidates: true, candidateIndex: make(map[denialTarget]bool)}
			var active bool
			if err := db.QueryRowContext(ctx, `WITH `+admissionLedgerCTE(scope)+` SELECT COALESCE((SELECT version FROM main.resource_access_epoch WHERE singleton=1),-1),total_changes(),active FROM _anx_admission_ledger`).Scan(&snapshot.epoch, &snapshot.candidateChanges, &active); err != nil {
				return ctx, err
			}
			snapshot.candidateAllPublic = !active
			pointToken = pointSnapshotSequence.Add(1)
			snapshot.pointToken = pointToken
			pointSnapshots.Store(pointToken, snapshot)
			return context.WithValue(ctx, pinnedDenialKey{}, pinnedDenial{db: db, snapshot: snapshot, scope: scope}), nil
		}
		if cached == nil || (cached.epochTable != "" && cached.epochTable != "resource_access_epoch") {
			return ctx, errOverviewSnapshotUnavailable
		}
		// Reading the epoch and closure in this statement establishes the SQLite
		// transaction snapshot even when the shared/request cache is stale.
		current := `(SELECT version FROM main.resource_access_epoch WHERE singleton=1)`
		roots := `SELECT * FROM (` + deniedRootSQL(scope) + `) WHERE COALESCE(` + current + `,-1)<>?`
		query := `WITH RECURSIVE ` + ownershipClosure("_anx_denied", roots, false) + ` SELECT COALESCE(` + current + `,-1),CASE WHEN ` + current + `=? THEN NULL ELSE COALESCE((SELECT json_group_array(json_array(kind,id)) FROM _anx_denied),'[]') END`
		snapshot := &denialSnapshot{}
		var rows sql.NullString
		if err := db.QueryRowContext(ctx, query, cached.epoch, cached.epoch).Scan(&snapshot.epoch, &rows); err != nil {
			return ctx, err
		}
		if snapshot.epoch < 0 {
			return ctx, errOverviewSnapshotUnavailable
		}
		if snapshot.epoch == cached.epoch {
			snapshot.rows = cached.rows
			cached.preparePointIndex()
			snapshot.pointOnce.Do(func() { snapshot.pointIndex = cached.pointIndex; snapshot.pointSeriesCount = cached.pointSeriesCount })
		} else {
			if !rows.Valid {
				return ctx, errOverviewSnapshotUnavailable
			}
			snapshot.rows = rows.String
			snapshot.preparePointIndex()
		}
		if snapshot.pointIndex == nil {
			return context.WithValue(ctx, pinnedDenialKey{}, pinnedDenial{db: db, snapshot: snapshot, scope: scope}), nil
		}
		pointToken = pointSnapshotSequence.Add(1)
		snapshot.pointToken = pointToken
		pointSnapshots.Store(pointToken, snapshot)
		return context.WithValue(ctx, pinnedDenialKey{}, pinnedDenial{db: db, snapshot: snapshot, scope: scope}), nil
	})
	if errors.Is(err, errOverviewSnapshotUnavailable) {
		return ctx, func() {}, nil
	}
	if err != nil {
		pointSnapshots.Delete(pointToken)
		return next, close, err
	}
	return next, func() {
		close()
		pointSnapshots.Delete(pointToken)
	}, nil
}
