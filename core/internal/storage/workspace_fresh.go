package storage

import "os"

// useFreshWorkspaceTemplate is set by the storage test binary. Production
// leaves it false, so opening a workspace always runs the migration registry.
var useFreshWorkspaceTemplate bool

// freshTemplate is a checkpointed database produced by InitializeWorkspace
// against the canonical migration registry. Tests copy it instead of
// replaying every migration for every empty workspace.
var freshTemplate []byte

// Captured at package init, before any test replaces the registry.
var (
	canonicalMigrationBase *migration
	canonicalMigrationLen  = len(migrations)
	canonicalMigrationCap  = cap(migrations)
)

func init() {
	if len(migrations) > 0 {
		canonicalMigrationBase = &migrations[0]
	}
}

func migrationsAreCanonical() bool {
	if len(migrations) != canonicalMigrationLen || cap(migrations) != canonicalMigrationCap {
		return false
	}
	if len(migrations) == 0 {
		return canonicalMigrationBase == nil
	}
	return &migrations[0] == canonicalMigrationBase
}

// prepareFreshWorkspaceTemplate, when set by the test binary, builds the
// checkpoint the first time a fresh workspace is published. It stays nil in
// production. It must not run from package init: some tests re-exec this
// binary with a missing TMPDIR before SQLite has started.
var prepareFreshWorkspaceTemplate func() error

func publishFreshWorkspaceTemplate(path string) error {
	if prepareFreshWorkspaceTemplate != nil {
		if err := prepareFreshWorkspaceTemplate(); err != nil {
			return err
		}
	}
	if !useFreshWorkspaceTemplate || len(freshTemplate) == 0 || !migrationsAreCanonical() {
		return nil
	}
	return os.WriteFile(path, freshTemplate, 0o644)
}
