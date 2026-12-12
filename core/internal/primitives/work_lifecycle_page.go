package primitives

import (
	"context"

	"agent-nexus-core/internal/resourceaccess"
)

func (s *Store) hiddenWorkPage(ctx context.Context, after string, limit int, visible func(string, string) bool) ([]string, string, bool, error) {
	scope, scoped := accessScopeFrom(ctx)
	if !scoped {
		return nil, "", false, invalidBoardRequest("principal read access scope is required for lifecycle pages")
	}
	refs := []string{}
	more := false
	// After retirement the compact control row is gone with the ledger; the
	// independent projection keeps every lifecycle position current.
	ledger := admissionLedgerSQL
	var retired bool
	if err := s.db.QueryRowContext(CanonicalMaintenanceContext(ctx), "SELECT "+resourceaccess.PrivateLegacyRetiredSQL).Scan(&retired); err != nil {
		return nil, "", false, err
	}
	if retired {
		ledger = "2"
	}
	for pass := 0; pass < maxWorkAccessFilterPasses; pass++ {
		source := `SELECT id FROM work_lifecycle_positions WHERE ledger=(` + ledger + `) AND id>?`
		args := []any{after}
		source += ` AND availability=0 UNION ALL SELECT id FROM work_lifecycle_positions WHERE ledger=(` + ledger + `) AND availability=1 AND owner=? AND id>?`
		args = append(args, scope.ActorID, after)
		args = append(args, limit+1)
		rows, err := s.db.QueryContext(ctx, `SELECT c.id,COALESCE(c.handle,'') FROM (`+source+`) p CROSS JOIN cards c ON c.id=p.id ORDER BY p.id LIMIT ?`, args...)
		if err != nil {
			return nil, "", false, err
		}
		cards := []map[string]any{}
		for rows.Next() {
			var id, handle string
			if err = rows.Scan(&id, &handle); err != nil {
				rows.Close()
				return nil, "", false, err
			}
			cards = append(cards, map[string]any{"id": id, "handle": handle})
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, "", false, err
		}
		more = len(cards) > limit
		cards = cards[:min(len(cards), limit)]
		if len(cards) == 0 {
			break
		}
		after = workString(cards[len(cards)-1]["id"])
		if visible != nil {
			cards, err = s.FilterCardAccess(ctx, cards, visible)
			if err != nil {
				return nil, "", false, err
			}
		}
		for _, c := range cards {
			refs = append(refs, "card:"+workString(c["id"]))
			if h := workString(c["handle"]); h != "" {
				refs = append(refs, "card:"+h)
			}
		}
		if len(refs) > 0 || !more {
			break
		}
	}
	return uniqueSortedStrings(refs), after, more, nil
}
