package resourceaccess

import (
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"agent-nexus-core/internal/storagecodec"

	"modernc.org/sqlite"
)

// ManifestSQL keeps both SQLite's storage class and the original bytes.
// modernc's scalar TEXT arguments are NUL-terminated, so pass the bytes
// separately from typeof. The result is TEXT for JSON and SQL comparisons.
func ManifestSQL(value string) string {
	return "CAST(anx_storage_unz(CAST(" + value + " AS BLOB),typeof(" + value + ")) AS TEXT)"
}

func AtomBodySQL(body, key string) string {
	return "anx_storage_atom_body(CAST(" + body + " AS BLOB)," + key + ",typeof(" + body + "))"
}

// DecodeAtomBody handles migration 156's raw BLOB rows, including legacy
// payloads that happen to start with the format marker.
func DecodeAtomBody(raw []byte, key []byte, sqliteType string) ([]byte, error) {
	if !storagecodec.IsPackedRow(raw, sqliteType) {
		return raw, nil
	}
	digest := hex.EncodeToString(key)
	if AtomKey(string(raw)) == digest {
		return raw, nil
	}
	body, err := storagecodec.DecodeRow(raw, sqliteType)
	if err != nil || AtomKey(string(body)) != digest {
		return nil, fmt.Errorf("compressed access atom does not match its digest")
	}
	return body, nil
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("anx_storage_unz", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if args[0] == nil {
			return nil, nil
		}
		raw, ok := args[0].([]byte)
		kind, valid := args[1].(string)
		if !ok || !valid {
			return nil, errors.New("stored manifest requires bytes and a SQLite type")
		}
		return storagecodec.DecodeRow(raw, kind)
	})
	sqlite.MustRegisterDeterministicScalarFunction("anx_storage_atom_body", 3, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if args[0] == nil {
			return nil, nil
		}
		raw, ok := args[0].([]byte)
		key, keyOK := args[1].([]byte)
		kind, typeOK := args[2].(string)
		if !ok || !keyOK || !typeOK {
			return nil, errors.New("stored atom requires bytes, a digest, and a SQLite type")
		}
		return DecodeAtomBody(raw, key, kind)
	})
	// The environment controls writes. This function must never be used in a
	// generated value or index that requires a deterministic result.
	sqlite.MustRegisterScalarFunction("anx_storage_pack_atom", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		value, ok := args[0].([]byte)
		if !ok {
			return nil, errors.New("atom packing requires a BLOB argument")
		}
		mode, err := storagecodec.Environment()
		if err != nil {
			return nil, err
		}
		packed, err := storagecodec.PackRow(value, mode)
		if err != nil || packed != nil {
			return packed, err
		}
		return value, nil
	})
}

// ManifestColumnSQL builds ownership programs. Phase 1 retains the released
// trigger SQL while runtime queries use ManifestSQL directly.
func ManifestColumnSQL(prefix, column string) string {
	if storagecodec.StorageCompressionPhase2 && strings.EqualFold(column, "content_refs_json") {
		return ManifestSQL(prefix + column)
	}
	return prefix + column
}
