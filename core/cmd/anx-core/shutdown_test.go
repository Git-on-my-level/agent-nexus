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
	"sync"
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

func TestDrainHTTPJoinsHandlersAfterForceClose(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/block", func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	})
	srv := &http.Server{Handler: mux}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	conns := trackConnections(srv)
	go func() { _ = srv.Serve(ln) }()
	go func() {
		res, err := http.Get("http://" + ln.Addr().String() + "/block")
		if err == nil {
			res.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}
	done := make(chan error, 1)
	go func() {
		done <- drainHTTP(srv, conns, time.Now().Add(30*time.Millisecond))
	}()
	select {
	case err := <-done:
		t.Fatalf("drain returned while the handler was still running: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("drain did not return after the handler finished")
	}
}

func TestJoinBackgroundWaitsForMaintenance(t *testing.T) {
	var workers sync.WaitGroup
	workers.Add(1)
	release := make(chan struct{})
	go func() {
		defer workers.Done()
		<-release
	}()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		joinBackground(cancel, &workers, nil)
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("background join returned while maintenance was still running")
	case <-time.After(50 * time.Millisecond):
	}
	if ctx.Err() == nil {
		t.Fatal("maintenance context was not cancelled")
	}
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("background join did not return")
	}
}
