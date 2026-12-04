package storage

import (
	"context"
	"database/sql/driver"
	"errors"

	"agent-nexus-core/internal/resourceaccess"
)

// Pooled scoped reads hold a deferred snapshot through the result cursor.
// An independent mode probe could choose legacy SQL after a cutover raced it.
func (c *scopeConnection) privateAccessReadSnapshot(ctx context.Context, conn driver.QueryerContext) (driver.Tx, string, error) {
	snapshot, err := c.BeginTx(ctx, driver.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, "", err
	}
	rows, err := conn.QueryContext(ctx, resourceaccess.PrivateAccessReadModeSQL, nil)
	if err != nil {
		return snapshot, "", err
	}
	var mode [1]driver.Value
	err = rows.Next(mode[:])
	if closeErr := rows.Close(); closeErr != nil {
		c.invalidate()
		err = errors.Join(err, closeErr)
	}
	s, _ := mode[0].(string)
	return snapshot, s, err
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
