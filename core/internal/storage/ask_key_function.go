package storage

import (
	"database/sql/driver"

	"agent-nexus-core/internal/asklint"
	"modernc.org/sqlite"
)

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("anx_ask_key_no_num", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		title, _ := args[0].(string)
		return asklint.AskKeyNoNum(title), nil
	})
}
