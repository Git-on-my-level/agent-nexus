package blob

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestStreamToWriterAndHashBounds(t *testing.T) {
	t.Parallel()

	t.Run("negative maxBytes rejects immediately", func(t *testing.T) {
		var dst bytes.Buffer
		h := newSHA256Hasher()
		n, err := streamToWriterAndHash(&dst, strings.NewReader("abc"), h, -1)
		if !errors.Is(err, ErrUploadTooLarge) || n != 0 || dst.Len() != 0 {
			t.Fatalf("got n=%d err=%v len=%d, want 0/ErrUploadTooLarge/0", n, err, dst.Len())
		}
	})

	t.Run("zero maxBytes accepts empty and rejects non-empty", func(t *testing.T) {
		var dst bytes.Buffer
		h := newSHA256Hasher()
		n, err := streamToWriterAndHash(&dst, strings.NewReader(""), h, 0)
		if err != nil || n != 0 {
			t.Fatalf("empty with maxBytes=0: got n=%d err=%v", n, err)
		}
		n, err = streamToWriterAndHash(&dst, strings.NewReader("x"), newSHA256Hasher(), 0)
		if !errors.Is(err, ErrUploadTooLarge) || n != 1 {
			t.Fatalf("1 byte with maxBytes=0: got n=%d err=%v", n, err)
		}
	})

	t.Run("exact limit succeeds and limit+1 returns ErrUploadTooLarge", func(t *testing.T) {
		payload := "hello world"
		var dst bytes.Buffer
		h := newSHA256Hasher()
		n, err := streamToWriterAndHash(&dst, strings.NewReader(payload), h, int64(len(payload)))
		if err != nil || n != int64(len(payload)) || dst.String() != payload {
			t.Fatalf("exact limit failed: n=%d err=%v dst=%q", n, err, dst.String())
		}
		wantSum := sha256.Sum256([]byte(payload))
		if got := sha256HexDigest(h); got != hex.EncodeToString(wantSum[:]) {
			t.Fatalf("digest mismatch: got %q want %q", got, hex.EncodeToString(wantSum[:]))
		}

		dst.Reset()
		n, err = streamToWriterAndHash(&dst, strings.NewReader(payload+"!"), newSHA256Hasher(), int64(len(payload)))
		if !errors.Is(err, ErrUploadTooLarge) || n != int64(len(payload)+1) {
			t.Fatalf("over limit: got n=%d err=%v", n, err)
		}
	})

	t.Run("MaxInt64 does not overflow LimitReader", func(t *testing.T) {
		payload := "unbounded-payload"
		var dst bytes.Buffer
		h := newSHA256Hasher()
		n, err := streamToWriterAndHash(&dst, strings.NewReader(payload), h, math.MaxInt64)
		if err != nil || n != int64(len(payload)) || dst.String() != payload {
			t.Fatalf("MaxInt64 truncated/failed: n=%d err=%v dst=%q", n, err, dst.String())
		}
		wantSum := sha256.Sum256([]byte(payload))
		if got := sha256HexDigest(h); got != hex.EncodeToString(wantSum[:]) {
			t.Fatalf("digest mismatch: got %q want %q", got, hex.EncodeToString(wantSum[:]))
		}
	})
}
