// Workspace maintenance sends explicitly selected repairs to a running core.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const workspaceMaintenanceUsage = "usage: anx-core workspace-maintenance <rebuild-projections|rebuild-blob-usage|access-index-status> [--base-url URL] [--timeout DURATION]"

func workspaceMaintenance(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", workspaceMaintenanceUsage)
	}
	method := http.MethodPost
	path := ""
	switch args[0] {
	case "rebuild-projections":
		path = "/derived/rebuild"
	case "rebuild-blob-usage":
		path = "/ops/blob-usage/rebuild"
	case "access-index-status":
		method, path = http.MethodGet, "/auth/access/index"
	case "help", "--help", "-h":
		fmt.Fprintln(stdout, workspaceMaintenanceUsage)
		return nil
	default:
		return fmt.Errorf("unknown workspace maintenance command %q\n%s", args[0], workspaceMaintenanceUsage)
	}

	defaultURL := strings.TrimSpace(getenv("ANX_CORE_BASE_URL"))
	if defaultURL == "" {
		defaultURL = "http://127.0.0.1:8000"
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	baseURL := flags.String("base-url", defaultURL, "URL for the running workspace core")
	deadline := flags.Duration("timeout", 2*time.Minute, "Maximum time to wait for core")
	var actorID string
	if args[0] == "rebuild-projections" {
		flags.StringVar(&actorID, "actor-id", "", "Actor to attribute the projection rebuild to")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *deadline <= 0 {
		return fmt.Errorf("expected flags only and a positive timeout")
	}
	base, err := url.Parse(strings.TrimSpace(*baseURL))
	if err != nil || base.Hostname() == "" || (base.Scheme != "http" && base.Scheme != "https") ||
		base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return fmt.Errorf("base URL must be an HTTP(S) URL without credentials, query or fragment")
	}
	token := strings.TrimSpace(getenv("ANX_ACCESS_TOKEN"))
	if token == "" {
		return fmt.Errorf("set ANX_ACCESS_TOKEN to an authorized workspace bearer")
	}

	ctx, cancel := context.WithTimeout(ctx, *deadline)
	defer cancel()
	var body io.Reader
	if method == http.MethodPost {
		payload := struct {
			ActorID string `json:"actor_id,omitempty"`
		}{ActorID: strings.TrimSpace(actorID)}
		var encoded bytes.Buffer
		if err := json.NewEncoder(&encoded).Encode(payload); err != nil {
			return err
		}
		body = &encoded
	}
	target := base.JoinPath(path)
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s returned HTTP %d", method, path, resp.StatusCode)
	}
	_, err = io.Copy(stdout, resp.Body)
	return err
}
