package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrPrivateAccessParityMoved reports that the live snapshot verify-parity
// pinned did not hold. The run reads the live database in one transaction,
// so this indicates a driver or SQLite regression rather than ordinary
// concurrent writes; the comparison is discarded and may be rerun.
var ErrPrivateAccessParityMoved = errors.New("the live workspace snapshot moved during verify-parity; the comparison was discarded (rerun it)")

// privateAccessParityAfterScan lets tests commit a live write or run a WAL
// checkpoint between the scan and the comparison.
var privateAccessParityAfterScan func()

// liveStationaryMark is PRAGMA live.data_version, read on the run's own
// transaction. Inside one read transaction it changes only if the snapshot
// was released. It is not compared across transactions: a WAL TRUNCATE
// checkpoint resets the WAL header, which would read as a change.
type liveStationaryMark struct {
	dataVersion int64
}

func readLiveStationaryMark(ctx context.Context, tx *sql.Tx) (liveStationaryMark, error) {
	var mark liveStationaryMark
	if err := tx.QueryRowContext(ctx, `PRAGMA live.data_version`).Scan(&mark.dataVersion); err != nil {
		return mark, fmt.Errorf("verify-parity live data version: %w", err)
	}
	return mark, nil
}

func requireLiveStationary(ctx context.Context, tx *sql.Tx, before liveStationaryMark) error {
	after, err := readLiveStationaryMark(ctx, tx)
	if err != nil {
		return err
	}
	if after != before {
		return ErrPrivateAccessParityMoved
	}
	return nil
}
