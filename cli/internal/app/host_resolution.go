package app

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/filelock"
	"agent-nexus-cli/internal/hostidentity"
	"agent-nexus-cli/internal/httpclient"
)

var agentNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

type tokenCache struct {
	Token     string         `json:"token"`
	ExpiresAt time.Time      `json:"expires_at"`
	Agent     map[string]any `json:"agent"`
}

func (a *App) identityName(cfg config.Resolved) (string, string, error) {
	if cfg.As != "" {
		if !agentNamePattern.MatchString(cfg.As) {
			return "", "", errnorm.Usage("invalid_agent_name", "--as requires a lowercase agent name")
		}
		return cfg.As, cfg.IdentitySource, nil
	}
	// Runtime evidence can suggest a name, but never authenticates a principal.
	// Explicit --as/ANX_AS above always wins; missing/old providers keep the direct path.
	managedRuntimeEvidence := false
	runtimeReportAvailable := false
	var report *runtimeIdentityReport
	if a.runtimeIdentity != nil {
		if observed, err := a.runtimeIdentity(); err == nil && observed != nil {
			report = observed
			runtimeReportAvailable = true
			managedRuntimeEvidence = report.Execution.ID != nil
			if report.Provider.ID != nil {
				name := agentctlName(*report.Provider.ID)
				if agentNamePattern.MatchString(name) && report.Provider.Confidence != "unknown" && !(report.Provider.Provenance == "native_environment" && a.ambiguousNativeHarness()) {
					if (report.Provider.Provenance == "managed_environment" || report.Provider.Provenance == "execution_journal") && a.nativeHarnessConflicts(name) {
						return "", "", errnorm.Usage("identity_unresolved", "runtime identity conflicts with inherited harness markers; pass --as <name> or set ANX_AS")
					}
					return name, "provider:agentctl", nil
				}
			}
		}
	}
	managedContext := managedRuntimeEvidence || strings.TrimSpace(a.Getenv("AGENTCTL_EXECUTION_ID")) != "" || strings.TrimSpace(a.Getenv("AGENTCTL_ADAPTER")) != "" || strings.TrimSpace(a.Getenv("AGENTCTL_AUTHORITY")) != ""
	if runtimeReportAvailable && managedContext {
		// A supported provider may intentionally suppress inherited or conflicting
		// context. Do not resurrect its rejected evidence through the legacy path.
		return "", "", unresolvedIdentityError("runtime could not establish the current managed identity")
	}
	// Verified with installed agentctl v0.11.1 on 2026-09-27 by running
	// `agentctl run -- /bin/sh -c 'env'`: children receive ADAPTER,
	// EXECUTION_ID, HOST_ID, LABELS and AUTHORITY with the AGENTCTL_ prefix.
	if adapter := strings.TrimSpace(a.Getenv("AGENTCTL_ADAPTER")); adapter != "" && a.Getenv("AGENTCTL_EXECUTION_ID") != "" {
		adapter = agentctlName(adapter)
		if !agentNamePattern.MatchString(adapter) {
			return "", "", errnorm.Usage("invalid_agent_name", "agentctl adapter cannot be used as an agent name; pass --as")
		}
		if a.nativeHarnessConflicts(adapter) {
			return "", "", errnorm.Usage("identity_unresolved", "legacy runtime identity conflicts with inherited harness markers; pass --as <name> or set ANX_AS")
		}
		return adapter, "agentctl", nil
	}
	// Incomplete or unknown managed identity must not reuse a parent harness's
	// inherited markers. Ask for an explicit principal rather than misattribute it.
	if managedContext {
		return "", "", errnorm.Usage("identity_unresolved", "managed runtime identity is incomplete; pass --as <name> or set ANX_AS")
	}
	// Grok tool shells export GROK_AGENT=1 (observed in T3 Code on 2026-12-05).
	// Parent markers such as CLAUDECODE are inherited in that nest and must not
	// rename the process that is actually running.
	if a.Getenv("GROK_AGENT") == "1" {
		return "grok", "harness:grok", nil
	}
	if a.ambiguousNativeHarness() {
		return "", "", errnorm.Usage("identity_unresolved", "multiple inherited harness markers are present; pass --as <name> or set ANX_AS")
	}
	// Observed in child tool shells of installed Claude Code 2.1.283 and Codex 0.156.0
	// on 2026-09-27. CLAUDECODE=1 and CODEX_THREAD_ID are actual exported markers.
	if a.Getenv("CLAUDECODE") == "1" {
		return "claude", "harness:claude", nil
	}
	if a.Getenv("CODEX_THREAD_ID") != "" {
		return "codex", "harness:codex", nil
	}
	// Cursor's installed 2026.09.26 shell runtime exports CURSOR_AGENT_COMPLETED_PATH
	// to tool child shells (src/commands/record.ts in its installed bundle).
	if a.Getenv("CURSOR_AGENT_COMPLETED_PATH") != "" {
		return "cursor", "harness:cursor", nil
	}
	// Secondary markers name a harness only when no primary marker above is
	// present: an inherited Hermes or Antigravity marker never renames a
	// Claude/Codex/Cursor child. Two that disagree fail closed.
	if name, ambiguous := a.secondaryHarness(); ambiguous {
		return "", "", errnorm.Usage("identity_unresolved", "multiple inherited harness markers are present; pass --as <name> or set ANX_AS")
	} else if name != "" {
		return name, "harness:" + name, nil
	}
	// Installed OMP 17.4.0 uses generic AGENT=1 for bash children
	// (pi-coding-agent/src/exec/non-interactive-env.ts); it has no exclusive
	// environment marker. Identify its installed omp launcher in parent argv.
	if a.Getenv("AGENT") == "1" && a.hasOMPAncestor != nil && a.hasOMPAncestor() {
		return "omp", "harness:omp", nil
	}
	if name, source, ok := a.configuredIdentity(cfg); ok {
		return name, source, nil
	}
	return "", "", unresolvedIdentityError("cannot resolve agent identity")
}

func (a *App) ambiguousNativeHarness() bool {
	count := 0
	if a.Getenv("CLAUDECODE") == "1" {
		count++
	}
	if a.Getenv("CODEX_THREAD_ID") != "" {
		count++
	}
	if a.Getenv("CURSOR_AGENT_COMPLETED_PATH") != "" {
		count++
	}
	return count > 1
}

// secondaryHarness reads harness markers without an exclusive primary marker:
// Hermes (HERMES_SESSION_ID, HERMES_AGENT=true, AI_AGENT=hermes-agent), the
// Cursor agent CLI (CURSOR_AGENT=1), Antigravity (ANTIGRAVITY_AGENT or an
// AI_AGENT value naming antigravity) and Gemini CLI (GEMINI_CLI=1). T3 Code
// markers (T3CODE_*) name the host app, not the harness running inside it.
func (a *App) secondaryHarness() (string, bool) {
	aiAgent := strings.ToLower(strings.TrimSpace(a.Getenv("AI_AGENT")))
	found := map[string]bool{}
	if strings.TrimSpace(a.Getenv("HERMES_SESSION_ID")) != "" || strings.EqualFold(strings.TrimSpace(a.Getenv("HERMES_AGENT")), "true") || aiAgent == "hermes-agent" {
		found["hermes"] = true
	}
	if a.Getenv("CURSOR_AGENT") == "1" {
		found["cursor"] = true
	}
	if strings.TrimSpace(a.Getenv("ANTIGRAVITY_AGENT")) != "" || strings.HasPrefix(aiAgent, "antigravity") {
		found["antigravity"] = true
	} else if a.Getenv("GEMINI_CLI") == "1" {
		found["gemini"] = true
	}
	if len(found) != 1 {
		return "", len(found) > 1
	}
	for name := range found {
		return name, false
	}
	return "", false
}

func (a *App) nativeHarnessConflicts(provider string) bool {
	return a.Getenv("CLAUDECODE") == "1" && provider != "claude" ||
		a.Getenv("CODEX_THREAD_ID") != "" && provider != "codex" ||
		a.Getenv("CURSOR_AGENT_COMPLETED_PATH") != "" && provider != "cursor"
}

func ompAncestor() bool {
	pid := os.Getppid()
	for i := 0; i < 5 && pid > 1; i++ {
		out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
		if err != nil {
			return false
		}
		fields := strings.Fields(string(out))
		if len(fields) > 0 {
			if filepath.Base(fields[0]) == "omp" {
				return true
			}
			if len(fields) > 1 && strings.Contains(filepath.Base(fields[0]), "bun") && filepath.Base(fields[1]) == "omp" {
				return true
			}
		}
		parent, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "ppid=").Output()
		if err != nil {
			return false
		}
		next, err := strconv.Atoi(strings.TrimSpace(string(parent)))
		if err != nil || next == pid {
			return false
		}
		pid = next
	}
	return false
}

func (a *App) resolvedHost(cfg config.Resolved) (hostidentity.Host, error) {
	configDir, err := a.configDir(cfg)
	if err != nil {
		return hostidentity.Host{}, err
	}
	baseURL := cfg.BaseURL
	if cfg.Sources["base_url"] == "default" {
		baseURL = ""
	}
	host, ok, err := hostidentity.LoadAt(configDir, baseURL)
	if err != nil {
		return hostidentity.Host{}, err
	}
	if !ok {
		return hostidentity.Host{}, errnorm.Local("host_not_enrolled", "host is not enrolled; run anx host enroll")
	}
	return host, nil
}

func (a *App) configDir(cfg config.Resolved) (string, error) {
	if cfg.ConfigDir != "" {
		return cfg.ConfigDir, nil
	}
	if strings.TrimSpace(a.Getenv("HOME")) == "" {
		return "", errnorm.Local("config_dir_required", "set --config-dir <absolute-path> or ANX_CONFIG_DIR when HOME is unset")
	}
	home, err := a.UserHomeDir()
	if err != nil {
		return "", err
	}
	if home == "" {
		return "", errnorm.Local("config_dir_required", "set --config-dir <absolute-path> or ANX_CONFIG_DIR")
	}
	return filepath.Join(home, ".config", "anx"), nil
}

// A preview can authenticate and read current state without persisting caches.
type skipReadCacheWritesKey struct{}

func skipReadCacheWrites(ctx context.Context) bool {
	return ctx.Value(skipReadCacheWritesKey{}) == true
}

func (a *App) resolveHostAgent(ctx context.Context, cfg config.Resolved) (config.Resolved, error) {
	if cfg.AccessToken != "" && cfg.As == "" {
		return cfg, nil
	} // Human test and explicit bearer context.
	name, source, err := a.identityName(cfg)
	if err != nil {
		return cfg, a.withKnownHostNames(cfg, err)
	}
	host, err := a.resolvedHost(cfg)
	if err != nil {
		return cfg, err
	}
	if cfg.Sources["base_url"] == "default" {
		cfg.BaseURL = host.BaseURL
	}
	key, err := hostidentity.Key(host)
	if err != nil {
		return cfg, errnorm.Wrap(errnorm.KindLocal, "key_load_failed", "host key unavailable or unsafe", err)
	}
	dir := filepath.Dir(host.PrivateKeyPath)
	cacheWrites := !skipReadCacheWrites(ctx)
	if cacheWrites {
		unlock, err := lockHostTokenCache(ctx, filepath.Join(dir, "token-"+name+".lock"))
		if err != nil {
			return cfg, err
		}
		defer unlock()
	}
	cachePath := filepath.Join(dir, "token-"+name+".json")
	var cached tokenCache
	if raw, readErr := os.ReadFile(cachePath); readErr == nil {
		if st, statErr := os.Stat(cachePath); statErr == nil && st.Mode().Perm()&0077 == 0 {
			_ = json.Unmarshal(raw, &cached)
		}
	}
	if cached.Token == "" || cached.ExpiresAt.Sub(a.clockNow()) < 30*time.Second {
		client, err := httpclient.New(cfg)
		if err != nil {
			return cfg, err
		}
		resp, err := client.HostAssertion(ctx, func() []byte {
			signed := time.Now().UTC().Format(time.RFC3339Nano)
			msg := "anx-host-agent-token|" + host.ID + "|" + host.KeyID + "|" + name + "|" + signed
			bodyMap := map[string]any{"grant_type": "host_assertion", "host_id": host.ID, "key_id": host.KeyID, "agent_name": name, "signed_at": signed, "signature": base64.StdEncoding.EncodeToString(ed25519.Sign(key, []byte(msg)))}
			// An explicit name on an ordinary command is a typo guard once this
			// host already has a persona. auth whoami and host token set
			// CreatePersona so they register the name. The first name (no
			// token cache yet) registers on any command.
			if explicitIdentitySource(source) && !cfg.CreatePersona && len(a.knownHostPersonaNames(cfg)) > 0 {
				bodyMap["create"] = false
			}
			body, _ := json.Marshal(bodyMap)
			return body
		})
		if err != nil {
			return cfg, errnorm.Wrap(errnorm.KindNetwork, "request_failed", "host assertion failed", err)
		}
		if resp.StatusCode >= 400 {
			failure := errnorm.FromHTTPFailure(resp.StatusCode, resp.Body)
			if failure.Code == "agent_archived" {
				return cfg, a.archivedNameError(cfg, name, failure)
			}
			return cfg, failure
		}
		var grant struct {
			Agent  map[string]any `json:"agent"`
			Tokens struct {
				AccessToken string `json:"access_token"`
				ExpiresIn   int    `json:"expires_in"`
			} `json:"tokens"`
			Registered   bool     `json:"registered"`
			SimilarNames []string `json:"similar_names"`
		}
		if err := json.Unmarshal(resp.Body, &grant); err != nil {
			return cfg, err
		}
		if grant.Registered {
			a.notePersonaReuse(name, grant.SimilarNames)
		}
		if grant.Tokens.AccessToken == "" || grant.Tokens.ExpiresIn < 1 {
			return cfg, fmt.Errorf("invalid host token response")
		}
		cached = tokenCache{Token: grant.Tokens.AccessToken, ExpiresAt: a.clockNow().Add(time.Duration(grant.Tokens.ExpiresIn) * time.Second), Agent: grant.Agent}
		if cacheWrites {
			if err := saveHostTokenCache(cachePath, cached); err != nil {
				return cfg, err
			}
		}
	}
	cfg.AccessToken = cached.Token
	cfg.AccessTokenExpiresAt = cached.ExpiresAt.Format(time.RFC3339Nano)
	cfg.Agent = name
	cfg.As = name
	cfg.IdentitySource = source
	cfg.HostID = host.ID
	cfg.HostKeyID = host.KeyID
	cfg.HostKeyPath = host.PrivateKeyPath
	cfg.AgentID = anyString(cached.Agent["id"])
	cfg.ActorID = anyString(cached.Agent["actor_id"])
	cfg.Username = anyString(cached.Agent["handle"])
	if cfg.Username == "" {
		cfg.Username = anyString(cached.Agent["username"])
	}
	if runID := strings.TrimSpace(a.Getenv("AGENTCTL_EXECUTION_ID")); runID != "" && a.Getenv("AGENTCTL_ADAPTER") != "" {
		cfg.RunID = "agentctl/" + runID
	}
	return cfg, nil
}

func lockHostTokenCache(ctx context.Context, path string) (func(), error) {
	lock, err := filelock.OpenNoFollow(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = filelock.TryLock(lock)
		if err == nil {
			return func() {
				filelock.Unlock(lock)
				lock.Close()
			}, nil
		}
		if !filelock.Contended(err) {
			lock.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			lock.Close()
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func saveHostTokenCache(path string, cached tokenCache) error {
	raw, err := json.Marshal(cached)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".token-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(raw)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func (a *App) runHostWhoAmI(ctx context.Context, cfg config.Resolved) (*commandResult, error) {
	// whoami is the identity and registration command. An explicit --as or
	// ANX_AS name is established here, including the first persona after
	// enroll. host token does the same when it mints a bearer. Ordinary
	// commands still refuse a name this host has not used unless
	// --create-persona is set.
	cfg.CreatePersona = true
	auth, err := a.resolveHostAgent(ctx, cfg)
	if err != nil {
		return nil, err
	}
	result, err := a.invokeRawJSON(ctx, auth, "auth whoami", "GET", "/agents/me", nil)
	if err != nil {
		return nil, err
	}
	body := commandResultBody(result)
	return &commandResult{Data: map[string]any{"host": map[string]any{"id": auth.HostID}, "agent": body["agent"], "resolution": auth.IdentitySource, "workspace": a.orientWorkspace(auth)}}, nil
}
