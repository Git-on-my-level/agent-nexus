package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"agent-nexus-core/internal/auth"
	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/delivery"
	"agent-nexus-core/internal/loopstats"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/series"
	"agent-nexus-core/internal/server"
	"agent-nexus-core/internal/sidecar"
	"agent-nexus-core/internal/storage"
)

type maintenanceLoops struct {
	workspace                          *storage.Workspace
	primitiveStore                     *primitives.Store
	authStore                          *auth.Store
	blobBackendImpl                    blob.Backend
	scopedInboxReader                  bool
	projectionMode                     string
	projectionMaintainer               *server.ProjectionMaintainer
	answerWakeMaintainer               *server.AnswerWakeMaintainer
	workspaceID                        string
	workspaceName                      string
	coreVersion                        string
	publicWebUIWorkspaceURL            string
	digestHour                         int
	personaSweep                       bool
	sidecarHost                        *sidecar.Host
	observationRuntime                 *server.ObservationRuntime
	heartbeatInterval                  time.Duration
	workspaceHumanGrantReplayRetention time.Duration
}

func (m maintenanceLoops) start(maintenanceCtx context.Context, launch func(func())) error {
	// Background readers scope their own principals (tracking notices,
	// escalation reads, lease wakes). They must select the same private reader
	// as HTTP requests: on a retired workspace the legacy reader's relations
	// no longer exist.
	maintenanceCtx = primitives.WithServingPrivateAccessIndex(maintenanceCtx)
	launch(func() { m.workspace.RunCompactAccessRetiredMaintenance(maintenanceCtx) })

	launch(func() {
		m.primitiveStore.RunAskWebhooks(maintenanceCtx, func(ctx context.Context, actor string) bool {
			p, err := m.authStore.PrincipalForActor(ctx, actor)
			return err == nil && !p.Revoked && p.PrincipalKind == string(auth.PrincipalKindAgent)
		})
	})
	// Standing wake webhooks: on by default, ANX_WAKE_WEBHOOKS=off disables.
	// Revoked hosts and archived or excluded personas are inactive recipients;
	// transient lookup errors stay retryable.
	launch(func() {
		m.primitiveStore.RunAgentWakeWebhooks(maintenanceCtx, func(ctx context.Context, actor string) (bool, error) {
			p, err := m.authStore.PrincipalForActor(ctx, actor)
			if errors.Is(err, auth.ErrAgentNotFound) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			return !p.Revoked && !p.HostRevoked && !p.HostExcluded && p.PrincipalKind == string(auth.PrincipalKindAgent), nil
		})
	})
	loopstats.Register("ask_webhooks", "wake_webhooks", "ask_lifecycle", "brief", "ask_subjects", "inbox_lifecycle", "document_history", "auth_audit_access", "card_manifest", "replay_gc", "document_search", "comment_search", "scope_inbox", "projection", "answer_wake", "escalation", "card_lease", "observation", "heartbeat", "compact_migration", "compact_retired", "router", "watcher_health")
	launch(func() { loopstats.Run(maintenanceCtx, os.Stderr) })
	launch(func() {
		m.primitiveStore.RunAskLifecycle(maintenanceCtx, func(err error) { fmt.Fprintln(os.Stderr, "ask lifecycle maintenance: retrying bounded batch") })
	})
	launch(func() {
		m.primitiveStore.RunBriefMaintenance(maintenanceCtx, func(err error) { fmt.Fprintf(os.Stderr, "brief maintenance: %v\n", err) })
	})
	launch(func() {
		m.workspace.RunAskSubjectsMaintenance(maintenanceCtx, func(err error) { fmt.Fprintln(os.Stderr, "ask subject maintenance: retrying bounded batch") })
	})
	launch(func() {
		m.workspace.RunInboxLifecycleMaintenance(maintenanceCtx, func(err error) { fmt.Fprintf(os.Stderr, "inbox lifecycle maintenance: %v\n", err) })
	})

	launch(func() {
		m.workspace.RunDocumentAccessHistoryMaintenance(maintenanceCtx, func(err error) {
			fmt.Fprintf(os.Stderr, "document access history maintenance: retrying bounded batch: %v\n", err)
		})
	})

	launch(func() {
		m.workspace.RunAuthAuditAccessMaintenance(maintenanceCtx, func(err error) {
			fmt.Fprintf(os.Stderr, "auth audit access maintenance: retrying bounded batch: %v\n", err)
		})
	})

	launch(func() {
		m.workspace.RunCardManifestMaintenance(maintenanceCtx, func(err error) {
			fmt.Fprintf(os.Stderr, "card manifest maintenance: %v\n", err)
		})
	})

	launch(func() {
		runStorageMaintenance(maintenanceCtx, m.workspace, m.blobBackendImpl)
	})

	launch(func() {
		m.primitiveStore.RunDocumentSearchMaintenance(maintenanceCtx, func(error) { fmt.Fprintln(os.Stderr, "document search maintenance: retrying bounded batch") })
	})

	launch(func() {
		m.workspace.RunCommentSearchMaintenance(maintenanceCtx, func(error) { fmt.Fprintln(os.Stderr, "comment search backfill: retrying bounded batch") })
	})

	if m.scopedInboxReader {

		launch(func() {
			m.workspace.RunScopeInboxMaintenance(maintenanceCtx, func(err error) { fmt.Fprintln(os.Stderr, "scoped inbox build: retrying bounded batch") })
		})
		launch(func() { m.primitiveStore.RunScopeInboxShadow(maintenanceCtx) })

	}

	if m.projectionMode == server.ProjectionModeBackground {
		launch(func() { m.projectionMaintainer.Run(maintenanceCtx) })
	}
	if m.answerWakeMaintainer != nil {
		launch(func() { m.answerWakeMaintainer.Run(maintenanceCtx) })
	}
	// The decide_by escalation clock runs in core on self-hosted and hosted
	// cores alike; hosted control planes wake idle cores at the earliest
	// decide_by the heartbeat publishes.
	escalator := &delivery.Escalator{
		Store:         delivery.Store{DB: m.workspace.DB()},
		WorkspaceName: m.workspaceName,
		LinkBase:      m.publicWebUIWorkspaceURL,
		DigestHourUTC: m.digestHour,
		CanRead:       server.NewEscalationReadCheck(m.primitiveStore),
		ExpireAsks:    m.primitiveStore.ExpireDueAsksAndAccessRequests,
	}
	launch(func() { escalator.Run(maintenanceCtx) })
	// The lease clock records each expired work lease once and wakes the
	// card's agent assignee (or the PM). Lease state itself is computed on
	// read, so a sleeping hosted core only delays the audit event and wake.
	cardLeaseClock := &server.CardLeaseClock{Store: m.primitiveStore, AuthStore: m.authStore, WorkspaceID: m.workspaceID, WorkspaceName: m.workspaceName}
	launch(func() { cardLeaseClock.Run(maintenanceCtx) })
	workTrackingClock := &server.WorkTrackingClock{Store: m.primitiveStore, AuthStore: m.authStore, Deliveries: delivery.Store{DB: m.workspace.DB()}, WorkspaceID: m.workspaceID, WorkspaceName: m.workspaceName}
	launch(func() { server.RunWorkTrackingClocks(maintenanceCtx, workTrackingClock) })
	m.sidecarHost.Run(maintenanceCtx)
	if m.observationRuntime != nil {
		launch(func() { m.observationRuntime.Run(maintenanceCtx) })
	}
	if err := startHeartbeatPublisher(maintenanceCtx, m.workspaceID, m.coreVersion, m.workspace, m.sidecarHost, m.projectionMaintainer, m.primitiveStore, m.heartbeatInterval, launch); err != nil {
		return err
	}
	launch(func() {
		runDailyAtUTC(maintenanceCtx, 3, 15, func(jobCtx context.Context) {
			if err := (&series.Store{DB: m.workspace.DB(), Auth: m.authStore}).Compact(jobCtx, time.Now().UTC()); err != nil {
				fmt.Fprintf(os.Stderr, "series retention: %v\n", err)
			}
		})
	})
	launch(func() {
		runDailyAtUTC(maintenanceCtx, 3, 0, func(jobCtx context.Context) {
			deleted, err := m.authStore.PurgeConsumedGrantJTIs(jobCtx, m.workspaceHumanGrantReplayRetention)
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to purge consumed workspace grant JTIs: %v\n", err)
			} else if deleted > 0 {
				fmt.Printf("purged %d consumed workspace grant JTIs\n", deleted)
			}
		})
	})
	if m.personaSweep {
		startPersonaArchiveSweep(maintenanceCtx, m.authStore, launch)
	}
	launch(func() {
		runEvery(maintenanceCtx, auth.AuthRowPurgeInterval, authRowPurgeTimeout, func(jobCtx context.Context) {
			purged, err := m.authStore.PurgeExpiredAuthRows(jobCtx, auth.AuthRowPurgeOptions{})
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to purge expired auth tokens and sessions: %v\n", err)
				return
			}
			if purged.AccessTokens > 0 || purged.RefreshSessions > 0 {
				fmt.Printf("purged %d expired access tokens and %d expired or revoked refresh sessions (truncated=%t)\n", purged.AccessTokens, purged.RefreshSessions, purged.Truncated)
			}
		})
	})
	return nil
}
