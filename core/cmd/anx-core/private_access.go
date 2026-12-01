package main

import (
	"context"
	"fmt"
	"os"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/storage"
)

func initializeWorkspaceWithPrivateAccess(ctx context.Context, root string) (*storage.Workspace, error) {
	workspace, err := storage.InitializeWorkspace(ctx, root)
	if err != nil {
		return nil, err
	}
	if err := workspace.InitializePrivateAccessIndex(ctx); err != nil {
		workspace.Close()
		return nil, fmt.Errorf("initialize private access index: %w", err)
	}
	return workspace, nil
}

func runStorageAndPrivateAccessMaintenance(ctx context.Context, workspace *storage.Workspace, backend blob.Backend) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		workspace.RunPrivateAccessProvenance(ctx, func(error) {
			fmt.Fprintln(os.Stderr, "private access provenance: retrying bounded batch")
		})
	}()
	runStorageMaintenance(ctx, workspace, backend)
	<-done
}
