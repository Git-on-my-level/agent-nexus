package storagecodec

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestRowCompressionFormatsAndModes(t *testing.T) {
	repeated := bytes.Repeat([]byte("compressible"), 100)
	random := make([]byte, 4096)
	rand.New(rand.NewSource(1)).Read(random)
	for _, tc := range []struct {
		name  string
		body  []byte
		mode  Mode
		packs bool
	}{
		{"threshold", repeated[:RowThreshold-1], On, false},
		{"compressible", repeated, On, true},
		{"no gain", random, On, false},
		{"marker collision", []byte(RowMagic + "raw"), On, true},
		{"off", repeated, Off, false},
		{"read-only", repeated, ReadOnly, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.packs && !StorageCompressionPhase2 {
				t.Skip("row packing ships in phase 2")
			}
			packed, err := PackRow(tc.body, tc.mode)
			if err != nil || (packed != nil) != tc.packs {
				t.Fatalf("PackRow = %d bytes, %v", len(packed), err)
			}
			if !tc.packs {
				return
			}
			if got, err := DecodeRow(packed, "blob"); err != nil || !bytes.Equal(got, tc.body) {
				t.Fatalf("BLOB round trip = %d bytes, %v", len(got), err)
			}
			if got, err := DecodeRow(packed, "text"); err != nil || !bytes.Equal(got, packed) {
				t.Fatalf("legacy TEXT was decoded: %v", err)
			}
		})
	}
	if _, err := DecodeRow([]byte(RowMagic+"broken"), "blob"); err == nil {
		t.Fatal("corrupt compressed BLOB decoded successfully")
	}
}

func TestCompressionDefaultsToReadOnly(t *testing.T) {
	t.Setenv("ANX_STORAGE_COMPRESSION", "")
	mode, err := Environment()
	if err != nil || mode != ReadOnly {
		t.Fatalf("default mode = %q, %v", mode, err)
	}
}

func TestPhase1ForcesReadOnly(t *testing.T) {
	if StorageCompressionPhase2 {
		t.Skip("phase 1 write guard")
	}
	t.Setenv("ANX_STORAGE_COMPRESSION", "on")
	if mode, err := Environment(); err != nil || mode != ReadOnly {
		t.Fatalf("effective mode = %q, %v", mode, err)
	}
	if packed, err := PackRow(bytes.Repeat([]byte("compressible"), 100), On); err != nil || packed != nil {
		t.Fatalf("direct PackRow with On = %d bytes, %v", len(packed), err)
	}
}
