package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	contractenums "agent-nexus-contracts-go-client/enums"
	"agent-nexus-core/internal/resourceaccess"
)

var ErrPrivateAccessIndexNotReady = errors.New("private access index is not ready")

type PrivateAccessIndexStatus struct {
	PrivateAccessIndexState
	Compare resourceaccess.PrivateAccessCompareStatus `json:"compare"`
}

type PrivateAccessIndexState struct {
	Mode              string                      `json:"mode"`
	Ready             PrivateAccessIndexReadiness `json:"ready"`
	PendingGeneration *int64                      `json:"pending_generation"`
	Scan              *PrivateAccessIndexScan     `json:"scan"`
	ProvenancePhase   int                         `json:"provenance_phase"`
	independent       bool
}

type PrivateAccessIndexReadiness struct {
	Roots      bool `json:"roots"`
	Closure    bool `json:"closure"`
	Scan       bool `json:"scan"`
	Provenance bool `json:"provenance"`
}

type PrivateAccessIndexScan struct {
	Phase            int    `json:"phase"`
	ProvenancePhase  int    `json:"provenance_phase"`
	BatchesCompleted int64  `json:"batches_completed"`
	CursorStarted    bool   `json:"cursor_started"`
	TargetStage      *int64 `json:"target_stage"`
}

func (actor Principal) CanAdministerPrivateAccessIndex() bool {
	return actor.PrincipalKind == string(PrincipalKindHuman) && actor.SeriesAdapter == "" &&
		actor.AccessTokenID != "" && slices.Contains(actor.Grants, GrantAccessAdmin)
}

func (s *Store) PrivateAccessIndexStatus(ctx context.Context, actor Principal) (PrivateAccessIndexStatus, error) {
	if !actor.CanAdministerPrivateAccessIndex() {
		return PrivateAccessIndexStatus{}, ErrHumanRequired
	}
	ctx = resourceaccess.WithoutPolicy(ctx)
	state, err := ReadPrivateAccessIndexState(ctx, s.db)
	if err != nil {
		return PrivateAccessIndexStatus{}, err
	}
	return PrivateAccessIndexStatus{state, resourceaccess.PrivateAccessComparisonStatus()}, nil
}

// SetPrivateAccessIndexMode is a host storage-maintenance operation. It changes
// the mode and appends its audit event in the same SQLite write transaction.
func SetPrivateAccessIndexMode(ctx context.Context, db *sql.DB, mode string) (PrivateAccessIndexState, error) {
	if !contractenums.IsPrivateAccessMode(mode) {
		return PrivateAccessIndexState{}, fmt.Errorf("%w: mode must be off, compare, or on", ErrInvalidRequest)
	}
	var state PrivateAccessIndexState
	err := resourceaccess.NewDB(db).WriteTransaction(ctx, func(ctx context.Context, tx *resourceaccess.Tx) error {
		current, err := readPrivateAccessIndexState(ctx, tx)
		if err != nil {
			return err
		}
		switch mode {
		case "compare":
			if !current.Ready.Roots || !current.Ready.Closure {
				return fmt.Errorf("%w: compare requires ready.roots and ready.closure", ErrPrivateAccessIndexNotReady)
			}
		case "on":
			if current.independent {
				return fmt.Errorf("%w: independent projection requires Release B qualification", ErrPrivateAccessIndexNotReady)
			}
			if !current.Ready.Roots || !current.Ready.Closure || !current.Ready.Scan || !current.Ready.Provenance {
				return fmt.Errorf("%w: on requires ready.roots, ready.closure, ready.scan, and ready.provenance", ErrPrivateAccessIndexNotReady)
			}
		}
		if current.Mode != mode {
			if _, err := tx.ExecContext(ctx, `UPDATE ra_private_control SET mode=? WHERE singleton=1`, mode); err != nil {
				return err
			}
			if err := recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{
				EventType: "private_access_index_mode_changed",
				Metadata:  map[string]any{"source": "storage-maintenance", "previous_mode": current.Mode, "mode": mode},
			}); err != nil {
				return err
			}
			current.Mode = mode
		}
		state = current
		return nil
	})
	return state, err
}

// ReadPrivateAccessIndexState reads the durable state shared by host maintenance
// and the authenticated HTTP status endpoint.
func ReadPrivateAccessIndexState(ctx context.Context, db *sql.DB) (PrivateAccessIndexState, error) {
	return readPrivateAccessIndexState(ctx, resourceaccess.NewDB(db))
}

func readPrivateAccessIndexState(ctx context.Context, q resourceaccess.QueryRower) (PrivateAccessIndexState, error) {
	var status PrivateAccessIndexState
	var generation, phase, targetStage sql.NullInt64
	scan := &PrivateAccessIndexScan{}
	err := q.QueryRowContext(ctx, `WITH target(stage,cursor_started) AS (
	SELECT stage,cursor1 IS NOT NULL FROM ra_private_change_log ORDER BY kind,id LIMIT 1
)
SELECT c.mode,CASE WHEN p.singleton IS NOT NULL THEN c.generation END,p.phase,
	m.phase,COALESCE(p.batches_completed,0),
	CASE WHEN i.enabled THEN i.cursor1 IS NOT NULL WHEN p.phase=2 THEN COALESCE(t.cursor_started,0) ELSE p.last_kind IS NOT NULL END,
	CASE WHEN i.enabled THEN i.stage WHEN p.phase=2 THEN t.stage END,i.enabled
FROM ra_private_control c
CROSS JOIN ra_private_migration m
CROSS JOIN ra_private_independent i
LEFT JOIN ra_private_pending_scan p ON p.singleton=c.singleton
LEFT JOIN target t ON p.phase=2
WHERE c.singleton=1`).Scan(&status.Mode, &generation, &phase, &status.ProvenancePhase,
		&scan.BatchesCompleted, &scan.CursorStarted, &targetStage, &status.independent)
	if err != nil {
		return status, err
	}
	status.Ready = PrivateAccessIndexReadiness{
		Roots:      !phase.Valid || phase.Int64 >= 1,
		Closure:    !phase.Valid || phase.Int64 >= 2,
		Scan:       !generation.Valid,
		Provenance: status.ProvenancePhase == resourceaccess.PrivateAccessProvenanceComplete,
	}
	if status.independent {
		status.Ready.Roots = targetStage.Valid && targetStage.Int64 >= 2
		status.Ready.Closure = !phase.Valid
	}
	if generation.Valid {
		status.PendingGeneration = &generation.Int64
		scan.Phase = int(phase.Int64)
		scan.ProvenancePhase = status.ProvenancePhase
		if targetStage.Valid {
			scan.TargetStage = &targetStage.Int64
		}
		status.Scan = scan
	}
	return status, nil
}
