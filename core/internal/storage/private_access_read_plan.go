package storage

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"

	"agent-nexus-core/internal/resourceaccess"
)

// Pooled scoped reads hold a deferred snapshot through the result cursor.
// An independent proof could choose another reader after a cutover raced it.
func (c *scopeConnection) privateAccessReadSnapshot(ctx context.Context, conn driver.QueryerContext) (driver.Tx, resourceaccess.PrivateReadProof, error) {
	var proof resourceaccess.PrivateReadProof
	snapshot, err := c.BeginTx(ctx, driver.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, proof, err
	}
	rows, err := conn.QueryContext(ctx, resourceaccess.PrivateReadProofSQL, nil)
	if err != nil {
		return snapshot, proof, err
	}
	var values [2]driver.Value
	err = rows.Next(values[:])
	if closeErr := rows.Close(); closeErr != nil {
		c.invalidate()
		err = errors.Join(err, closeErr)
	}
	proof.Mode, _ = values[0].(string)
	settled, _ := values[1].(int64)
	proof.Settled = settled == 1
	if err == nil && proof.Mode == "on" && !proof.Settled {
		if own, ownErr := c.privateOwnPass(ctx, conn); ownErr != nil {
			err = ownErr
		} else if own {
			// This request's own write queued the pending re-match alone.
			proof.Settled = true
		} else {
			err = c.requirePrivateReadable(ctx, conn)
		}
	}
	return snapshot, proof, err
}

// requirePrivateReadable fails an unsettled read closed on a retired
// workspace, in the proof's own snapshot: the dynamic statement it would run
// names legacy relations that no longer exist.
func (c *scopeConnection) requirePrivateReadable(ctx context.Context, conn driver.QueryerContext) error {
	rows, err := conn.QueryContext(ctx, "SELECT "+resourceaccess.PrivateLegacyRetiredSQL, nil)
	if err != nil {
		return err
	}
	var values [1]driver.Value
	err = rows.Next(values[:])
	if closeErr := rows.Close(); closeErr != nil {
		c.invalidate()
		err = errors.Join(err, closeErr)
	}
	if err != nil {
		return err
	}
	if retired, _ := values[0].(int64); retired == 1 {
		resourceaccess.NotePrivateAccessSettling(ctx)
		return resourceaccess.ErrPrivateAccessSettling
	}
	return nil
}
func (c *scopeConnection) finishPrivateAccessRead(snapshot driver.Tx, err error) error {
	if snapshot != nil {
		if rollbackErr := snapshot.Rollback(); rollbackErr != nil {
			c.invalidate()
			return errors.Join(err, rollbackErr)
		}
	}
	return err
}

// privateOwnPass compares the request's own-write witness with the current
// one in the proof's snapshot: equal means the pending pass is exactly the
// re-match that request's last write queued, with nothing changed since.
func (c *scopeConnection) privateOwnPass(ctx context.Context, conn driver.QueryerContext) (bool, error) {
	witness := resourceaccess.PrivateOwnPassWitness(ctx)
	if witness == "" {
		return false, nil
	}
	rows, err := conn.QueryContext(ctx, resourceaccess.PrivateOwnPassWitnessSQL, nil)
	if err != nil {
		return false, err
	}
	var values [1]driver.Value
	err = rows.Next(values[:])
	if closeErr := rows.Close(); closeErr != nil {
		c.invalidate()
		return false, errors.Join(err, closeErr)
	}
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	current, _ := values[0].(string)
	return current == witness, nil
}
