package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"agent-nexus-core/internal/delivery"
	"agent-nexus-core/internal/heartbeat"
	"agent-nexus-core/internal/primitives"
	"agent-nexus-core/internal/server"
	"agent-nexus-core/internal/server/stream"
	"agent-nexus-core/internal/sidecar"
	"agent-nexus-core/internal/storage"
)

func startHeartbeatPublisher(maintenanceCtx context.Context, workspaceID, coreVersion string, workspace *storage.Workspace, sidecarHost *sidecar.Host, projectionMaintainer *server.ProjectionMaintainer, primitiveStore *primitives.Store, heartbeatInterval time.Duration, launch func(func())) error {
	heartbeatURL := strings.TrimSpace(os.Getenv("ANX_HEARTBEAT_PUBLISHER_URL"))
	if heartbeatURL == "" {
		fmt.Println("heartbeat publisher: disabled (ANX_HEARTBEAT_PUBLISHER_URL unset)")
	} else {
		serviceIdentityID := strings.TrimSpace(os.Getenv("ANX_WORKSPACE_SERVICE_ID"))
		serviceIdentityPrivateKeyB64 := strings.TrimSpace(os.Getenv("ANX_WORKSPACE_SERVICE_PRIVATE_KEY"))
		if serviceIdentityID == "" || serviceIdentityPrivateKeyB64 == "" {
			return errors.New("heartbeat publisher: ANX_HEARTBEAT_PUBLISHER_URL is set but ANX_WORKSPACE_SERVICE_ID and ANX_WORKSPACE_SERVICE_PRIVATE_KEY are required")
		}
		serviceIdentityPrivateKey, err := base64.StdEncoding.DecodeString(serviceIdentityPrivateKeyB64)
		if err != nil {
			return fmt.Errorf("heartbeat publisher: invalid ANX_WORKSPACE_SERVICE_PRIVATE_KEY: %w", err)
		}
		if len(serviceIdentityPrivateKey) != ed25519.PrivateKeySize {
			return fmt.Errorf("heartbeat publisher: invalid ANX_WORKSPACE_SERVICE_PRIVATE_KEY length %d (expected %d)", len(serviceIdentityPrivateKey), ed25519.PrivateKeySize)
		}

		if heartbeatInterval <= 0 {
			heartbeatInterval = heartbeat.DefaultInterval
		}
		heartbeatAudience := envString("ANX_HEARTBEAT_AUDIENCE", heartbeat.DefaultAudience)

		publisher := &heartbeat.Publisher{
			URL:         heartbeatURL,
			Audience:    heartbeatAudience,
			WorkspaceID: workspaceID,
			Interval:    heartbeatInterval,
			Identity: heartbeat.Identity{
				ID:         serviceIdentityID,
				PrivateKey: ed25519.PrivateKey(serviceIdentityPrivateKey),
			},
			Snapshot: func(ctx context.Context) heartbeat.Snapshot {
				healthSummary := map[string]any{"ok": true}
				if err := workspace.Ping(ctx); err != nil {
					healthSummary["ok"] = false
					healthSummary["storage_error"] = err.Error()
				}
				if err := sidecarHost.Ready(ctx); err != nil {
					healthSummary["ok"] = false
					healthSummary["sidecars_error"] = err.Error()
				}

				projectionSummary := map[string]any{}
				if projectionMaintainer != nil {
					projectionSummary = asMapAny(projectionMaintainer.Snapshot(ctx, time.Now().UTC()))
				}

				usageSummary := map[string]any{}
				if usage, err := primitiveStore.GetMaintenanceWorkspaceUsageSummary(ctx); err != nil {
					usageSummary["error"] = err.Error()
				} else {
					usageSummary = asMapAny(usage)
				}

				// Counts and times only; never titles or refs.
				attentionSummary, err := (delivery.Store{DB: workspace.DB(), CanRead: server.NewEscalationReadCheck(primitiveStore)}).AttentionSummary(ctx, time.Now().UTC())
				if err != nil {
					attentionSummary = nil
				}
				return heartbeat.Snapshot{
					Version:                      coreVersion,
					Build:                        coreVersion,
					HealthSummary:                healthSummary,
					ProjectionMaintenanceSummary: projectionSummary,
					UsageSummary:                 usageSummary,
					ActiveStreamCount:            stream.Snapshot(),
					AttentionSummary:             attentionSummary,
				}
			},
		}
		launch(func() { publisher.Run(maintenanceCtx) })
		fmt.Printf("heartbeat publisher: enabled (url=%s, workspace_id=%s, identity=%s, interval=%s)\n", heartbeatURL, workspaceID, serviceIdentityID, heartbeatInterval)
	}
	return nil
}
