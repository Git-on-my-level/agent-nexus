package recorder

import (
	"bytes"
	"io"
	"sync"
	"testing"
)

func TestLimitedBufferHonorsIOWriterContractOnTruncation(t *testing.T) {
	buf := NewLimitedBuffer(5)

	n, err := io.Copy(buf, bytes.NewReader([]byte("hello world")))
	if err != nil {
		t.Fatalf("io.Copy into LimitedBuffer returned error: %v", err)
	}
	if n != 11 {
		t.Fatalf("io.Copy wrote %d bytes, want 11", n)
	}
	if string(buf.Bytes()) != "hello" {
		t.Fatalf("Bytes() = %q, want %q", buf.Bytes(), "hello")
	}
	if !buf.Truncated() {
		t.Fatal("Truncated() = false, want true")
	}
}

func TestLimitedBufferConcurrentWriteAndReadIsRaceFree(t *testing.T) {
	buf := NewLimitedBuffer(64)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			if _, err := buf.Write([]byte("chunk-data")); err != nil {
				t.Errorf("Write() error = %v", err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_ = buf.Bytes()
			_ = buf.Truncated()
		}
	}()
	wg.Wait()

	if len(buf.Bytes()) != 64 {
		t.Fatalf("len(Bytes()) = %d, want 64", len(buf.Bytes()))
	}
	if !buf.Truncated() {
		t.Fatal("Truncated() = false, want true")
	}
}
