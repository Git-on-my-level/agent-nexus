package app

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/hostidentity"
	"agent-nexus-cli/internal/httpclient"
)

// hostDisplayNameMaxRunes mirrors HostPatchRequest.display_name maxLength.
const hostDisplayNameMaxRunes = 120

const hostRenameUsage = "use anx host rename <host-id-or-slug> <display-name>, or anx host rename <host-id-or-slug> --clear to restore the slug"

// parseHostRename accepts `<host> <display-name>` or `<host> --clear`. An
// empty display name is the same as --clear: core resets it to the host slug.
func parseHostRename(args []string) (target string, display string, err error) {
	clear := false
	positional := []string{}
	for _, arg := range args {
		switch {
		case arg == "--clear":
			clear = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return "", "", errnorm.Usage("invalid_flags", "unknown flag "+arg+"; "+hostRenameUsage)
		default:
			positional = append(positional, arg)
		}
	}
	if clear && len(positional) != 1 || !clear && len(positional) != 2 {
		return "", "", errnorm.Usage("invalid_args", hostRenameUsage)
	}
	target = strings.TrimSpace(positional[0])
	if target == "" {
		return "", "", errnorm.Usage("invalid_args", hostRenameUsage)
	}
	if !clear {
		display = strings.TrimSpace(positional[1])
	}
	if utf8.RuneCountInString(display) > hostDisplayNameMaxRunes {
		return "", "", errnorm.Usage("invalid_args", "display name must be at most 120 characters")
	}
	return target, display, nil
}

// hostRename sets a host's friendly display name. A human auth-admin bearer
// (ANX_ACCESS_TOKEN) may rename any host; without one, this machine renames
// itself with its host-key proof.
func (a *App) hostRename(ctx context.Context, args []string, cfg config.Resolved) (*commandResult, error) {
	target, display, err := parseHostRename(args)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"display_name": display}
	if strings.TrimSpace(cfg.AccessToken) != "" {
		return a.invokeRawJSON(ctx, cfg, "host rename", "PATCH", "/hosts/"+url.PathEscape(target), body)
	}
	host, err := a.resolvedHost(cfg)
	if err != nil {
		return nil, err
	}
	if target != host.ID && target != host.Slug {
		return nil, errnorm.Local("host_rename_requires_admin", "only this machine can rename itself with its host key; rename "+target+" from Access > Machines in the browser or with a human ANX_ACCESS_TOKEN")
	}
	if cfg.Sources["base_url"] == "default" {
		cfg.BaseURL = host.BaseURL
	}
	raw, _ := json.Marshal(body)
	result, err := a.signedHostPatch(ctx, cfg, host, raw, "host.rename")
	if err != nil {
		return nil, err
	}
	return &commandResult{Data: result}, nil
}

// signedHostPatch sends PATCH /hosts/{id} with this host's key proof and no
// bearer token, as HostPatchRequest documents for host self-access.
func (a *App) signedHostPatch(ctx context.Context, cfg config.Resolved, host hostidentity.Host, body []byte, commandID string) (map[string]any, error) {
	key, err := hostidentity.Key(host)
	if err != nil {
		return nil, err
	}
	signed := time.Now().UTC().Format(time.RFC3339Nano)
	sum := sha256.Sum256(body)
	msg := "anx-host-patch|" + host.ID + "|" + signed + "|" + base64.RawURLEncoding.EncodeToString(sum[:])
	bare := cfg
	bare.AccessToken = ""
	client, err := httpclient.New(bare)
	if err != nil {
		return nil, err
	}
	resp, err := client.RawCall(ctx, httpclient.RawRequest{Method: "PATCH", Path: "/hosts/" + url.PathEscape(host.ID), Body: body, Headers: map[string]string{"X-ANX-Host-Key-Id": host.KeyID, "X-ANX-Host-Signed-At": signed, "X-ANX-Host-Signature": base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(msg)))}})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		failure := errnorm.FromHTTPFailure(resp.StatusCode, resp.Body)
		errnorm.EnrichForCommand(failure, commandID)
		return nil, failure
	}
	var result map[string]any
	if err := json.Unmarshal(resp.Body, &result); err != nil {
		return nil, err
	}
	return result, nil
}
