package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"agent-nexus-tools-anx-http-record/internal/proxy"
	"agent-nexus-tools-anx-http-record/internal/recorder"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		log.Fatal(err)
	}
}

func run(args []string) (retErr error) {
	cfg, err := parseFlags(args)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(cfg.outputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	outputFile, err := os.Create(cfg.outputPath)
	if err != nil {
		return fmt.Errorf("open output file: %w", err)
	}
	defer func() {
		if closeErr := outputFile.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("close output file: %w", closeErr)
		}
	}()

	jsonl := recorder.NewJSONLWriter(outputFile)
	handler, err := proxy.NewHandler(proxy.Options{
		Upstream:      cfg.upstream,
		Recorder:      jsonl,
		MaxBodyBytes:  cfg.maxBodyBytes,
		MutationsOnly: cfg.mutationsOnly,
		Logger:        log.Default(),
	})
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              cfg.listenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("anx-http-record listening on http://%s and forwarding to %s", cfg.listenAddr, cfg.upstream)
	log.Printf("writing JSONL recording to %s", cfg.outputPath)

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case sig := <-sigCh:
		log.Printf("received %s, shutting down", sig)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown server: %w", err)
		}
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	return nil
}

type config struct {
	listenAddr    string
	outputPath    string
	upstream      *url.URL
	maxBodyBytes  int64
	mutationsOnly bool
}

func parseFlags(args []string) (config, error) {
	var cfg config
	var upstreamRaw string

	fs := flag.NewFlagSet("anx-http-record", flag.ContinueOnError)
	fs.StringVar(&cfg.listenAddr, "listen", "127.0.0.1:8010", "listen address for the recording proxy")
	fs.StringVar(&upstreamRaw, "upstream", "", "required upstream base URL, for example http://127.0.0.1:8000")
	fs.StringVar(&cfg.outputPath, "output", "", "required JSONL output path")
	fs.Int64Var(&cfg.maxBodyBytes, "max-body-bytes", 1<<20, "max bytes of request or response body to retain per exchange")
	fs.BoolVar(&cfg.mutationsOnly, "mutations-only", false, "record only POST, PUT, PATCH, and DELETE exchanges")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}

	if upstreamRaw == "" {
		return cfg, fmt.Errorf("--upstream is required")
	}
	if cfg.outputPath == "" {
		return cfg, fmt.Errorf("--output is required")
	}
	if cfg.maxBodyBytes < 0 {
		return cfg, fmt.Errorf("--max-body-bytes must be >= 0")
	}

	upstream, err := url.Parse(upstreamRaw)
	if err != nil {
		return cfg, fmt.Errorf("parse --upstream: %w", err)
	}
	if upstream.Scheme != "http" && upstream.Scheme != "https" {
		return cfg, fmt.Errorf("--upstream must use http or https")
	}
	if upstream.Host == "" {
		return cfg, fmt.Errorf("--upstream host is required")
	}
	cfg.upstream = upstream
	return cfg, nil
}
