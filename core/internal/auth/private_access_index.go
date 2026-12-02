package auth

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	contractenums "agent-nexus-contracts-go-client/enums"
	"agent-nexus-core/internal/resourceaccess"
)

var ErrPrivateAccessIndexNotReady = errors.New("private access index is not ready")

type PrivateAccessIndexStatus struct {
	Mode              string                                    `json:"mode"`
	Ready             PrivateAccessIndexReadiness               `json:"ready"`
	PendingGeneration *int64                                    `json:"pending_generation"`
	Scan              *PrivateAccessIndexScan                   `json:"scan"`
	Compare           resourceaccess.PrivateAccessCompareStatus `json:"compare"`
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
	return readPrivateAccessIndexStatus(ctx, resourceaccess.NewDB(s.db))
}

func (s *Store) SetPrivateAccessIndexMode(ctx context.Context, actor Principal, mode string) (PrivateAccessIndexStatus, error) {
	if !actor.CanAdministerPrivateAccessIndex() {
		return PrivateAccessIndexStatus{}, ErrHumanRequired
	}
	if !contractenums.IsPrivateAccessMode(mode) {
		return PrivateAccessIndexStatus{}, ErrInvalidRequest
	}
	ctx = resourceaccess.WithoutPolicy(ctx)
	var status PrivateAccessIndexStatus
	err := resourceaccess.NewDB(s.db).WriteTransaction(ctx, func(ctx context.Context, tx *resourceaccess.Tx) error {
		if err := RequireHumanTx(ctx, tx, actor); err != nil {
			return err
		}
		// A logout or credential revocation concurrent with the request may
		// have invalidated the session before the writer reservation.
		var expiresAt string
		err := tx.QueryRowContext(ctx, `SELECT expires_at FROM auth_access_tokens
WHERE id=? AND agent_id=? AND revoked_at IS NULL AND COALESCE(series_adapter,'')=''`, actor.AccessTokenID, actor.AgentID).Scan(&expiresAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrHumanRequired
		}
		if err != nil {
			return err
		}
		expires, err := time.Parse(time.RFC3339Nano, expiresAt)
		if err != nil {
			return err
		}
		if !time.Now().Before(expires) {
			return ErrHumanRequired
		}
		status, err = readPrivateAccessIndexStatus(ctx, tx)
		if err != nil {
			return err
		}
		switch mode {
		case "compare":
			if !status.Ready.Roots || !status.Ready.Closure {
				return ErrPrivateAccessIndexNotReady
			}
		case "on":
			if !status.Ready.Roots || !status.Ready.Closure || !status.Ready.Scan || !status.Ready.Provenance {
				return ErrPrivateAccessIndexNotReady
			}
		}
		prior := status.Mode
		if prior != mode {
			if _, err := tx.ExecContext(ctx, `UPDATE ra_private_control SET mode=? WHERE singleton=1`, mode); err != nil {
				return err
			}
			if err := recordAuthAuditEventTx(ctx, tx, AuthAuditEventInput{
				EventType: "private_access_index_mode_changed", ActorAgentID: actor.AgentID, ActorActorID: actor.ActorID,
				Metadata: map[string]any{"previous_mode": prior, "mode": mode},
			}); err != nil {
				return err
			}
		}
		status, err = readPrivateAccessIndexStatus(ctx, tx)
		return err
	})
	return status, err
}

func readPrivateAccessIndexStatus(ctx context.Context, q resourceaccess.QueryRower) (PrivateAccessIndexStatus, error) {
	var status PrivateAccessIndexStatus
	var generation, phase, targetStage sql.NullInt64
	scan := &PrivateAccessIndexScan{}
	err := q.QueryRowContext(ctx, `WITH target(stage,cursor_started) AS (
	SELECT stage,cursor1 IS NOT NULL FROM ra_private_change_log ORDER BY kind,id LIMIT 1
)
SELECT c.mode,CASE WHEN p.singleton IS NOT NULL THEN c.generation END,p.phase,
	m.phase,COALESCE(p.batches_completed,0),
	CASE WHEN p.phase=2 THEN COALESCE(t.cursor_started,0) ELSE p.last_kind IS NOT NULL END,
	CASE WHEN p.phase=2 THEN t.stage END
FROM ra_private_control c
CROSS JOIN ra_private_migration m
LEFT JOIN ra_private_pending_scan p ON p.singleton=c.singleton
LEFT JOIN target t ON p.phase=2
WHERE c.singleton=1`).Scan(&status.Mode, &generation, &phase, &scan.ProvenancePhase,
		&scan.BatchesCompleted, &scan.CursorStarted, &targetStage)
	if err != nil {
		return status, err
	}
	status.Ready = PrivateAccessIndexReadiness{
		Roots:      !phase.Valid || phase.Int64 >= 1,
		Closure:    !phase.Valid || phase.Int64 >= 2,
		Scan:       !generation.Valid,
		Provenance: scan.ProvenancePhase == 3,
	}
	if generation.Valid {
		status.PendingGeneration = &generation.Int64
		scan.Phase = int(phase.Int64)
		if targetStage.Valid {
			scan.TargetStage = &targetStage.Int64
		}
		status.Scan = scan
	}
	status.Compare = resourceaccess.PrivateAccessComparisonStatus()
	return status, nil
}
