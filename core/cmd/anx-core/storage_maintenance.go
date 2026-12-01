package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"agent-nexus-core/internal/loopstats"
	"agent-nexus-core/internal/storage"
)

func runStorageMaintenance(ctx context.Context, db *sql.DB) {
	loopstats.Register("admission_ledger1_retirement")
	retirementDone := make(chan struct{})
	go func() {
		defer close(retirementDone)
		storage.RunAdmissionLedger1Maintenance(ctx, db, func() {
			fmt.Fprintln(os.Stderr, "admission ledger 1 maintenance: retrying bounded batch")
		})
	}()
	loopstats.Register("event_alias_backfill")
	aliasDone := make(chan struct{})
	go func() {
		defer close(aliasDone)
		storage.RunEventAliasMaintenance(ctx, db, func() {
			fmt.Fprintln(os.Stderr, "event alias maintenance: retrying bounded batch")
		})
	}()
	storage.RunReplayReceiptMaintenance(ctx, db, func(error) {
		fmt.Fprintln(os.Stderr, "replay receipt maintenance: retrying bounded batch")
	})
	<-retirementDone
	<-aliasDone
}
