package blob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"os"

	"agent-nexus-core/internal/storagecodec"

	"github.com/klauspost/compress/zstd"
)

type decodedFile struct {
	reader  *zstd.Decoder
	payload io.Reader
	file    *os.File
	digest  hash.Hash
	address string
}

func (r *decodedFile) Read(p []byte) (int, error) {
	n, err := r.payload.Read(p)
	if r.digest != nil {
		_, _ = r.digest.Write(p[:n])
		if errors.Is(err, io.EOF) && sha256HexDigest(r.digest) != r.address {
			err = errors.New("decoded blob content hash mismatch")
		}
	}
	if err != nil && !errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", ErrCorruptBlob, err)
	}
	return n, err
}

func (r *decodedFile) Close() error {
	r.reader.Close()
	return r.file.Close()
}

func openRegularBlob(path string) (*os.File, os.FileInfo, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrBlobNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		if err == nil {
			err = ErrBlobNotFound
		}
		return nil, nil, err
	}
	return file, info, nil
}

// OpenLocalFile streams the payload. A marked legacy file is returned raw if
// the decoder fails before producing its first byte and the raw hash matches.
// Callers that need to disambiguate a legacy file containing a valid frame
// must use a full Read, which can verify the decoded hash before returning data.
func OpenLocalFile(ctx context.Context, path, hash string) (io.ReadCloser, int64, error) {
	file, info, err := openRegularBlob(path)
	if err != nil {
		return nil, 0, err
	}
	marked, size, err := blobFrameSize(file, info.Size())
	if !marked && err == nil {
		return file, info.Size(), nil
	}
	if err == nil {
		var decoder *zstd.Decoder
		decoder, err = openBlobDecoder(ctx, file, info.Size())
		if err == nil {
			var first [1]byte
			var n int
			n, err = decoder.Read(first[:])
			if err == nil || (size == 0 && errors.Is(err, io.EOF) && (hash == "" || hash == blobContentHash(nil))) {
				r := &decodedFile{reader: decoder, payload: io.MultiReader(bytes.NewReader(first[:n]), decoder), file: file, address: hash}
				if hash != "" {
					r.digest = newSHA256Hasher()
				}
				return r, size, nil
			}
			decoder.Close()
		}
	}
	// The first read has yielded no bytes, so we can still switch to raw and
	// return its physical size. Keep the same descriptor across the fallback.
	if marked && hash != "" {
		rawErr := verifyRawBlob(ctx, file, hash)
		if rawErr == nil {
			return file, info.Size(), nil
		}
		err = errors.Join(err, rawErr)
	}
	file.Close()
	if marked {
		err = fmt.Errorf("%w: %w", ErrCorruptBlob, err)
	}
	return nil, 0, err
}

// blobFrameSize inspects only the marker and frame header and leaves the
// descriptor offset alone. A malformed frame header may be a raw collision.
func blobFrameSize(file *os.File, physicalSize int64) (marked bool, size int64, err error) {
	var prefix [len(storagecodec.BlobMagic) + zstd.HeaderMaxSize]byte
	n, err := file.ReadAt(prefix[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, 0, err
	}
	if !bytes.HasPrefix(prefix[:n], []byte(storagecodec.BlobMagic)) {
		return false, physicalSize, nil
	}
	var header zstd.Header
	if err := header.Decode(prefix[len(storagecodec.BlobMagic):n]); err != nil {
		return true, physicalSize, fmt.Errorf("read local blob frame header: %w", err)
	}
	if header.Skippable || !header.HasFCS || header.FrameContentSize > math.MaxInt64 {
		return true, physicalSize, errors.New("local blob frame has no usable content size")
	}
	return true, int64(header.FrameContentSize), nil
}

func openBlobDecoder(ctx context.Context, file *os.File, physicalSize int64) (*zstd.Decoder, error) {
	offset := int64(len(storagecodec.BlobMagic))
	frame := io.NewSectionReader(file, offset, physicalSize-offset)
	return zstd.NewReader(contextReader{ctx, frame}, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(64<<20))
}

func readLocalBlob(ctx context.Context, path, hash string) ([]byte, error) {
	file, info, err := openRegularBlob(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	marked, _, frameErr := blobFrameSize(file, info.Size())
	if !marked {
		if frameErr != nil {
			return nil, frameErr
		}
		return io.ReadAll(contextReader{ctx, file})
	}
	if frameErr == nil {
		var decoder *zstd.Decoder
		decoder, frameErr = openBlobDecoder(ctx, file, info.Size())
		if frameErr == nil {
			var logical []byte
			logical, frameErr = io.ReadAll(contextReader{ctx, decoder})
			decoder.Close()
			if frameErr == nil {
				if blobContentHash(logical) == hash {
					return logical, nil
				}
				frameErr = errors.New("decoded blob content hash mismatch")
			}
		}
	}
	raw, err := io.ReadAll(contextReader{ctx, file})
	if err == nil && blobContentHash(raw) == hash {
		return raw, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%w: %w", ErrCorruptBlob, frameErr)
}

func blobContentHash(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func verifyRawBlob(ctx context.Context, file *os.File, hash string) error {
	digest := newSHA256Hasher()
	if _, err := io.Copy(digest, contextReader{ctx, file}); err != nil {
		return err
	}
	if sha256HexDigest(digest) != hash {
		return errors.New("raw blob content hash mismatch")
	}
	_, err := file.Seek(0, io.SeekStart)
	return err
}
