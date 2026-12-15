package app

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/workspaceconfig"
)

// Only workspace-independent commands may run while selection is ambiguous.
// In particular, config show and doctor must expose selection failures.
func workspaceIndependentCommand(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "help", "version", "update", "install", "skills", "integrations", "git", "sync", "hook", "concepts", "primitives":
		return true
	case "config":
		return len(args) > 1 && args[1] != "show"
	case "host":
		return len(args) > 1 && args[1] == "discover"
	case "debug":
		if len(args) < 2 || args[1] != "meta" {
			return false
		}
		if len(args) == 2 {
			return true
		} // Metadata group help.
		switch metaSubcommandSpec.normalize(args[2]) {
		case "commands", "command", "concepts", "concept", "docs", "doc", "skill":
			return true
		}
		return false
	case "import":
		return isConfigLenientImportCommand(args[1:])
	case "bridge":
		return len(args) > 1 && args[1] != "add" && args[1] != "remove"
	}
	return isWorkCommandGroup(strings.Join(args, " "))
}

func (a *App) workspaceHome() string {
	home, _ := a.UserHomeDir()
	return home
}

func (a *App) workspaceCWD() (string, error) {
	if a.Getwd != nil {
		return a.Getwd()
	}
	return os.Getwd()
}

func (a *App) workspaceCatalog(cfg config.Resolved) (workspaceconfig.Catalog, string, error) {
	dir, err := a.configDir(cfg)
	// UserHomeDir is injectable and also permits offline orientation when HOME
	// isn't exported. Host authentication still requires an explicit config dir.
	if err != nil && cfg.ConfigDir == "" {
		if home := a.workspaceHome(); home != "" {
			dir = filepath.Join(home, ".config", "anx")
			err = nil
		}
	}
	if err != nil {
		return workspaceconfig.Catalog{}, "", err
	}
	catalog, err := workspaceconfig.Load(dir)
	return catalog, dir, err
}

// workspaceForges resolves the forge hosts registered for the workspace the
// command targets. A broken local config degrades to the built-in github.com
// registry rather than blocking authoring; ask linting stays offline.
func (a *App) workspaceForges(cfg config.Resolved) []workspaceconfig.Forge {
	catalog, _, err := a.workspaceCatalog(cfg)
	if err != nil {
		return nil
	}
	return catalog.File.ForgesFor(cfg.BaseURL)
}

func (a *App) resolveWorkspace(cfg config.Resolved, alias *string) (config.Resolved, error) {
	source := "flag:--workspace"
	if alias == nil && cfg.Sources["base_url"] != "flag:--base-url" {
		if envAlias := strings.TrimSpace(a.Getenv("ANX_WORKSPACE")); envAlias != "" {
			alias = &envAlias
			source = "env:ANX_WORKSPACE"
		}
	}
	if alias == nil && cfg.Sources["base_url"] != "default" {
		return cfg, nil
	}
	catalog, _, err := a.workspaceCatalog(cfg)
	if err != nil {
		return cfg, errnorm.Wrap(errnorm.KindLocal, "workspace_config_invalid", "cannot read workspace config: "+err.Error(), err)
	}
	if alias != nil {
		base, ok := catalog.File.Aliases[*alias]
		if !ok {
			return cfg, errnorm.Usage("workspace_unknown", "unknown workspace alias "+*alias+"; run anx config workspaces")
		}
		cfg.BaseURL = base
		cfg.Sources["base_url"] = source
		cfg.Sources["workspace_alias"] = *alias
		return cfg, nil
	}
	cwd, err := a.workspaceCWD()
	if err != nil {
		return cfg, err
	}
	base, source, err := catalog.Resolve(cwd, a.workspaceHome())
	if err != nil {
		var ambiguous *workspaceconfig.AmbiguousError
		if errors.As(err, &ambiguous) {
			cfg.BaseURL = ""
			cfg.Sources["base_url"] = "unresolved:ambiguous"
			message := err.Error()
			details := map[string]any{"workspaces": ambiguous.Workspaces}
			if cfg.ConfigDir != "" {
				details["config_dir"] = cfg.ConfigDir
				quoted := "'" + strings.ReplaceAll(cfg.ConfigDir, "'", "'\\''") + "'"
				message = strings.ReplaceAll(message, "anx config", "anx --config-dir "+quoted+" config")
			}
			return cfg, errnorm.WithDetails(errnorm.Usage("workspace_ambiguous", message), details)
		}
		return cfg, errnorm.Wrap(errnorm.KindLocal, "workspace_config_invalid", "cannot resolve workspace: "+err.Error(), err)
	}
	if base != "" {
		cfg.BaseURL = base
	}
	cfg.Sources["base_url"] = source
	selected := ""
	if source == "config:default" {
		selected = catalog.File.Default
	}
	if rule, ok := strings.CutPrefix(source, "config:directory-rule:"); ok {
		selected = catalog.File.Rules[rule]
	}
	if _, ok := catalog.File.Aliases[selected]; ok {
		cfg.Sources["workspace_alias"] = selected
	}
	return cfg, nil
}

// Select before resolving host identity. Only the enrolled base is used for
// transport, never the URL supplied by a caller.
func (a *App) resolveCommandWorkspace(cfg config.Resolved, alias *string, args []string) (config.Resolved, error) {
	if alias != nil || cfg.Sources["base_url"] == "flag:--base-url" || len(args) < 2 {
		return a.resolveWorkspace(cfg, alias)
	}
	var loc resourceLocator
	var err error
	switch args[0] {
	case "read":
		if len(args) != 2 {
			return cfg, errnorm.Usage("invalid_args", "pass one ANX URL or typed ref to anx read")
		}
		loc, err = ParseANXLink(args[1])
	case "thread":
		loc, err = parseInboxThreadShowArgs(args[1:])
	case "reply":
		// Parse the target, never a URL in the message or a flag value.
		loc, _, _, _, err = parseInboxReplyArgs(args[1:])
	}
	if err != nil {
		return cfg, err
	}
	if loc.WorkspaceSlug == "" {
		return a.resolveWorkspace(cfg, alias)
	}
	catalog, _, err := a.workspaceCatalog(cfg)
	if err != nil {
		return cfg, errnorm.Wrap(errnorm.KindLocal, "workspace_config_invalid", "cannot read workspace config: "+err.Error(), err)
	}
	for _, ws := range catalog.Workspaces {
		if !ws.Enrolled {
			continue
		}
		base, err := url.Parse(ws.BaseURL)
		if err != nil || !strings.EqualFold(base.Scheme+"://"+base.Host, loc.Origin) {
			continue
		}
		segs := normalizedPathSegments(base.Path)
		wsMatch := len(segs) >= 3 && segs[len(segs)-3] == "ws" && segs[len(segs)-2] == loc.OrgSlug && segs[len(segs)-1] == loc.WorkspaceSlug
		oMatch := len(segs) >= 4 && segs[len(segs)-4] == "o" && segs[len(segs)-3] == loc.OrgSlug && segs[len(segs)-2] == "w" && segs[len(segs)-1] == loc.WorkspaceSlug
		if !wsMatch && !oMatch {
			continue
		}
		// An ambient bearer for another base must not follow the pasted link.
		if strings.TrimRight(cfg.BaseURL, "/") != strings.TrimRight(ws.BaseURL, "/") {
			cfg.AccessToken = ""
		}
		cfg.BaseURL = ws.BaseURL
		cfg.Sources["base_url"] = "url:workspace"
		cfg.Sources["workspace_alias"] = ws.Alias
		return cfg, nil
	}
	return cfg, errnorm.Usage("workspace_not_enrolled", fmt.Sprintf("no enrolled workspace for %s/%s at %s; run anx config workspaces or anx host enroll", loc.OrgSlug, loc.WorkspaceSlug, loc.Origin))
}
