package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/httpclient"
	"agent-nexus-cli/internal/output"
	"agent-nexus-cli/runcontext"

	"golang.org/x/term"
)

type App struct {
	runParent                      *runcontext.Resolver
	Stdin                          io.Reader
	Stdout                         io.Writer
	Stderr                         io.Writer
	Getenv                         func(string) string
	UserHomeDir                    func() (string, error)
	Getwd                          func() (string, error)
	ReadFile                       func(string) ([]byte, error)
	StdinIsTTY                     func() bool
	StdoutIsTTY                    func() bool
	hasOMPAncestor                 func() bool
	now                            func() time.Time
	runtimeIdentity                func() (*runtimeIdentityReport, error)
	startUpdateWorker              func(executable, configDir string) error
	startServerUpdateWorker        func(executable, configDir, baseURL string) error
	startSkillsRefresh             func(executable, configDir, home string) error
	skillLookPath                  func(string) (string, error)
	runScheduledMaintenanceInTests bool
	hookBudget                     time.Duration // zero means defaultHookBudget
	stdinConsumed                  bool
	outputStarted                  bool
	writes                         writeTracker
	webURL                         *webURLLookup
	identityWarnings               []output.Warning // from host identity resolution; see persona_names.go
	attributionWarnings            []output.Warning // writes resent without run attribution; see httpclient/attribution.go
	argv                           []string         // this invocation, for naming the help topic in error next steps
	verboseErrors                  bool             // --verbose: errors keep details and are not cut to one short line
}

func (a *App) clockNow() time.Time {
	if a != nil && a.now != nil {
		return a.now()
	}
	return time.Now()
}

// isTrailingHelpOnlyInvocation is true when the user only wants subcommand help:
// a command prefix with no non-help flags, followed by one or more help tokens
// (for example: inbox respond --help). Help must work before host enrollment.
func isTrailingHelpOnlyInvocation(remaining []string) bool {
	if len(remaining) == 0 {
		return false
	}
	end := len(remaining)
	for end > 0 && isHelpToken(remaining[end-1]) {
		end--
	}
	if end == len(remaining) {
		return false
	}
	for _, tok := range remaining[:end] {
		if strings.HasPrefix(tok, "-") && !isHelpToken(tok) {
			return false
		}
	}
	return end > 0
}

func New() *App {
	app := &App{
		Stdin:                   os.Stdin,
		Stdout:                  os.Stdout,
		Stderr:                  os.Stderr,
		Getenv:                  os.Getenv,
		UserHomeDir:             os.UserHomeDir,
		Getwd:                   os.Getwd,
		ReadFile:                os.ReadFile,
		hasOMPAncestor:          ompAncestor,
		startSkillsRefresh:      startDetachedSkillsRefresh,
		startUpdateWorker:       startDetachedUpdateWorker,
		startServerUpdateWorker: startDetachedServerUpdateWorker,
		skillLookPath:           exec.LookPath,
	}
	app.StdinIsTTY = func() bool {
		stream := app.Stdin
		return isTTYStream(stream)
	}
	app.StdoutIsTTY = func() bool {
		stream := app.Stdout
		return isTTYStream(stream)
	}
	app.runtimeIdentity = func() (*runtimeIdentityReport, error) { return loadRuntimeIdentity(app.Getenv) }
	return app
}

func isTTYStream(stream any) bool {
	file, ok := stream.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(file.Fd()))
}

// writeOutput writes s to w, logging a warning to stderr if the write fails.
// To avoid infinite recursion the warning is suppressed when w is already
// a.Stderr (or os.Stderr).
func (a *App) writeOutput(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil && w != a.Stderr && w != os.Stderr {
		fmt.Fprintf(os.Stderr, "warning: output write failed: %v\n", err)
	}
}

func (a *App) writeUpdateFollowUpWarnings(warnings []output.Warning) {
	if a == nil || a.Stderr == nil {
		return
	}
	for _, warning := range warnings {
		a.writeOutput(a.Stderr, fmt.Sprintf("warning code=%s message=%q\n", warning.Code, warning.Message))
	}
}

func (a *App) Run(args []string) int {
	overrides, remaining, helpRequested, parseErr := parseGlobalFlags(args)
	a.argv = args
	a.verboseErrors = a.verboseErrors || overrides.Verbose != nil && *overrides.Verbose
	if len(remaining) > 0 && remaining[0] == "hook" && !isTrailingHelpOnlyInvocation(remaining) && !helpRequested {
		return a.runAgentHook(overrides, remaining[1:])
	}
	if len(remaining) >= 2 && remaining[0] == "integrations" && remaining[1] == "run" && !isTrailingHelpOnlyInvocation(remaining) {
		return a.runIntegrationHook(overrides, remaining[2:])
	}
	jsonMode := a.jsonOutput(overrides)
	if parseErr != nil {
		return a.renderError(resolveMachineCommandIdentity("root"), jsonMode, parseErr)
	}

	// Help is rendered locally and immediately. No command exempted as help can
	// later enter a network-capable command handler. It is plain text unless
	// --json was passed explicitly.
	jsonRequested := overrides.JSON != nil && *overrides.JSON
	if helpRequested || len(remaining) == 0 {
		return a.renderHelp(remaining, jsonRequested, jsonMode)
	}
	if remaining[0] == "help" {
		return a.renderHelp(remaining[1:], jsonRequested, jsonMode)
	}
	// `<command> --help --all` prints the complete reference for the command.
	helpArgs, fullHelp := remaining, []string{}
	if last := len(remaining) - 1; last > 0 && remaining[last] == "--all" && isHelpToken(remaining[last-1]) {
		helpArgs, fullHelp = remaining[:last], []string{"--all"}
	}
	if topic, help := commandHelpTopic(helpArgs); help {
		return a.renderHelp(append(strings.Fields(topic), fullHelp...), jsonRequested, jsonMode)
	}
	if len(remaining) == 1 && !jsonRequested && (remaining[0] == "import" || remaining[0] == "concepts") {
		return a.renderHelp(remaining, false, jsonMode) // Offline guides.
	}
	remaining, listing, listErr := applyListBounds(remaining)
	if listErr != nil {
		return a.renderError(resolveMachineCommandIdentity("root"), jsonMode, listErr)
	}

	cmdPeek := remaining[0]
	subPeek := ""
	if len(remaining) > 1 {
		subPeek = remaining[1]
	}
	legacyBridge := cmdPeek == "bridge" && subPeek == "run" && (overrides.As != nil || strings.TrimSpace(a.Getenv("ANX_AS")) != "" || len(remaining) > 2)
	configLenient := cmdPeek == "version" || cmdPeek == "debug" && subPeek == "meta" && workspaceIndependentCommand(remaining) || cmdPeek == "host" && subPeek == "discover" || cmdPeek == "update" || cmdPeek == "bridge" && !legacyBridge && workspaceIndependentCommand(remaining) || cmdPeek == "install" || cmdPeek == "skills" || cmdPeek == "concepts" || cmdPeek == "primitives" ||
		(cmdPeek == "report" && subPeek != "publish" && subPeek != "render") ||
		(cmdPeek == "import" && isConfigLenientImportCommand(remaining[1:])) ||
		isWorkCommandGroup(strings.Join(remaining, " "))

	preflightCommandName, usageErr := preflightConfigIndependentUsage(remaining)
	if usageErr != nil {
		return a.renderError(resolveMachineCommandIdentity(preflightCommandName), jsonMode, usageErr)
	}

	resolved, err := config.Resolve(overrides, config.Environment{
		Getenv:      a.Getenv,
		UserHomeDir: a.UserHomeDir,
	})
	if err != nil {
		if configLenient {
			resolved = config.Defaults(overrides)
		} else {
			details := map[string]any{"cause": err.Error()}
			wrapped := errnorm.WithDetails(errnorm.Wrap(errnorm.KindLocal, "config_resolution_failed", "failed to resolve cli config", err), details)
			configErrorCommand := strings.TrimSpace(preflightCommandName)
			if configErrorCommand == "" {
				configErrorCommand = "root"
			}
			return a.renderError(resolveMachineCommandIdentity(configErrorCommand), jsonMode, wrapped)
		}
	}
	if (cmdPeek == "integrations" || cmdPeek == "git" || cmdPeek == "sync") && overrides.Workspace != nil {
		resolved.Sources["integration_workspace"] = *overrides.Workspace
		resolved.Sources["sync_workspace"] = *overrides.Workspace
	}
	// bridge reconcile is workspace-independent; it filters the host registry
	// by the explicit selectors only, never by an inferred default.
	if cmdPeek == "bridge" && subPeek == "reconcile" {
		if overrides.Workspace != nil {
			resolved.Sources["bridge_workspace"] = *overrides.Workspace
		}
		if overrides.As != nil {
			resolved.Sources["bridge_as"] = *overrides.As
		}
	}
	if !workspaceIndependentCommand(remaining) || legacyBridge || cmdPeek == "config" && subPeek == "workspaces" && overrides.Workspace != nil {
		resolved, err = a.resolveCommandWorkspace(resolved, overrides.Workspace, remaining)
		if err != nil {
			return a.renderError(resolveMachineCommandIdentity(preflightCommandName), resolved.JSON, err)
		}
	}
	if resolved.AccessToken == "" && len(remaining) > 0 && needsAgentIdentity(remaining) {
		if _, _, nameErr := a.identityName(resolved); nameErr == nil {
			if _, hostErr := a.resolvedHost(resolved); hostErr == nil {
				resolved, err = a.resolveHostAgent(context.Background(), resolved)
				if err != nil {
					return a.renderError(resolveMachineCommandIdentity(preflightCommandName), resolved.JSON, err)
				}
			}
		}
	}

	normalizedArgs, actorErr := normalizeActorArgs(remaining, resolved)
	if actorErr != nil {
		return a.renderError(resolveMachineCommandIdentity(preflightCommandName), resolved.JSON, actorErr)
	}
	skipped := &attributionSkips{}
	commandName, result, runErr := a.runCommand(httpclient.WithRunAttributionObserver(context.Background(), skipped.observe), normalizedArgs, resolved)
	a.attributionWarnings = skipped.warnings()
	identity := resolveMachineCommandIdentity(commandName)
	if runErr != nil {
		if code, nextErr, retried := a.recoverCLIOutdated(context.Background(), args, resolved, identity.Command, runErr); retried {
			return code
		} else if nextErr != nil {
			runErr = nextErr
		}
		runErr = skipped.annotateError(a.withWorkspaceHint(resolved, runErr))
		return a.renderError(identity, resolved.JSON, runErr)
	}
	// Short text outputs and raw writes return before the envelope's warnings
	// are rendered, so a skipped attribution goes to stderr there.
	if !resolved.JSON || (result != nil && result.RawWritten) {
		a.writeUpdateFollowUpWarnings(a.attributionWarnings)
		a.attributionWarnings = nil
	}
	skipMaintenance := result != nil && result.SkipScheduledMaintenance
	if !skipMaintenance && (!isGoTestBinary() || a.runScheduledMaintenanceInTests) && cmdPeek != "integrations" && cmdPeek != "git" && cmdPeek != "sync" {
		if !strings.HasPrefix(identity.Command, "update") {
			a.maybeScheduleSkillsRefresh(identity.Command, result, resolved.ConfigDir)
		}
		var updateWarnings []output.Warning
		var afterOutput func()
		updateWarnings, afterOutput = a.prepareUpdateSchedule(identity.Command, normalizedArgs, resolved, result)
		if result != nil {
			result.Warnings = append(result.Warnings, updateWarnings...)
		}
		if afterOutput != nil {
			defer afterOutput()
		}
	}

	if result != nil && result.RawWritten {
		return result.ExitCode
	}
	var value any
	if result != nil {
		value = sanitizeEnvelopeResult(flattenEnvelopeData(result.Data, resolved.Headers))
	}
	if root := asMap(value); result != nil {
		if err := a.finishList(context.Background(), listing, identity.Command, normalizedArgs, resolved, root, result); err != nil {
			return a.renderError(identity, resolved.JSON, err)
		}
	}
	// A bare command group answers with its help.
	if root := asMap(value); result != nil && result.Text != "" && (value == nil || len(root) == 1 && anyString(root["help_text"]) != "") {
		if _, ok := helpTopicText(identity.Command); ok {
			return a.renderHelp(strings.Fields(identity.Command), jsonRequested, jsonMode)
		}
		return a.printHelp(result.Text, map[string]any{"help_text": result.Text}, jsonRequested)
	}
	// Single-value commands print the bare value so $(anx link <ref>) works;
	// --json wraps it like any other result.
	plainValue := !explicitJSON(resolved)
	if identity.Command == "url" && plainValue {
		if resourceURL := anyString(asMap(value)["url"]); resourceURL != "" {
			a.writeOutput(a.Stdout, resourceURL+"\n")
			a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
			return 0
		}
	}
	if identity.Command == "link" && plainValue && result != nil && result.Text != "" {
		a.writeOutput(a.Stdout, result.Text+"\n")
		a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
		return 0
	}
	if identity.Command == "work receipt" && plainValue {
		if id := anyString(asMap(asMap(value)["event"])["id"]); id != "" {
			a.writeOutput(a.Stdout, id+"\n")
			a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
			return 0
		}
	}
	if identity.Command == "host token" && plainValue {
		if token := anyString(asMap(value)["token"]); token != "" {
			a.writeOutput(a.Stdout, token+"\n")
			a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
			return 0
		}
	}
	warnings, repairs := resultWarnings(identity.Command, normalizedArgs, value)
	if !isScheduledUpdateInvocation(identity.Command, normalizedArgs) {
		warnings = append(a.updateFollowUpWarnings(resolved), warnings...)
	}
	if result != nil && len(result.Warnings) > 0 {
		warnings = append(result.Warnings, warnings...)
	}
	warnings = append(a.attributionWarnings, warnings...)
	if resolved.JSON && len(a.identityWarnings) > 0 {
		// Text mode already printed these to stderr.
		warnings = append(append([]output.Warning{}, a.identityWarnings...), warnings...)
	}
	actions := append(deriveNextActions(identity.Command, normalizedArgs, value), repairs...)
	if result != nil {
		actions = append(result.NextActions, actions...)
	}
	openURL := a.decorateWebURL(resolved, identity.Command, value)
	if root, ok := value.(map[string]any); ok {
		if ref := ensureCreatedRef(identity.Command, root); ref != "" && !resolved.JSON {
			a.writeOutput(a.Stdout, ref+"\n")
		}
	}
	exitCode := 0
	if result != nil {
		exitCode = result.ExitCode
	}
	envelope := output.Envelope{OK: true, Command: identity.Command, Result: value, Workspace: commandWorkspace(result), Warnings: warnings, NextActions: actions, OpenURL: openURL, Verbatim: verbatimResult(identity.Command)}
	if resolved.JSON {
		err = output.WriteEnvelopeJSON(a.Stdout, envelope)
	} else {
		text := ""
		// A summary that is only the pretty-printed body adds nothing over the
		// compact JSON fallback.
		if result != nil && !strings.HasPrefix(result.Text, "{") && !strings.HasPrefix(result.Text, "[") {
			text = result.Text
		}
		err = output.WriteEnvelopeText(a.Stdout, envelope, text)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: output write failed: %v\n", err)
		return 1
	}
	return exitCode
}

// jsonOutput resolves the output mode before the config is loaded, so usage
// errors use the same format as the command would have.
func (a *App) jsonOutput(overrides config.Overrides) bool {
	if overrides.JSON != nil {
		return *overrides.JSON
	}
	if value, err := strconv.ParseBool(strings.TrimSpace(a.Getenv("ANX_JSON"))); err == nil {
		return value
	}
	return true
}

// verbatimResult names commands whose result is a document or a raw response:
// dropping its empty fields could make it invalid or misreport the server.
func verbatimResult(command string) bool {
	return command == "orient" || command == "api" || command == "api call" || strings.HasPrefix(command, "report")
}

// explicitJSON reports whether the caller asked for JSON rather than getting it
// by default. Commands whose result is one plain value print it bare otherwise.
func explicitJSON(cfg config.Resolved) bool {
	source := cfg.Sources["json"]
	return cfg.JSON && (source == "flag:--json" || source == "env:ANX_JSON")
}

func needsAgentIdentity(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if _, help := commandHelpTopic(args); help {
		return false
	}
	if args[0] == "debug" && len(args) > 1 && args[1] == "meta" {
		return false
	}
	if (args[0] == "ask" || args[0] == "review" || args[0] == "escalate") && (hasAskTemplate(args[1:]) || hasAskPreview(args[1:])) {
		return false
	}
	if args[0] == "report" && len(args) > 1 && (args[1] == "schema" || args[1] == "validate" || args[1] == "templates" || args[1] == "init") {
		return false
	}
	switch args[0] {
	case "rulings":
		return false // Resolve auth during refresh, after checking the local projection.
	case "api":
		return len(args) > 1 && args[1] != "call" && !isHelpToken(args[1])
	case "version", "doctor", "config", "update", "install", "skills", "integrations", "git", "sync", "hook", "bridge", "concepts", "primitives", "meta", "host", "runs", "auth", "access", "link":
		return false
	}
	return true
}

type commandResult struct {
	ExitCode                 int
	Workspace                any
	Data                     any
	Text                     string
	RawWritten               bool
	InboxThread              bool
	Warnings                 []output.Warning
	NextActions              []output.NextAction
	SkipScheduledMaintenance bool
}

// renderError writes the failure as one line on stderr and nothing on stdout.
func (a *App) renderError(identity machineCommandIdentity, jsonMode bool, err error) int {
	normalized := errnorm.Normalize(err)
	errnorm.EnrichForCommand(normalized, identity.CommandID)
	exitCode := errnorm.ExitCode(err)
	phase, writeSent := a.writes.phase()
	payload := output.ErrorPayload{
		Code:      normalized.Code,
		Message:   normalized.Message,
		Retryable: errnorm.Retryable(normalized),
		WriteSent: writeSent,
		Next:      a.errorNext(identity.Command, normalized),
	}
	if normalized.Kind != errnorm.KindUsage || normalized.Hint != errnorm.MetadataForCode(normalized.Code).Hint {
		payload.Hint = normalized.Hint
	}
	if a.verboseErrors {
		payload.Command, payload.ExitCode, payload.Phase, payload.Details = identity.Command, exitCode, phase, normalized.Details
	}
	if writeErr := output.WriteError(a.Stderr, payload, !jsonMode, a.verboseErrors); writeErr != nil {
		fmt.Fprintf(os.Stderr, "warning: output write failed: %v\n", writeErr)
	}
	return exitCode
}

func normalizeTrailingGlobalFlags(args []string, overrides *config.Overrides, protectedValues []bool) ([]string, error) {
	filtered := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		token := args[i]
		if protectedValues[i] {
			filtered = append(filtered, token)
			continue
		}
		if strings.TrimSpace(token) == "--" {
			filtered = append(filtered, args[i:]...)
			break
		}
		name, value, hasValue, isFlag := parseLongOptionToken(token)
		if !isFlag {
			filtered = append(filtered, token)
			continue
		}
		if name == "timeout" && len(filtered) > 0 && filtered[0] == "await" {
			filtered = append(filtered, token)
			continue
		}

		readValue := func(flagName string) (string, error) {
			if hasValue {
				return value, nil
			}
			if i+1 >= len(args) {
				return "", errnorm.Usage("invalid_flags", fmt.Sprintf("--%s requires a value", flagName))
			}
			next := strings.TrimSpace(args[i+1])
			if next == "" || next == "--" || strings.HasPrefix(next, "-") {
				return "", errnorm.Usage("invalid_flags", fmt.Sprintf("--%s requires a value", flagName))
			}
			i++
			return next, nil
		}

		switch name {
		case "json", "text": // Applied by outputMode.scan.
			if hasValue {
				if _, err := strconvParseBool(value); err != nil {
					return nil, errnorm.Usage("invalid_flags", fmt.Sprintf("invalid value for --%s: %s", name, err.Error()))
				}
			}
		case "output":
			// Some commands have their own --output <path>; only json and text
			// are the global option.
			if !hasValue && i+1 < len(args) {
				value = args[i+1]
			}
			if value != "json" && value != "text" {
				filtered = append(filtered, token)
				continue
			}
			if !hasValue {
				i++
			}
		case "base-url":
			rawValue, err := readValue(name)
			if err != nil {
				return nil, err
			}
			parsed := strings.TrimSpace(rawValue)
			overrides.BaseURL = &parsed
		case "workspace":
			rawValue, err := readValue(name)
			if err != nil {
				return nil, err
			}
			parsed := strings.TrimSpace(rawValue)
			overrides.Workspace = &parsed
		case "as":
			rawValue, err := readValue(name)
			if err != nil {
				return nil, err
			}
			parsed := strings.TrimSpace(rawValue)
			overrides.As = &parsed
		case "config-dir":
			rawValue, err := readValue(name)
			if err != nil {
				return nil, err
			}
			parsed := strings.TrimSpace(rawValue)
			overrides.ConfigDir = &parsed
		case "timeout":
			rawValue, err := readValue(name)
			if err != nil {
				return nil, err
			}
			parsed, err := time.ParseDuration(strings.TrimSpace(rawValue))
			if err != nil {
				return nil, errnorm.Usage("invalid_flags", fmt.Sprintf("invalid value for --timeout: %s", err.Error()))
			}
			overrides.Timeout = &parsed
		case "no-color", "verbose", "headers", "create-persona":
			flagValue := true
			if hasValue {
				parsed, err := strconvParseBool(value)
				if err != nil {
					return nil, errnorm.Usage("invalid_flags", fmt.Sprintf("invalid value for --%s: %s", name, err.Error()))
				}
				flagValue = parsed
			}
			switch name {
			case "no-color":
				overrides.NoColor = &flagValue
			case "verbose":
				overrides.Verbose = &flagValue
			case "headers":
				overrides.Headers = &flagValue
			case "create-persona":
				overrides.CreatePersona = &flagValue
			}
		default:
			filtered = append(filtered, token)
		}
	}
	return filtered, nil
}

func flattenEnvelopeData(data any, includeTransport bool) any {
	m, ok := data.(map[string]any)
	if !ok {
		return data
	}
	body, hasBody := m["body"]
	_, hasStatusCode := m["status_code"]
	_, hasHeaders := m["headers"]
	if !hasBody || !hasStatusCode || !hasHeaders {
		return data
	}
	out := make(map[string]any, len(m))
	if bodyMap, ok := body.(map[string]any); ok {
		for k, v := range bodyMap {
			out[k] = v
		}
	} else {
		out["body"] = body
	}
	if includeTransport {
		out["status_code"] = m["status_code"]
		out["headers"] = m["headers"]
	}
	for k, v := range m {
		if k == "body" || k == "status_code" || k == "headers" {
			continue
		}
		out[k] = v
	}
	return out
}

func isConfigLenientImportCommand(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if importSubcommandSpec.normalize(args[0]) != "apply" {
		return true
	}
	flags, err := parseImportApplyFlags(args[1:])
	return err == nil && !flags.execute.value
}

func commandWorkspace(result *commandResult) any {
	if result == nil {
		return nil
	}
	return result.Workspace
}
