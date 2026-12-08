package rulingid

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

// Next allocates a date ID inside the caller's write transaction.
func Next(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, date time.Time) (string, error) {
	for {
		prefix := "R-" + date.UTC().Format("20060102") + "-"
		var last string
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(name),'') FROM standing_ruling_names
			WHERE name>=? AND name<=? AND length(name)=13`, prefix+"01", prefix+"99").Scan(&last); err != nil {
			return "", err
		}
		n := 0
		if len(last) == 13 {
			n, _ = strconv.Atoi(last[11:])
		}
		if n < 99 {
			return fmt.Sprintf("%s%02d", prefix, n+1), nil
		}
		date = date.AddDate(0, 0, 1)
	}
}
