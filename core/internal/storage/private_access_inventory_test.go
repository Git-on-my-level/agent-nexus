package storage_test

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"
)

// Keep the Release A inventory overlay alongside the feature until its
// migration number is reconciled with the other additive schema work.
func privateAccessInventory(t *testing.T, columns map[string][]string, writers map[string]string) accessInventory {
	t.Helper()
	const overlay = "testdata/private_access_storage.json"
	read := func(path string) accessInventory {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var inventory accessInventory
		if err := json.Unmarshal(data, &inventory); err != nil {
			t.Fatal(err)
		}
		return inventory
	}
	main := read("testdata/resource_access_storage.json")
	private := read(overlay)
	if os.Getenv("ANX_UPDATE_ACCESS_INVENTORY") == "1" {
		if private.Tables == nil {
			private.Tables = map[string]map[string]string{}
		}
		for table, cols := range columns {
			if !strings.HasPrefix(table, "ra_private_") {
				continue
			}
			if private.Tables[table] == nil {
				private.Tables[table] = map[string]string{}
			}
			for _, col := range cols {
				if private.Tables[table][col] == "" {
					private.Tables[table][col] = "UNCLASSIFIED"
				}
			}
		}
		private.Writers = map[string]string{}
		for name, fingerprint := range writers {
			if main.Writers[name] != fingerprint {
				private.Writers[name] = fingerprint
			}
		}
		data, err := json.MarshalIndent(private, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(overlay, append(data, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	maps.Copy(main.Tables, private.Tables)
	maps.Copy(main.Writers, private.Writers)
	return main
}
