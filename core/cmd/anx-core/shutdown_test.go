package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestServingShutdownWithOpenStreams(t *testing.T) {
	if os.Getenv("ANX_TEST_SHUTDOWN_CHILD") == "1" {
		os.Args = os.Args[:1]
		flag.CommandLine = flag.NewFlagSet("core", flag.ExitOnError)
		main()
		return
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServingShutdownWithOpenStreams$")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "TMPDIR=" + os.TempDir(), "ANX_TEST_SHUTDOWN_CHILD=1", "ANX_LISTEN_ADDR=" + addr, "ANX_WORKSPACE_ROOT=" + root, "ANX_SCHEMA_PATH=../../../contracts/anx-schema.yaml", "ANX_SIDECAR_ROUTER_ENABLED=false", "ANX_HOSTED_DEV_MODE=1", "ANX_ENABLE_DEV_ACTOR_MODE=true", "ANX_ALLOW_LOOPBACK_VERIFICATION_READS=true", "ANX_STREAM_POLL_INTERVAL=1m"}
	var log bytes.Buffer
	cmd.Stdout = &log
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	defer func() {
		cancel()
		<-done
		if t.Failed() {
			t.Log(log.String())
		}
	}()
	tr := &http.Transport{ResponseHeaderTimeout: 5 * time.Second}
	client := &http.Client{Transport: tr}
	defer tr.CloseIdleConnections()
	url := "http://" + addr
	for {
		res, err := client.Get(url + "/livez")
		if err == nil {
			res.Body.Close()
			break
		}
		select {
		case err := <-done:
			t.Fatalf("early exit: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(30 * time.Millisecond):
		}
	}
	for i := 0; i < 50; i++ {
		res, err := client.Get(url + "/stream/events")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
			b, _ := io.ReadAll(res.Body)
			t.Fatalf("stream %s: %s", res.Status, b)
		}
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("open streams delayed shutdown")
	}
	if !bytes.Contains(log.Bytes(), []byte("server stopped")) {
		t.Fatal("missing clean shutdown")
	}
	if st, err := os.Stat(filepath.Join(root, "state.sqlite-wal")); err == nil && st.Size() != 0 {
		t.Fatal(fmt.Errorf("WAL has %d bytes after exit", st.Size()))
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
