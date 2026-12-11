package storage

import (
	"context"
	"database/sql"
	"strconv"

	"agent-nexus-core/internal/requesttiming"
)

// migration is one ordered schema step. The runner owns the ledger write; a
// chunk only reports whether its bounded work is complete.
type migration struct {
	Version    int
	Statements []string
	// AfterApply runs in the same transaction after Statements (optional).
	AfterApply func(ctx context.Context, tx *sql.Tx) error
	// ApplyChunk executes one resumable chunk in the runner's transaction.
	// The runner alone verifies completion, records Version and updates its ledger.
	ApplyChunk func(ctx context.Context, tx *sql.Tx) (done bool, err error)
	// BetweenChunks runs after an incomplete chunk commits, outside any
	// transaction. It lets a large migration checkpoint its WAL or release
	// resources before the next bounded phase.
	BetweenChunks func(ctx context.Context, db *sql.DB) error
	// Verify runs on every boot for a recorded migration, so it must be
	// O(schema): table, column, index and trigger presence, or bounded probes.
	Verify func(ctx context.Context, tx *sql.Tx) error
	// Audit re-checks row-level postconditions. It runs in the transaction
	// that records the migration and on explicit request (AuditRecordedMigrations),
	// never at boot: once recorded, installed triggers maintain the invariants.
	Audit func(ctx context.Context, tx *sql.Tx) error
}

// Verifiers are shared by the legacy ledger and the fenced ledger. Decorate
// the static catalog once so both report the same version-specific phases.
func init() {
	for i := range migrations {
		verify := migrations[i].Verify
		if verify == nil {
			continue
		}
		phase := "verify_migration_" + strconv.Itoa(migrations[i].Version)
		migrations[i].Verify = func(ctx context.Context, tx *sql.Tx) error {
			defer requesttiming.StartupPhase(ctx, phase)()
			return verify(ctx, tx)
		}
	}
}
