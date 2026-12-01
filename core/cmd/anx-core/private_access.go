package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/primitives"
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
	logDone := make(chan struct{})
	go func() {
		defer close(logDone)
		logPrivateAccessCounts(ctx)
	}()
	go func() {
		defer close(done)
		workspace.RunPrivateAccessMaintenance(ctx, func(error) {
			fmt.Fprintln(os.Stderr, "private access index: retrying bounded batch")
		})
	}()
	runStorageMaintenance(ctx, workspace, backend)
	<-done
	<-logDone
}

func privateAccessHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(primitives.WithPrivateAccessIndex(r.Context())))
	})
}

func logPrivateAccessCounts(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	flush := func() {
		decisions, mismatches := primitives.TakePrivateAccessCompareCounts()
		if decisions != 0 {
			log.Printf("private_access_compare decisions=%d mismatches=%d", decisions, mismatches)
		}
	}
	defer flush()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			flush()
		}
	}
}
