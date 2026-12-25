// Global flags are accepted before or after the command.

package app

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

func parseGlobalFlags(args []string) (config.Overrides, []string, bool, error) {
	fs := newSilentFlagSet("anx")
	var (
		jsonFlag          trackedBool
		textFlag          trackedBool
		outputFlag        trackedString
		baseURLFlag       trackedString
		workspaceFlag     trackedString
		asFlag            trackedString
		configDirFlag     trackedString
		noColorFlag       trackedBool
		verboseFlag       trackedBool
		headersFlag       trackedBool
		timeoutFlag       trackedDuration
		versionFlag       trackedBool
		createPersonaFlag trackedBool
	)
	fs.Var(&jsonFlag, "json", "Emit compact JSON (the default)")
	fs.Var(&textFlag, "text", "Emit a compact text view")
	fs.Var(&outputFlag, "output", "json or text")
	fs.Var(&baseURLFlag, "base-url", "Core base URL")
	fs.Var(&workspaceFlag, "workspace", "Workspace alias (see anx config workspaces)")
	fs.Var(&asFlag, "as", "Derived agent name")
	fs.Var(&configDirFlag, "config-dir", "Absolute ANX config directory")
	fs.Var(&noColorFlag, "no-color", "Disable colorized output")
	fs.Var(&verboseFlag, "verbose", "Show full rows in lists and full details in errors")
	fs.Var(&headersFlag, "headers", "Include response status and headers in --text output")
	fs.Var(&timeoutFlag, "timeout", "Total HTTP exchange budget including retries (default 120s; default read attempt 40s, at least 30s; connect/TLS at most 10s each)")
	fs.Var(&versionFlag, "version", "Print CLI/runtime version details")
	fs.Var(&createPersonaFlag, "create-persona", "Register an explicit --as or ANX_AS name that is not yet a persona")

	var helpRequested bool
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			helpRequested = true
		} else {
			mode := outputMode{}
			mode.scan(args, make([]bool, len(args)))
			return config.Overrides{JSON: mode.resolve()}, nil, false, errnorm.Usage("invalid_flags", err.Error())
		}
	}
	overrides := config.Overrides{}
	mode := outputMode{}
	if jsonFlag.set {
		mode.json = &jsonFlag.value
	}
	mode.text = textFlag.value
	if outputFlag.set && !mode.setOutput(outputFlag.value) {
		return overrides, nil, false, errnorm.Usage("invalid_flags", fmt.Sprintf("invalid value %q for --output; use json or text", outputFlag.value))
	}
	overrides.JSON = mode.resolve()
	if baseURLFlag.set {
		overrides.BaseURL = &baseURLFlag.value
	}
	if workspaceFlag.set {
		overrides.Workspace = &workspaceFlag.value
	}
	if asFlag.set {
		overrides.As = &asFlag.value
	}
	if configDirFlag.set {
		overrides.ConfigDir = &configDirFlag.value
	}
	if noColorFlag.set {
		overrides.NoColor = &noColorFlag.value
	}
	if verboseFlag.set {
		overrides.Verbose = &verboseFlag.value
	}
	if headersFlag.set {
		overrides.Headers = &headersFlag.value
	}
	if timeoutFlag.set {
		overrides.Timeout = &timeoutFlag.value
	}
	if createPersonaFlag.set {
		overrides.CreatePersona = &createPersonaFlag.value
	}
	protectedValues := globalScanValueTokens(fs.Args())
	mode.scan(fs.Args(), protectedValues)
	overrides.JSON = mode.resolve()
	remaining, err := normalizeTrailingGlobalFlags(fs.Args(), &overrides, protectedValues)
	if err != nil {
		return overrides, nil, false, err
	}
	if versionFlag.set && versionFlag.value && len(remaining) == 0 {
		remaining = []string{"version"}
	}
	if overrides.BaseURL != nil && overrides.Workspace != nil {
		return overrides, nil, false, errnorm.Usage("invalid_flags", "use either --base-url or --workspace")
	}
	if overrides.Workspace != nil && *overrides.Workspace == "" {
		return overrides, nil, false, errnorm.Usage("invalid_flags", "--workspace requires a non-empty alias")
	}
	return overrides, remaining, helpRequested, nil
}

// A separate token after a value-taking local flag belongs to that flag even
// when it looks like a global option. Use the same command arity as preflight,
// including parser-derived runtime flags, rather than guessing from its text.
func globalScanValueTokens(args []string) []bool {
	protected := make([]bool, len(args))
	specs := preflightFlagSpecs()
	var local map[string]preflightFlagSpec
	path := []string{}
	for i := 0; i < len(args); i++ {
		token := args[i]
		if token == "--" {
			break
		}
		if !strings.HasPrefix(token, "-") {
			if len(path) < 3 {
				path = append(path, token)
				if flags, ok := specs[strings.Join(path, " ")]; ok {
					local = flags
				}
			}
			continue
		}
		name, _, inline := strings.Cut(strings.TrimLeft(token, "-"), "=")
		if inline {
			continue
		}
		takesValue := false
		if flag, ok := local[name]; ok {
			takesValue = flag.kind != preflightFlagBool
		} else {
			switch name {
			case "base-url", "workspace", "as", "config-dir", "timeout":
				takesValue = true
			}
		}
		if takesValue && i+1 < len(args) {
			i++
			protected[i] = true
		}
	}
	return protected
}

// outputMode collects the output flags of one invocation. JSON is the default,
// so --json is a no-op next to it and an explicit text request wins over both.
type outputMode struct {
	json *bool
	text bool
}

func (m *outputMode) setOutput(value string) bool {
	switch strings.TrimSpace(value) {
	case "json":
		enabled := true
		m.json = &enabled
	case "text":
		m.text = true
	default:
		return false
	}
	return true
}

func (m *outputMode) resolve() *bool {
	if m.text {
		disabled := false
		return &disabled
	}
	return m.json
}

// scan reads output flags after the command before other trailing flags are
// validated, so their errors already use the requested format.
func (m *outputMode) scan(args []string, protectedValues []bool) {
	for i, token := range args {
		if protectedValues[i] {
			continue
		}
		if strings.TrimSpace(token) == "--" {
			break
		}
		name, value, hasValue, isFlag := parseLongOptionToken(token)
		if !isFlag {
			continue
		}
		enabled := true
		if hasValue && name != "output" {
			parsed, err := strconvParseBool(value)
			if err != nil {
				continue
			}
			enabled = parsed
		}
		switch name {
		case "json":
			m.json = &enabled
		case "text":
			m.text = enabled
		case "output":
			if !hasValue && i+1 < len(args) {
				value = args[i+1]
			}
			m.setOutput(value)
		}
	}
}

func parseLongOptionToken(token string) (name string, value string, hasValue bool, isFlag bool) {
	token = strings.TrimSpace(token)
	if token == "" || token == "-" || token == "--" {
		return "", "", false, false
	}
	if strings.HasPrefix(token, "--") {
		token = token[2:]
	} else if strings.HasPrefix(token, "-") {
		token = token[1:]
	} else {
		return "", "", false, false
	}
	if token == "" {
		return "", "", false, false
	}
	if idx := strings.IndexRune(token, '='); idx >= 0 {
		return strings.TrimSpace(token[:idx]), token[idx+1:], true, true
	}
	return strings.TrimSpace(token), "", false, true
}
