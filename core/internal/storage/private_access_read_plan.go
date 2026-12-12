package storage

import (
	"context"
	"database/sql/driver"
	"errors"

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
	return snapshot, proof, err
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
