package importer

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractZipRejectsSymlinksAndTraversal(t *testing.T) {
	t.Run("rejects symlink entry", func(t *testing.T) {
		zipPath := filepath.Join(t.TempDir(), "symlink.zip")
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		hdr := &zip.FileHeader{Name: "escape"}
		hdr.SetMode(os.ModeSymlink | 0o777)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("/etc/passwd")); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}

		err = extractZip(zipPath, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("expected symlink rejection error, got %v", err)
		}
	})

	t.Run("rejects path traversal entry", func(t *testing.T) {
		zipPath := filepath.Join(t.TempDir(), "traversal.zip")
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		w, err := zw.Create("../escape.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("bad")); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}

		err = extractZip(zipPath, t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "escapes target root") {
			t.Fatalf("expected path traversal rejection error, got %v", err)
		}
	})

	t.Run("extracts regular file", func(t *testing.T) {
		zipPath := filepath.Join(t.TempDir(), "ok.zip")
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		w, err := zw.Create("docs/readme.md")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("# Hello\n")); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}

		outDir := t.TempDir()
		if err := extractZip(zipPath, outDir); err != nil {
			t.Fatalf("extractZip() error = %v", err)
		}
		got, err := os.ReadFile(filepath.Join(outDir, "docs", "readme.md"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "# Hello\n" {
			t.Fatalf("extracted content = %q, want %q", got, "# Hello\n")
		}
	})
}
