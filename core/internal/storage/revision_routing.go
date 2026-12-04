package storage

import (
	"context"
	"database/sql"
	"fmt"
)

// Keep indexed ASCII-folded seeks for historical revision spellings whose
// capitalization differs from the canonical row. These indexes belong to
// canonical relations and survive retirement of the access identity ledger.
// They are compatible with released readers, including the fenced loader.
func ensureCanonicalRevisionRouting(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `
CREATE INDEX IF NOT EXISTS idx_card_revisions_routing_id ON card_revisions(revision_id COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_document_revisions_routing_id ON document_revisions(revision_id COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_cards_revision_routing_id ON cards(id COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_documents_revision_routing_id ON documents(id COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_cards_revision_routing_handle ON cards(handle COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_documents_revision_routing_handle ON documents(handle COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_resource_handle_aliases_routing ON resource_handle_aliases(resource_type,alias_handle COLLATE NOCASE);
CREATE VIEW IF NOT EXISTS revision_alias_positions AS
SELECT resource_type,alias_handle,resource_id FROM resource_handle_aliases
WHERE resource_type IN ('card','document','card_revision','document_revision');`)
	if err != nil {
		return fmt.Errorf("ensure revision routing indexes: %w", err)
	}
	return nil
}
