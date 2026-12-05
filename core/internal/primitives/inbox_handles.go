package primitives

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"agent-nexus-core/internal/handles"
)

// InboxLookupID translates a routing key only. Callers must use the returned
// ID for the same scoped record and audience checks as legacy input.
func (s *Store) InboxLookupID(ctx context.Context, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	handle, ok := handles.ParseInboxHandle(ref)
	if !ok {
		return ref, nil
	}
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT inbox_id FROM inbox_handles WHERE handle=?`, handle).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ref, nil
	}
	return id, err
}

// AddInboxRefs adds navigation refs to an already authorized page. A single
// batch lookup seeks its IDs; it never scans the workspace's reservations.
func (s *Store) AddInboxRefs(ctx context.Context, items []map[string]any, idField, refField string) error {
	var ids []string
	for _, item := range items {
		if id := anyStringValue(item[idField]); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT h.inbox_id,h.handle FROM json_each(?) j JOIN inbox_handles h ON h.inbox_id=j.value`, string(encoded))
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[string]string, len(ids))
	for rows.Next() {
		var id, handle string
		if err := rows.Scan(&id, &handle); err != nil {
			return err
		}
		byID[id] = handle
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range items {
		if handle := byID[anyStringValue(item[idField])]; handle != "" {
			item[refField] = "inbox:" + handle
			if refField == "ref" {
				item["handle"] = handle
			}
		}
	}
	return nil
}
