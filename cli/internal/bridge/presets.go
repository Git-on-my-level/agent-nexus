package bridge

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AdapterPreset is a verified, non-interactive wake runtime for a known
// agent CLI. The wake prompt is written to stdin; no argument is ever built
// from prompt text, so presets never interpolate through a shell.
type AdapterPreset struct {
	Name string
	// Executables are tried in order; the first found on PATH wins.
	Executables []string
	// Args follow the resolved executable.
	Args []string
}

var adapterPresets = map[string]AdapterPreset{
	"claude": {Name: "claude", Executables: []string{"claude"}, Args: []string{"-p"}},
	"codex":  {Name: "codex", Executables: []string{"codex"}, Args: []string{"exec", "--skip-git-repo-check", "-"}},
	"hermes": {Name: "hermes", Executables: []string{"hermes"}, Args: []string{"chat", "--query-file", "-", "--oneshot"}},
	"cursor": {Name: "cursor", Executables: []string{"cursor-agent", "agent"}, Args: []string{"-p"}},
	"omp":    {Name: "omp", Executables: []string{"omp"}, Args: []string{"-p"}},
}

// AdapterPresetNames lists the built-in adapters in stable order.
func AdapterPresetNames() []string {
	names := make([]string, 0, len(adapterPresets))
	for name := range adapterPresets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// LookupAdapterPreset returns a built-in preset by name.
func LookupAdapterPreset(name string) (AdapterPreset, bool) {
	p, ok := adapterPresets[strings.ToLower(strings.TrimSpace(name))]
	return p, ok
}

// PresetRuntime resolves a preset into an exact runtime: an absolute
// executable found through lookPath, the preset argv and an existing absolute
// working directory. It fails closed on an unknown adapter, a missing binary
// or a bad directory.
func PresetRuntime(name, cwd, agentctl string, lookPath func(string) (string, error)) (Runtime, error) {
	preset, ok := LookupAdapterPreset(name)
	if !ok {
		return Runtime{}, fmt.Errorf("unknown adapter %q (use %s)", name, strings.Join(AdapterPresetNames(), ", "))
	}
	var bin string
	for _, candidate := range preset.Executables {
		if path, err := lookPath(candidate); err == nil {
			bin = path
			break
		}
	}
	if bin == "" {
		return Runtime{}, fmt.Errorf("adapter %s executable not found on PATH (%s)", preset.Name, strings.Join(preset.Executables, " or "))
	}
	if !filepath.IsAbs(bin) {
		abs, err := filepath.Abs(bin)
		if err != nil {
			return Runtime{}, fmt.Errorf("adapter %s executable path: %w", preset.Name, err)
		}
		bin = abs
	}
	if !filepath.IsAbs(cwd) {
		return Runtime{}, fmt.Errorf("runtime working directory must be absolute: %q", cwd)
	}
	cwd = filepath.Clean(cwd)
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		return Runtime{}, fmt.Errorf("runtime working directory unavailable: %q", cwd)
	}
	r := Runtime{Argv: append([]string{bin}, preset.Args...), CWD: cwd, Adapter: preset.Name}
	if agentctl = strings.TrimSpace(agentctl); agentctl != "" {
		resolved, err := lookPath(agentctl)
		if err != nil {
			return Runtime{}, fmt.Errorf("configured agentctl unavailable: %w", err)
		}
		if !filepath.IsAbs(resolved) {
			abs, err := filepath.Abs(resolved)
			if err != nil {
				return Runtime{}, fmt.Errorf("configured agentctl path: %w", err)
			}
			resolved = abs
		}
		r.Agentctl = resolved
	}
	return r, nil
}
