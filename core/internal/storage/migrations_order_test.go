package storage

import (
	"fmt"
	"strings"
	"testing"

	"agent-nexus-core/internal/storagecodec"
)

// checkMigrationOrder requires unique, strictly increasing versions. Two
// branches that pick the same number (or land out of order) would otherwise
// silently skip a migration on workspaces that already recorded the version.
func checkMigrationOrder(list []migration) error {
	for i := 1; i < len(list); i++ {
		if prev, next := list[i-1].Version, list[i].Version; next <= prev {
			return fmt.Errorf("migration %d at index %d follows %d: versions must be unique and strictly increasing", next, i, prev)
		}
	}
	return nil
}

func TestMigrationVersionsAreUniqueAndStrictlyIncreasing(t *testing.T) {
	if err := checkMigrationOrder(migrations); err != nil {
		t.Fatal(err)
	}
	if len(migrations) == 0 || migrations[0].Version < 1 {
		t.Fatal("the migration registry must start at a positive version")
	}
	// Phase 2 compression is registered only when it is enabled. Its version
	// must still be free in the disabled registry, or flipping it on would
	// duplicate a version already recorded by deployed workspaces.
	registered := map[int]bool{}
	for _, m := range migrations {
		registered[m.Version] = true
	}
	if !storagecodec.StorageCompressionPhase2 && registered[compressionVersion] {
		t.Fatalf("Phase 2 compression version %d is already used by another migration", compressionVersion)
	}
	// The Release A private-access journal lives outside the authority ledger
	// and keeps its own version number.
	if registered[privateAccessReleaseAVersion] {
		t.Fatalf("Release A private-access journal version %d is reused by an authority migration", privateAccessReleaseAVersion)
	}
}

func TestCheckMigrationOrderRejectsDuplicatesAndRegressions(t *testing.T) {
	for name, list := range map[string][]migration{
		"duplicate":    {{Version: 1}, {Version: 2}, {Version: 2}},
		"out of order": {{Version: 1}, {Version: 3}, {Version: 2}},
	} {
		if err := checkMigrationOrder(list); err == nil || !strings.Contains(err.Error(), "strictly increasing") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := checkMigrationOrder([]migration{{Version: 1}, {Version: 2}, {Version: 5}}); err != nil {
		t.Fatal(err)
	}
}
