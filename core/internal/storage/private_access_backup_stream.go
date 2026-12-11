package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"

	"github.com/klauspost/compress/zstd"
)

// privateAccessBackupFreeBytes measures scratch capacity for a materialized
// decode. Tests replace it to prove the streaming path never needs scratch.
var privateAccessBackupFreeBytes = filesystemFreeBytes

const privateAccessBackupStreamChunk = 1 << 20

// privateAccessColdFile is the identity of a stopped live database file. The
// stream comparison is only meaningful while that file is the whole database
// (no WAL or rollback journal bytes) and nothing rewrites it.
type privateAccessColdFile struct {
	path string
	info os.FileInfo
}

// coldPrivateAccessLiveFile returns the live database when it has no pending
// WAL or journal bytes, or ok=false when a streaming comparison cannot prove
// anything and the materialized decode must be used.
func coldPrivateAccessLiveFile(path string) (privateAccessColdFile, bool, error) {
	if err := checkPrivateAccessBackupSidecars(path); err != nil {
		return privateAccessColdFile{}, false, nil
	}
	info, err := os.Lstat(path)
	if err != nil {
		return privateAccessColdFile{}, false, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return privateAccessColdFile{}, false, nil
	}
	return privateAccessColdFile{path: path, info: info}, true, nil
}

// unchanged reports whether the live file is still the one that was compared.
func (cold privateAccessColdFile) unchanged() error {
	if err := checkPrivateAccessBackupSidecars(cold.path); err != nil {
		return errors.New("live workspace database changed during backup verification")
	}
	info, err := os.Lstat(cold.path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, cold.info) || info.Size() != cold.info.Size() || !info.ModTime().Equal(cold.info.ModTime()) {
		return errors.New("live workspace database changed during backup verification")
	}
	return nil
}

// streamComparePrivateAccessBackup decodes a zstd SQLite payload in chunks and
// compares it with the stopped live database without writing anything. It
// returns true only when the decoded stream is byte-for-byte the live file and
// both the compressed bytes and the decoded bytes have the recorded digests.
// It returns false, nil when the payload differs from the live file, so the
// caller can fall back to a materialized decode.
func streamComparePrivateAccessBackup(ctx context.Context, path string, cold privateAccessColdFile, wantCompressed, wantDecoded string) (bool, error) {
	source, err := openPrivateAccessBackupFile(path)
	if err != nil {
		return false, err
	}
	defer source.Close()
	compressedHash := sha256.New()
	compressed := privateAccessBackupReader{ctx, io.TeeReader(source, compressedHash)}
	reader, err := zstd.NewReader(compressed, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return false, err
	}
	defer reader.Close()
	live, err := os.Open(cold.path)
	if err != nil {
		return false, err
	}
	defer live.Close()
	if opened, err := live.Stat(); err != nil || !os.SameFile(opened, cold.info) {
		return false, errors.New("live workspace database changed during backup verification")
	}
	decodedHash := sha256.New()
	decoded := privateAccessBackupReader{ctx, reader}
	want := make([]byte, privateAccessBackupStreamChunk)
	got := make([]byte, privateAccessBackupStreamChunk)
	for {
		n, readErr := io.ReadFull(decoded, want)
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return false, readErr
		}
		if n > 0 {
			_, _ = decodedHash.Write(want[:n])
			m, liveErr := io.ReadFull(live, got[:n])
			if liveErr != nil && liveErr != io.EOF && liveErr != io.ErrUnexpectedEOF {
				return false, liveErr
			}
			if m != n || !bytes.Equal(want[:n], got[:n]) {
				return false, nil
			}
		}
		if readErr != nil {
			break
		}
	}
	// The live file must end where the decoded stream ends.
	var extra [1]byte
	if n, err := live.Read(extra[:]); n != 0 || err != io.EOF {
		if err != nil && err != io.EOF {
			return false, err
		}
		return false, nil
	}
	// Bind the stream to the checksummed bundle: hash any compressed bytes
	// the decoder did not need, so a rewrite after SHA256SUMS is caught.
	if _, err := io.Copy(compressedHash, privateAccessBackupReader{ctx, source}); err != nil {
		return false, err
	}
	if hex.EncodeToString(compressedHash.Sum(nil)) != wantCompressed {
		return false, errors.New("backup bundle changed during verification")
	}
	if hex.EncodeToString(decodedHash.Sum(nil)) != wantDecoded {
		return false, errors.New("backup SQLite payload checksum mismatch")
	}
	return true, nil
}
