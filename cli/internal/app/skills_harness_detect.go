package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func detectSkillHarnesses(home string, getenv func(string) string, lookPath func(string) (string, error)) []skillHarnessTarget {
	if getenv == nil {
		getenv = os.Getenv
	}
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	hasPath := func(rel string) bool {
		_, err := os.Stat(filepath.Join(home, filepath.FromSlash(rel)))
		return err == nil
	}
	hasExecutable := func(names ...string) bool {
		for _, name := range names {
			if _, err := lookPath(name); err == nil {
				return true
			}
		}
		return false
	}
	targets := []skillHarnessTarget{}
	agentsRoot := hasPath(".agents") || hasPath(".codex") || hasExecutable("codex", "omp")
	if agentsRoot {
		harnesses := []string{}
		if hasPath(".agents") || hasExecutable("codex") {
			harnesses = append(harnesses, "codex")
		}
		if hasPath(".agents") || hasExecutable("omp") {
			harnesses = append(harnesses, "omp")
		}
		if len(harnesses) == 0 {
			harnesses = append(harnesses, "codex")
		}
		targets = append(targets, skillHarnessTarget{Harnesses: harnesses, Root: filepath.Join(home, ".agents", "skills")})
	}
	for _, spec := range []struct {
		name string
		dir  string
		bin  []string
	}{{"claude", ".claude", []string{"claude"}}, {"cursor", ".cursor", []string{"cursor-agent"}}, {"hermes", ".hermes", []string{"hermes"}}, {"gemini", ".gemini", []string{"gemini"}}, {"pi", ".pi", []string{"pi"}}, {"continue", ".continue", []string{"cn"}}} {
		if hasPath(spec.dir) || hasExecutable(spec.bin...) {
			root := filepath.Join(home, spec.dir, "skills")
			if spec.name == "pi" {
				root = filepath.Join(home, ".pi", "agent", "skills")
			}
			targets = append(targets, skillHarnessTarget{Harnesses: []string{spec.name}, Root: root})
		}
	}
	// Antigravity reads skills from ~/.gemini/config/skills; sync it beside
	// ~/.gemini/skills only where that root already exists.
	if info, err := os.Stat(filepath.Join(home, ".gemini", "config", "skills")); err == nil && info.IsDir() {
		targets = append(targets, skillHarnessTarget{Harnesses: []string{"antigravity"}, Root: filepath.Join(home, ".gemini", "config", "skills")})
	}
	configHome := strings.TrimSpace(getenv("XDG_CONFIG_HOME"))
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	opencodeRoot := filepath.Join(configHome, "opencode", "skills")
	if _, err := os.Stat(filepath.Dir(opencodeRoot)); err == nil || hasExecutable("opencode") {
		targets = append(targets, skillHarnessTarget{Harnesses: []string{"opencode"}, Root: opencodeRoot})
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Harnesses[0] < targets[j].Harnesses[0] })
	return targets
}
