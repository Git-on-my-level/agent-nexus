package main

import (
	"context"
	"fmt"
	"os"

	"agent-nexus-core/internal/blob"
	"agent-nexus-core/internal/loopstats"
	"agent-nexus-core/internal/storage"
)

func runStorageMaintenance(ctx context.Context, workspace *storage.Workspace, backend blob.Backend) {
	db := workspace.DB()
	var localRoot string
	if local, ok := backend.(interface{ LocalRoot() string }); ok {
		localRoot = local.LocalRoot()
	}
	compressionDone := make(chan struct{})
	go func() {
		defer close(compressionDone)
		workspace.RunStorageCompression(ctx, localRoot)
	}()
	defer func() { <-compressionDone }()
	loopstats.Register("admission_ledger1_retirement")
	retirementDone := make(chan struct{})
	go func() {
		defer close(retirementDone)
		storage.RunAdmissionLedger1Maintenance(ctx, db, func() {
			fmt.Fprintln(os.Stderr, "admission ledger 1 maintenance: retrying bounded batch")
		})
	}()
	storage.RunReplayReceiptMaintenance(ctx, db, func(error) {
		fmt.Fprintln(os.Stderr, "replay receipt maintenance: retrying bounded batch")
	})
	<-retirementDone
}
