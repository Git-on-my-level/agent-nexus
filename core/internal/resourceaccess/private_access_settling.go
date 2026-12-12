package resourceaccess

import (
	"context"
	"errors"
	"strings"
)

// ErrPrivateAccessSettling reports a read refused on a retired workspace
// (journal 177) while the independent projection is unsettled: a scan is
// pending, possibly a stage-0 rebuild that has cleared the closure. There is
// no legacy reader to fall back to, so the read fails closed; it is
// retryable once the background scan drains.
var ErrPrivateAccessSettling = errors.New("private access index is settling after a change; retry shortly")

// RequirePrivateReadable fails closed when a proof made in the caller's
// snapshot is unsettled on a retired workspace. Unretired and off workspaces
// keep their dynamic legacy reader. Callers pass the same snapshot so the
// retired probe (sqlite_schema only) agrees with the proof.
func RequirePrivateReadable(ctx context.Context, q QueryRower, mode string, settled bool) error {
	if settled || mode != "on" {
		return nil
	}
	var retired bool
	if err := q.QueryRowContext(ctx, "SELECT "+PrivateLegacyRetiredSQL).Scan(&retired); err != nil {
		return err
	}
	if retired {
		NotePrivateAccessSettling(ctx)
		return ErrPrivateAccessSettling
	}
	return nil
}

// IsPrivateAccessSettling reports a settling refusal, including one raised
// inside SQLite by a transaction read that failed closed: the driver carries
// only the function's message text across the statement boundary.
func IsPrivateAccessSettling(err error) bool {
	return err != nil && (errors.Is(err, ErrPrivateAccessSettling) || strings.Contains(err.Error(), ErrPrivateAccessSettling.Error()))
}
