package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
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
}

func (a *App) clockNow() time.Time {
	if a != nil && a.now != nil {
		return a.now()
	}
	return time.Now()
}

func isAPICallHelpOnly(remaining []string) bool {
	if len(remaining) < 3 || remaining[0] != "api" || remaining[1] != "call" {
		return false
	}
	for _, tok := range remaining[2:] {
		if !isHelpToken(tok) {
			return false
		}
	}
	return true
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
	if len(remaining) > 0 && remaining[0] == "hook" && !isTrailingHelpOnlyInvocation(remaining) && !helpRequested {
		return a.runAgentHook(overrides, remaining[1:])
	}
	if len(remaining) >= 2 && remaining[0] == "integrations" && remaining[1] == "run" && !isTrailingHelpOnlyInvocation(remaining) {
		return a.runIntegrationHook(overrides, remaining[2:])
	}
	if parseErr != nil {
		return a.renderError(resolveMachineCommandIdentity("root"), overrides.JSON != nil && *overrides.JSON, parseErr)
	}

	jsonMode := overrides.JSON != nil && *overrides.JSON

	if helpRequested || len(remaining) == 0 {
		text := a.rootUsageText()
		a.renderEnvelope(a.Stdout, jsonMode, output.Envelope{OK: true, Command: "help", Result: helpEnvelopeResult("", text)})
		return 0
	}

	// Parsed help is dispatched to a local renderer immediately. No command
	// exempted as help can later enter a network-capable command handler.
	if topic, help := commandHelpTopic(remaining); help {
		text, ok := helpTopicText(topic)
		if !ok {
			return a.renderError(resolveMachineCommandIdentity("help"), jsonMode, errnorm.Usage("unknown_command", unknownHelpTopicMessage(topic)))
		}
		a.renderEnvelope(a.Stdout, jsonMode, output.Envelope{OK: true, Command: "help", Result: helpEnvelopeResult(topic, text)})
		return 0
	}

	cmdPeek := remaining[0]
	subPeek := ""
	if len(remaining) > 1 {
		subPeek = remaining[1]
	}
	legacyBridge := cmdPeek == "bridge" && subPeek == "run" && (overrides.As != nil || strings.TrimSpace(a.Getenv("ANX_AS")) != "" || len(remaining) > 2)
	configLenient := cmdPeek == "version" || cmdPeek == "help" || cmdPeek == "--help" || cmdPeek == "-h" || cmdPeek == "debug" && subPeek == "meta" && workspaceIndependentCommand(remaining) || cmdPeek == "host" && subPeek == "discover" || cmdPeek == "update" || cmdPeek == "bridge" && !legacyBridge && workspaceIndependentCommand(remaining) || cmdPeek == "install" || cmdPeek == "skills" || cmdPeek == "concepts" || cmdPeek == "primitives" ||
		(cmdPeek == "report" && subPeek != "publish" && subPeek != "render") ||
		(cmdPeek == "import" && isConfigLenientImportCommand(remaining[1:])) ||
		isAPICallHelpOnly(remaining) ||
		isTrailingHelpOnlyInvocation(remaining) ||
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
	if value == nil && result != nil && result.Text != "" {
		value = map[string]any{"text": result.Text}
	}
	if identity.Command == "url" && !resolved.JSON {
		if resourceURL := anyString(asMap(value)["url"]); resourceURL != "" {
			a.writeOutput(a.Stdout, resourceURL+"\n")
			a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
			return 0
		}
	}
	if identity.Command == "link" && !resolved.JSON && result != nil && result.Text != "" && anyString(asMap(value)["help_text"]) == "" {
		a.writeOutput(a.Stdout, result.Text+"\n")
		a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
		return 0
	}
	if identity.Command == "work receipt" && !resolved.JSON {
		if id := anyString(asMap(asMap(value)["event"])["id"]); id != "" {
			a.writeOutput(a.Stdout, id+"\n")
			a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
			return 0
		}
	}
	if identity.Command == "host token" && !resolved.JSON {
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
	if !resolved.JSON && result != nil && result.Text != "" && (preferInboxThreadText(identity.Command) || result.InboxThread) {
		text := result.Text
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		a.writeOutput(a.Stdout, text)
		a.writeUpdateFollowUpWarnings(a.updateFollowUpWarnings(resolved))
		return exitCode
	}
	if err := a.renderEnvelope(a.Stdout, resolved.JSON, output.Envelope{OK: true, Command: identity.Command, Result: value, Workspace: commandWorkspace(result), Warnings: warnings, NextActions: actions, OpenURL: openURL}, resolved.Verbose || resolved.Headers); err != nil {
		return 1
	}
	return exitCode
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
	case "help", "version", "doctor", "config", "update", "install", "skills", "integrations", "git", "sync", "hook", "bridge", "concepts", "primitives", "meta", "host", "runs", "auth", "access", "link":
		return false
	}
	return true
}

func (a *App) renderEnvelope(w io.Writer, jsonMode bool, envelope output.Envelope, detailed ...bool) error {
	var err error
	if jsonMode {
		err = output.WriteEnvelopeJSON(w, envelope)
	} else {
		// Keep help's existing text projection compact as JSON gains metadata.
		if envelope.Command == "help" {
			if data, ok := envelope.Result.(map[string]any); ok {
				if text, ok := data["help_text"]; ok {
					envelope.Result = map[string]any{"help_text": text}
				}
			}
		}
		err = output.WriteEnvelopeTextDetailed(w, envelope, len(detailed) > 0 && detailed[0])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: output write failed: %v\n", err)
	}
	return err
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

func (a *App) renderError(identity machineCommandIdentity, jsonMode bool, err error) int {
	normalized := errnorm.Normalize(err)
	errnorm.EnrichForCommand(normalized, identity.CommandID)
	details := normalized.Details
	if strings.TrimSpace(normalized.Hint) != "" {
		copyDetails, ok := details.(map[string]any)
		if !ok {
			copyDetails = map[string]any{}
		}
		copyDetails["hint"] = normalized.Hint
		details = copyDetails
	}
	phase, writeSent := a.writes.phase()
	payload := &output.ErrorPayload{
		Code:        normalized.Code,
		Message:     normalized.Message,
		Retryable:   errnorm.RecoverableValue(normalized),
		ExitCode:    errnorm.ExitCode(err),
		Details:     details,
		NextActions: deriveErrorActions(identity.Command, normalized),
		Phase:       phase,
		WriteSent:   &writeSent,
	}
	envelope := output.Envelope{OK: false, Command: identity.Command, Error: payload}
	if jsonMode {
		a.renderEnvelope(a.Stdout, true, envelope)
	} else {
		a.renderEnvelope(a.Stderr, false, envelope)
	}
	return errnorm.ExitCode(err)
}

func parseGlobalFlags(args []string) (config.Overrides, []string, bool, error) {
	fs := newSilentFlagSet("anx")
	var (
		jsonFlag          trackedBool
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
	fs.Var(&jsonFlag, "json", "Emit JSON envelope output")
	fs.Var(&baseURLFlag, "base-url", "Core base URL")
	fs.Var(&workspaceFlag, "workspace", "Workspace alias (see anx config workspaces)")
	fs.Var(&asFlag, "as", "Derived agent name")
	fs.Var(&configDirFlag, "config-dir", "Absolute ANX config directory")
	fs.Var(&noColorFlag, "no-color", "Disable colorized output")
	fs.Var(&verboseFlag, "verbose", "Show the full response payload for default text output (non-JSON)")
	fs.Var(&headersFlag, "headers", "Include response status and headers in default text output (non-JSON)")
	fs.Var(&timeoutFlag, "timeout", "Total HTTP exchange budget including retries (default 120s; default read attempt 40s, at least 30s; connect/TLS at most 10s each)")
	fs.Var(&versionFlag, "version", "Print CLI/runtime version details")
	fs.Var(&createPersonaFlag, "create-persona", "Register an explicit --as or ANX_AS name that is not yet a persona")

	var helpRequested bool
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			helpRequested = true
		} else {
			return config.Overrides{}, nil, false, errnorm.Usage("invalid_flags", err.Error())
		}
	}
	overrides := config.Overrides{}
	if jsonFlag.set {
		overrides.JSON = &jsonFlag.value
	}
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
	captureTrailingJSONOverride(fs.Args(), &overrides, protectedValues)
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

func captureTrailingJSONOverride(args []string, overrides *config.Overrides, protectedValues []bool) {
	for i, token := range args {
		if protectedValues[i] {
			continue
		}
		if strings.TrimSpace(token) == "--" {
			break
		}
		name, value, hasValue, isFlag := parseLongOptionToken(token)
		if !isFlag || name != "json" {
			continue
		}
		jsonValue := true
		if hasValue {
			parsed, err := strconvParseBool(value)
			if err != nil {
				continue
			}
			jsonValue = parsed
		}
		overrides.JSON = &jsonValue
	}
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
		case "json":
			jsonValue := true
			if hasValue {
				parsed, err := strconvParseBool(value)
				if err != nil {
					return nil, errnorm.Usage("invalid_flags", fmt.Sprintf("invalid value for --json: %s", err.Error()))
				}
				jsonValue = parsed
			}
			overrides.JSON = &jsonValue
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
