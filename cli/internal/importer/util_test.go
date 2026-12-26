package importer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUtilHelpersAndInventoryRoundTrip(t *testing.T) {
	t.Parallel()

	if got := contentPreview("ab\x00cd", -5); got != "" {
		t.Fatalf("negative limit preview = %q, want empty", got)
	}
	if got := contentPreview("ab\x00cd", 0); got != "" {
		t.Fatalf("zero limit preview = %q, want empty", got)
	}
	if got := contentPreview("ab\x00cd", 3); got != "abc" {
		t.Fatalf("preview = %q, want abc", got)
	}

	if got := slugify("  Hello, World!! "); got != "hello-world" {
		t.Fatalf("slugify = %q", got)
	}
	if got := slugify("!!!"); got != "import" {
		t.Fatalf("slugify fallback = %q", got)
	}
	if got := canonicalTitle("  Foo---Bar   Baz! "); got != "foo bar baz" {
		t.Fatalf("canonicalTitle = %q", got)
	}

	dir := t.TempDir()
	invPath := filepath.Join(dir, "inventory.jsonl")
	want := []InventoryRecord{
		{SourceID: "item-1", RelPath: "a.md", TitleHint: "Alpha"},
		{SourceID: "item-2", RelPath: "b.md", TitleHint: "Beta"},
	}
	if err := writeInventory(invPath, want); err != nil {
		t.Fatalf("writeInventory: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "inventory.jsonl" {
		t.Fatalf("unexpected files left in dir: %v", entries)
	}
	got, err := loadInventory(invPath)
	if err != nil {
		t.Fatalf("loadInventory: %v", err)
	}
	if len(got) != 2 || got[0].SourceID != "item-1" || got[1].TitleHint != "Beta" {
		t.Fatalf("round-trip mismatch: %+v", got)
	}

	// Ref substitution should replace $REF: keys recursively without mutating input.
	input := map[string]any{
		"ref":  "$REF:root",
		"list": []string{"$REF:root", "literal"},
	}
	replaced := substituteRefs(input, map[string]string{"root": "card:123"}).(map[string]any)
	if replaced["ref"] != "card:123" || input["ref"] != "$REF:root" {
		t.Fatalf("unexpected substitution: replaced=%+v input=%+v", replaced, input)
	}
}
