// Command anx sends one authenticated Desk request. JSON inputs use the HTTP schema.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var version = "v2.1.0"

type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

type statusError struct {
	code   int
	status string
	detail string
}

func (e *statusError) Error() string {
	if e.detail != "" {
		return fmt.Sprintf("Desk returned %s: %s", e.status, e.detail)
	}
	return fmt.Sprintf("Desk returned %s", e.status)
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ue usageError
	if errors.As(err, &ue) {
		return 2
	}
	var se *statusError
	if errors.As(err, &se) {
		switch se.code {
		case http.StatusConflict:
			return 3
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			return 4
		case http.StatusUnauthorized, http.StatusForbidden:
			return 5
		}
	}
	return 1
}

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitCode(err))
	}
}

const usage = `anx [flags] command arguments
  ask TITLE [BODY]       or ask - for JSON on stdin
      [--dashboard SLUG[:LABEL]]...  link dashboards
      [--visuals FILE]   embed report panels from a JSON array
      [--image PATH[:CAPTION] [--image-role before|after|screen]]...
  tell TITLE [BODY]      or tell - for JSON on stdin
  relay ASK ANSWER EVIDENCE
  witness ASK [EVIDENCE]
  reply THREAD BODY      uses a human credential
  await ASK[,ASK...]
  events [--after N] [--wait 30s]
  listen [--after N] [--cursor-file PATH] [--exec CMD] [--max-per-thread-day N]
  thread ID
  reply-agent ID BODY [--version N]
  revise ID -            JSON on stdin
  webhook set URL | get | delete
  mcp                    stdio MCP server
  withdraw ASK [REASON]
  dash push SLUG FILE    snapshot JSON, - for stdin
  dash get [SLUG]
  dash delete SLUG
`

func run(argv []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("anx", flag.ContinueOnError)
	fs.SetOutput(stderr)
	base := fs.String("url", "", "Desk URL (default ANX_DESK_URL or http://127.0.0.1:8080)")
	token := fs.String("token", "", "bearer token (default ANX_DESK_TOKEN)")
	workspace := fs.String("workspace", "", "workspace ID (default ANX_DESK_WORKSPACE or local)")
	raw := fs.Bool("json", false, "compact JSON output")
	key := fs.String("key", "", "idempotency key for ask or tell")
	wait := fs.Duration("wait", 30*time.Second, "await timeout (up to 30s)")
	showVersion := fs.Bool("version", false, "print CLI version and exit")
	var images imageArgs
	fs.Func("image", "ask: attach a PNG, JPEG or WebP as PATH[:CAPTION] (repeatable)", images.add)
	fs.Func("image-role", "ask: role of the preceding image (before, after or screen)", images.role)
	fs.Usage = func() { fmt.Fprint(stderr, usage); fs.PrintDefaults() }
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return usageError{err}
	}
	if *showVersion {
		fmt.Fprintln(stdout, version)
		return nil
	}
	if *base == "" {
		*base = getenv("ANX_DESK_URL")
	}
	if *base == "" {
		*base = "http://127.0.0.1:8080"
	}
	if *workspace == "" {
		*workspace = getenv("ANX_DESK_WORKSPACE")
	}
	if *workspace == "" {
		*workspace = "local"
	}
	if *token == "" {
		*token = getenv("ANX_DESK_TOKEN")
	}
	if *token == "" {
		return usageError{errors.New("set ANX_DESK_TOKEN or --token")}
	}
	args := fs.Args()
	if len(args) > 0 && args[0] == "ask" {
		rest, err := images.take(args[1:])
		if err != nil {
			return usageError{err}
		}
		args = append([]string{"ask"}, rest...)
	} else if len(images) > 0 {
		return usageError{errors.New("--image works only with ask")}
	}
	client := deskClient{strings.TrimRight(*base, "/") + "/v2/" + url.PathEscape(*workspace), *token}
	if len(args) > 0 {
		switch args[0] {
		case "mcp":
			if len(args) != 1 {
				return usageError{errors.New(usage)}
			}
			return client.mcp(stdin, stdout)
		case "events", "listen":
			return client.listen(args, stdout, stderr)
		}
	}
	var attached askAttachments
	if len(args) > 0 && args[0] == "ask" {
		var err error
		if args, err = attached.parse(args); err != nil {
			return usageError{err}
		}
	}
	if len(args) < 2 {
		return usageError{errors.New(usage)}
	}
	command, id := args[0], args[1]
	args = args[2:]
	optional := func() string {
		if len(args) > 0 {
			return args[0]
		}
		return ""
	}
	path := ""
	method := "POST"
	payload := map[string]any{}
	read := func(name string) error {
		var input io.Reader = stdin
		if name != "-" {
			f, err := os.Open(name)
			if err != nil {
				return err
			}
			defer f.Close()
			input = f
		}
		data, err := io.ReadAll(io.LimitReader(input, 256<<10+1))
		if err != nil {
			return err
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if len(data) > 256<<10 || !json.Valid(data) || decoder.Decode(&payload) != nil || payload == nil {
			return errors.New("expected a JSON object up to 256 KiB")
		}
		return nil
	}
	ensureKey := func(field string) {
		if *key != "" {
			payload[field] = *key
			return
		}
		if cur, _ := payload[field].(string); cur != "" {
			return
		}
		minted := uuid.NewString()
		payload[field] = minted
		fmt.Fprintf(stderr, "%s=%s\n", field, minted)
	}
	switch command {
	case "thread":
		if len(args) != 0 {
			return usageError{errors.New(usage)}
		}
		path = "/asks/" + url.PathEscape(id)
		method = "GET"
	case "reply-agent", "revise":
		if len(args) == 0 {
			return usageError{errors.New(usage)}
		}
		path = "/asks/" + url.PathEscape(id)
		if command == "reply-agent" {
			flags := flag.NewFlagSet("reply-agent", flag.ContinueOnError)
			flags.SetOutput(stderr)
			v := flags.Int64("version", 0, "current thread version")
			if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *v < 0 {
				return usageError{errors.New(usage)}
			}
			if *v != 0 {
				payload["version"] = *v
			}
			payload["body"] = args[0]
			path += "/reply"
		} else {
			if len(args) != 1 || args[0] != "-" {
				return usageError{errors.New(usage)}
			}
			if err := read("-"); err != nil {
				return err
			}
			path += "/revise"
		}
		ensureKey("request_key")
	case "webhook":
		path = "/webhook"
		switch {
		case id == "set" && len(args) == 1:
			method = "PUT"
			payload["url"] = args[0]
		case id == "get" && len(args) == 0:
			method = "GET"
		case id == "delete" && len(args) == 0:
			method = "DELETE"
		default:
			return usageError{errors.New(usage)}
		}
	case "ask", "tell":
		if len(args) > 1 {
			return usageError{errors.New(usage)}
		}
		path += "/" + command + "s"
		if id == "-" {
			if err := read(id); err != nil {
				return err
			}
		} else {
			payload["title"] = id
			payload["body"] = optional()
		}
		if err := attached.add(payload); err != nil {
			return err
		}
		if err := client.attach(payload, images); err != nil {
			return err
		}
		ensureKey("idempotency_key")
	case "relay", "withdraw", "witness":
		path += "/asks/" + url.PathEscape(id) + "/" + command
		if command == "relay" {
			if len(args) != 2 {
				return usageError{errors.New(usage)}
			}
			payload["answer"] = args[0]
			payload["evidence"] = args[1]
		} else if len(args) > 1 {
			return usageError{errors.New(usage)}
		} else if command == "withdraw" {
			payload["reason"] = optional()
		} else {
			payload["evidence"] = optional()
		}
		ensureKey("request_key")
	case "reply":
		if len(args) != 1 {
			return usageError{errors.New(usage)}
		}
		path += "/inbox/threads/" + url.PathEscape(id) + "/reply"
		payload["body"] = args[0]
		ensureKey("request_key")
	case "await":
		if len(args) != 0 {
			return usageError{errors.New(usage)}
		}
		method = "GET"
		path += "/asks?ids=" + url.QueryEscape(id) + "&wait=" + url.QueryEscape(wait.String())
	case "dash":
		path += "/dashboards"
		if len(args) > 0 {
			path += "/" + url.PathEscape(args[0])
		}
		if id == "push" && len(args) == 2 {
			method = "PUT"
			if err := read(args[1]); err != nil {
				return err
			}
		} else if id == "get" && len(args) <= 1 {
			method = "GET"
		} else if id == "delete" && len(args) == 1 {
			method = "DELETE"
		} else {
			return usageError{errors.New(usage)}
		}
	default:
		return usageError{errors.New(usage)}
	}
	return client.send(method, path, payload, stdout, *raw)
}

type deskClient struct{ base, token string }

func (c deskClient) send(method, path string, payload map[string]any, stdout io.Writer, raw bool) error {
	var body io.Reader
	if method != "GET" && method != "DELETE" {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	result, err := c.roundTrip(method, path, "application/json", body)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	if !raw {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(result)
}

func (c deskClient) roundTrip(method, path, contentType string, body io.Reader) (json.RawMessage, error) {
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", contentType)
	client := http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, &statusError{
			code:   resp.StatusCode,
			status: resp.Status,
			detail: strings.TrimSpace(string(detail)),
		}
	}
	var result json.RawMessage
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return result, nil
}
