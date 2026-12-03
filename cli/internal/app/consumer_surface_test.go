package app

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"agent-nexus-cli/internal/errnorm"
	"agent-nexus-cli/internal/registry"
)

// TestConsumerCommandSurface connects the agent-facing decision to the
// generated API registry and to the handwritten command/help registrations.
func TestConsumerCommandSurface(t *testing.T) {
	manifest, err := loadAgentFacingManifest()
	if err != nil {
		t.Fatal(err)
	}
	for path, reason := range manifest.Commands {
		checkAgentFacingEntry(t, path, reason)
	}

	meta, err := registry.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range meta.Commands {
		reason, allowed := manifest.Operations[cmd.CommandID]
		if cmd.Method == "LOCAL" {
			if allowed {
				t.Errorf("local command %q has no HTTP operation", cmd.CommandID)
			}
			path := runtimePathFromRegistryPath(cmd.CLIPath)
			checkAgentFacingEntry(t, path, manifest.Commands[path])
			continue
		}
		if cmd.CLIPath != "" {
			if !allowed {
				t.Errorf("registry command %q (%s) is missing an agent-facing operation justification", cmd.CommandID, cmd.CLIPath)
			}
			if forbiddenConsumerSurface(cmd.CLIPath) {
				t.Errorf("registry exposes forbidden consumer path %q", cmd.CLIPath)
			}
		}
		if allowed {
			checkAgentFacingEntry(t, cmd.CommandID, reason)
			for _, name := range []string{cmd.Path, cmd.OperationID} {
				if forbiddenConsumerSurface(name) {
					t.Errorf("agent-facing operation %q exposes forbidden ops surface %q", cmd.CommandID, name)
				}
			}
			delete(manifest.Operations, cmd.CommandID)
		}
	}
	for id := range manifest.Operations {
		t.Errorf("agent-facing operation %q is absent from the registry", id)
	}

	paths := map[string]bool{}
	record := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" || path == "anx" || path == "lifecycle verbs" || isInternalWorkCommand(path) {
			return
		}
		// Most registrations store diagnostics without the user-visible prefix.
		words := strings.Fields(path)
		if isDiagnosticGroup(words[0]) {
			path = "debug " + path
		}
		paths[path] = true
	}
	for root := range preflightRootCommands() {
		record(root)
	}
	for _, path := range runtimeGeneratedRegistryPaths() {
		record(path)
	}
	for _, verb := range inboxSubcommandSpec.valid {
		record("debug inbox " + verb)
	}
	for alias := range inboxSubcommandSpec.aliases {
		record("debug inbox " + alias)
	}
	for _, topic := range localHelperTopics {
		record(topic.Path)
	}
	for path := range preflightFlagSpecs() {
		_, err := preflightConfigIndependentUsage(strings.Fields(runtimePathFromRegistryPath(path)))
		if err != nil {
			switch errnorm.Normalize(err).Code {
			case "unknown_command", "unknown_subcommand":
				continue
			}
		}
		record(path)
	}
	readConsumerRegistrations(t, record)
	for path := range paths {
		requireConsumerPath(t, manifest.Commands, path)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/anx")
	command.Dir = "../.."
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("list consumer CLI packages: %v\n%s", err, output)
	}
	for _, pkg := range strings.Fields(string(output)) {
		if strings.HasPrefix(pkg, "agent-nexus-core/") || strings.HasPrefix(pkg, "agent-nexus-cli/") && forbiddenConsumerSurface(pkg) {
			t.Errorf("consumer CLI depends on operations package %s", pkg)
		}
	}
}

func checkAgentFacingEntry(t *testing.T, name, reason string) {
	t.Helper()
	if strings.TrimSpace(reason) == "" {
		t.Errorf("%q requires an agent-facing justification", name)
	}
	if forbiddenConsumerSurface(name) {
		t.Errorf("%q is an operations surface reserved for anx-core", name)
	}
}

func requireConsumerPath(t *testing.T, manifest map[string]string, path string) {
	t.Helper()
	if forbiddenConsumerSurface(path) {
		t.Errorf("%q is an operations surface reserved for anx-core", path)
		return
	}
	if _, ok := manifest[path]; ok {
		return
	}
	// Groups are covered by their actual leaf commands.
	for command := range manifest {
		if strings.HasPrefix(command, path+" ") {
			return
		}
	}
	t.Errorf("consumer command %q is missing from agent-facing-commands.json", path)
}

// The boundary follows specific operational roles. Host identity, workspace
// auth admins and client compatibility diagnostics are independent of these.
var (
	camelCaseBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	nonNameCharacter  = regexp.MustCompile(`[^a-z0-9]+`)
	opsCategory       = regexp.MustCompile(` (storage maintenance|storage ops|workspace maintenance|db maintenance|migration|migrations|migrate|deploy|deployment|deployments|ship|host ops|host operations|platform admin|platform administration|internal debug|internal diagnostics|pprof|storagemaintenance|hostops|platformadmin|internaldebug|sqlitecompact|access index|derived rebuild|rebuild derived|rebuild blob usage|blob usage rebuild|usage summary v1|passkey dev|actors create|meta ops) `)
)

func forbiddenConsumerSurface(name string) bool {
	split := camelCaseBoundary.ReplaceAllString(name, "$1 $2")
	words := strings.Fields(nonNameCharacter.ReplaceAllString(strings.ToLower(split), " "))
	if len(words) == 0 {
		return false
	}
	if words[0] == "ops" || words[0] == "internal" || len(words) >= 2 && words[0] == "v1" && words[1] == "usage" {
		return true
	}
	if words[0] == "debug" {
		if len(words) == 1 {
			return false
		}
		switch words[1] {
		case "actors", "events", "inbox", "meta", "ref", "threads":
		default:
			return true
		}
	}
	return opsCategory.MatchString(" " + strings.Join(words, " ") + " ")
}

// The CLI also uses literal Go registrations outside the generated help and
// preflight catalogs. Read their paths without executing any handlers.
func readConsumerRegistrations(t *testing.T, record func(string)) {
	t.Helper()
	dir, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range dir {
		name := file.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CallExpr:
				fun, ok := node.Fun.(*ast.Ident)
				if ok && fun.Name == "newSilentFlagSet" && len(node.Args) > 0 {
					record(goString(node.Args[0]))
				}
			case *ast.CompositeLit:
				recordSubcommandSpec(node, record)
			case *ast.FuncDecl:
				switch node.Name.Name {
				case "runCommandWithDebug", "Run":
					recordDispatchLiterals(node, record)
				case "runHost":
					recordDispatchLiterals(node, func(verb string) {
						if verb != "" {
							record("host " + verb)
						}
					})
				}
			}
			return true
		})
	}
}

func recordSubcommandSpec(lit *ast.CompositeLit, record func(string)) {
	typ, ok := lit.Type.(*ast.Ident)
	if !ok || typ.Name != "subcommandSpec" {
		return
	}
	var parent string
	var names []string
	for _, part := range lit.Elts {
		field, ok := part.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := field.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "command":
			parent = goString(field.Value)
		case "valid", "aliases":
			values, ok := field.Value.(*ast.CompositeLit)
			if !ok {
				continue
			}
			for _, value := range values.Elts {
				if alias, ok := value.(*ast.KeyValueExpr); ok {
					value = alias.Key
				}
				if name := goString(value); name != "" {
					names = append(names, name)
				}
			}
		}
	}
	if parent != "" {
		for _, name := range names {
			record(parent + " " + name)
		}
	}
}

func recordDispatchLiterals(fn *ast.FuncDecl, record func(string)) {
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.BinaryExpr:
			if node.Op == token.EQL && isDispatchRoot(node.X) {
				record(goString(node.Y))
			}
		case *ast.SwitchStmt:
			if isDispatchRoot(node.Tag) {
				for _, stmt := range node.Body.List {
					for _, expr := range stmt.(*ast.CaseClause).List {
						record(goString(expr))
					}
				}
			}
		}
		return true
	})
}

func isDispatchRoot(expr ast.Expr) bool {
	index, ok := expr.(*ast.IndexExpr)
	if !ok {
		return false
	}
	args, ok := index.X.(*ast.Ident)
	offset, literal := index.Index.(*ast.BasicLit)
	return ok && (args.Name == "args" || args.Name == "remaining") && literal && offset.Value == "0"
}

func goString(expr ast.Expr) string {
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		value, _ := strconv.Unquote(lit.Value)
		return value
	}
	return ""
}
