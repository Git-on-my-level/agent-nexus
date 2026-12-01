package resourceaccess

import (
	"bytes"
	"database/sql"
	"encoding/hex"
	"strings"
	"testing"

	"agent-nexus-core/internal/storagecodec"

	"github.com/klauspost/compress/zstd"
)

func TestSQLiteStorageFunctionsReadFabricatedPackedRows(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()

	manifest := []byte(`["` + strings.Repeat("card:example ", 80) + `"]`)
	atom := []byte(strings.Repeat("long atom with NUL\x00", 80))
	key, err := hex.DecodeString(AtomKey(string(atom)))
	if err != nil {
		t.Fatal(err)
	}
	packedManifest := encoder.EncodeAll(manifest, []byte(storagecodec.RowMagic))
	packedAtom := encoder.EncodeAll(atom, []byte(storagecodec.RowMagic))
	if _, err := db.Exec("CREATE TABLE packed_fixture(atom_key BLOB, body BLOB, content_refs_json TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO packed_fixture VALUES(?,?,?)", key, packedAtom, packedManifest); err != nil {
		t.Fatal(err)
	}
	var manifestRead string
	var atomRead, stored, storedKey []byte
	var kind string
	query := "SELECT " + ManifestSQL("content_refs_json") + "," + AtomBodySQL("body", "atom_key") +
		", body, atom_key, typeof(body) FROM packed_fixture"
	if err := db.QueryRow(query).Scan(&manifestRead, &atomRead, &stored, &storedKey, &kind); err != nil {
		t.Fatal(err)
	}
	if manifestRead != string(manifest) || !bytes.Equal(atomRead, atom) {
		t.Fatal("SQLite functions changed the logical manifest or atom")
	}
	if decoded, err := DecodeAtomBody(stored, storedKey, kind); err != nil || !bytes.Equal(decoded, atom) {
		t.Fatalf("Go atom reader decoded %d bytes, %v", len(decoded), err)
	}
}

func TestSQLiteStoragePackingFunctionMatchesPhase(t *testing.T) {
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	atom := []byte(strings.Repeat("compressible atom ", 100))
	var stored []byte
	if err := db.QueryRow("SELECT anx_storage_pack_atom(?)", atom).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	manifest := ReferenceManifest(`["` + string(atom) + `"]`)
	value, err := manifest.Value()
	if err != nil {
		t.Fatal(err)
	}
	if !storagecodec.StorageCompressionPhase2 {
		if !bytes.Equal(stored, atom) || value != string(manifest) {
			t.Fatal("phase 1 packed a row")
		}
		return
	}
	if !storagecodec.IsPackedRow(stored, "blob") {
		t.Fatal("phase 2 did not pack the atom")
	}
	if packed, ok := value.([]byte); !ok || !storagecodec.IsPackedRow(packed, "blob") {
		t.Fatal("phase 2 did not pack the manifest")
	}
}
