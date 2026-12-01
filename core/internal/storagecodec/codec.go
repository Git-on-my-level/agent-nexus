// Package storagecodec implements the workspace's marked zstd storage format.
package storagecodec

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// StorageCompressionPhase2 enables migration 164 and all packing paths.
// Keep the decoders and SQLite function registration independent of it.
const StorageCompressionPhase2 = false

const (
	RowMagic      = "ANXZ1\x00"
	BlobMagic     = "ANXBLOBZ1\n"
	RowThreshold  = 256
	BlobThreshold = 512
	MaxRowBytes   = 64 << 20
)

type Mode string

const (
	On       Mode = "on"
	Off      Mode = "off"
	ReadOnly Mode = "read-only"
)

var logPackingDisabled sync.Once

// RequestedMode returns the configured mode before release-specific gates.
func RequestedMode() (Mode, error) {
	switch mode := Mode(strings.TrimSpace(os.Getenv("ANX_STORAGE_COMPRESSION"))); mode {
	case "", ReadOnly:
		return ReadOnly, nil
	case On, Off:
		return mode, nil
	default:
		return "", fmt.Errorf("ANX_STORAGE_COMPRESSION must be on, off, or read-only")
	}
}

func Environment() (Mode, error) {
	mode, err := RequestedMode()
	if !StorageCompressionPhase2 && mode == On {
		logPackingDisabled.Do(func() {
			log.Print("ANX_STORAGE_COMPRESSION=on: storage packing is disabled in this release; using read-only mode")
		})
		return ReadOnly, nil
	}
	return mode, err
}

var rowEncoder = sync.OnceValues(func() (*zstd.Encoder, error) {
	return zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithZeroFrames(true))
})
var rowDecoder = sync.OnceValues(func() (*zstd.Decoder, error) {
	return zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(MaxRowBytes))
})

func SavesEnough(before, after int64) bool {
	return after < before && before-after >= (before+9)/10
}

// PackRow returns nil when the original row representation should be kept.
// A magic-prefixed atom can be kept raw while writes are disabled because its
// digest distinguishes it from encoded data. Manifest TEXT is self-identifying.
func PackRow(raw []byte, mode Mode) ([]byte, error) {
	if !StorageCompressionPhase2 || mode != On || len(raw) > MaxRowBytes {
		return nil, nil
	}
	collision := bytes.HasPrefix(raw, []byte(RowMagic))
	if len(raw) < RowThreshold && !collision {
		return nil, nil
	}
	enc, err := rowEncoder()
	if err != nil {
		return nil, err
	}
	packed := enc.EncodeAll(raw, []byte(RowMagic))
	if collision || SavesEnough(int64(len(raw)), int64(len(packed))) {
		return packed, nil
	}
	return nil, nil
}

// Raw manifests are JSON TEXT. Atom bodies can be raw BLOBs, so their
// callers also use the atom digest to disambiguate a marker collision.
func IsPackedRow(raw []byte, sqliteType string) bool {
	return sqliteType == "blob" && bytes.HasPrefix(raw, []byte(RowMagic))
}

func DecodeRow(raw []byte, sqliteType string) ([]byte, error) {
	if !IsPackedRow(raw, sqliteType) {
		return raw, nil
	}
	dec, err := rowDecoder()
	if err != nil {
		return nil, err
	}
	return dec.DecodeAll(raw[len(RowMagic):], nil)
}
