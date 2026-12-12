package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// ErrPrivateAccessParityMoved reports that the live workspace committed
// writes while verify-parity was reading it. The scan reads the live database
// across many scratch transactions, so a concurrent write could appear on one
// side of the comparison only. The result is discarded rather than reported
// as a mismatch; rerun when the workspace is quiet (or with core stopped).
var ErrPrivateAccessParityMoved = errors.New("the live workspace changed during verify-parity; the comparison was discarded (rerun when writes are quiet, or stop core)")

// privateAccessParityAfterScan lets tests commit a live write between the
// scan and the stationary check.
var privateAccessParityAfterScan func()

// liveStationaryMark identifies the committed state of the attached live
// database. data_version changes on this connection when any other
// connection commits; the file sizes and times also catch a checkpoint or a
// commit that raced the first read.
type liveStationaryMark struct {
	dataVersion       int64
	dbSize, walSize   int64
	dbMtime, walMtime int64
}

func readLiveStationaryMark(ctx context.Context, db *sql.DB, path string) (liveStationaryMark, error) {
	var mark liveStationaryMark
	if err := db.QueryRowContext(ctx, `PRAGMA live.data_version`).Scan(&mark.dataVersion); err != nil {
		return mark, fmt.Errorf("verify-parity live data version: %w", err)
	}
	if info, err := os.Stat(path); err == nil {
		mark.dbSize, mark.dbMtime = info.Size(), info.ModTime().UnixNano()
	} else {
		return mark, err
	}
	if info, err := os.Stat(path + "-wal"); err == nil {
		mark.walSize, mark.walMtime = info.Size(), info.ModTime().UnixNano()
	} else if !errors.Is(err, os.ErrNotExist) {
		return mark, err
	}
	return mark, nil
}

func requireLiveStationary(ctx context.Context, db *sql.DB, path string, before liveStationaryMark) error {
	after, err := readLiveStationaryMark(ctx, db, path)
	if err != nil {
		return err
	}
	if after != before {
		return ErrPrivateAccessParityMoved
	}
	return nil
}
