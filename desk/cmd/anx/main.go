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

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

const usage = `anx [flags] command arguments
  ask TITLE [BODY]       or ask - for JSON on stdin
  tell TITLE [BODY]      or tell - for JSON on stdin
  relay ASK ANSWER EVIDENCE
  witness ASK [EVIDENCE]
  reply THREAD BODY      uses a human credential
  await ASK[,ASK...]
  withdraw ASK [REASON]
  dash push SLUG FILE    snapshot JSON, - for stdin
  dash get [SLUG]
`

func run() error {
	base := flag.String("url", os.Getenv("ANX_DESK_URL"), "Desk URL")
	token := flag.String("token", os.Getenv("ANX_DESK_TOKEN"), "bearer token")
	workspace := flag.String("workspace", os.Getenv("ANX_DESK_WORKSPACE"), "workspace ID")
	raw := flag.Bool("json", false, "compact JSON output")
	key := flag.String("key", "", "idempotency key for ask or tell")
	wait := flag.Duration("wait", 30*time.Second, "await timeout (up to 30s)")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage); flag.PrintDefaults() }
	flag.Parse()
	if *base == "" {
		*base = "http://127.0.0.1:8080"
	}
	if *workspace == "" {
		*workspace = "local"
	}
	if *token == "" {
		return errors.New("set ANX_DESK_TOKEN or --token")
	}
	args := flag.Args()
	if len(args) < 2 {
		return errors.New(usage)
	}
	command, id := args[0], args[1]
	args = args[2:]
	optional := func() string {
		if len(args) > 0 {
			return args[0]
		}
		return ""
	}
	path := "/v2/" + url.PathEscape(*workspace)
	method := "POST"
	payload := map[string]any{}
	read := func(name string) error {
		var input io.Reader = os.Stdin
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
	switch command {
	case "ask", "tell":
		if len(args) > 1 {
			return errors.New(usage)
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
		if *key != "" {
			payload["idempotency_key"] = *key
		}
		if payload["idempotency_key"] == nil {
			payload["idempotency_key"] = uuid.NewString()
		}
	case "relay", "withdraw", "witness":
		path += "/asks/" + url.PathEscape(id) + "/" + command
		if command == "relay" {
			if len(args) != 2 {
				return errors.New(usage)
			}
			payload["answer"] = args[0]
			payload["evidence"] = args[1]
		} else if len(args) > 1 {
			return errors.New(usage)
		} else if command == "withdraw" {
			payload["reason"] = optional()
		} else {
			payload["evidence"] = optional()
		}
	case "reply":
		if len(args) != 1 {
			return errors.New(usage)
		}
		path += "/inbox/threads/" + url.PathEscape(id) + "/reply"
		payload["body"] = args[0]
	case "await":
		if len(args) != 0 {
			return errors.New(usage)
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
		} else {
			return errors.New(usage)
		}
	default:
		return errors.New(usage)
	}
	var body io.Reader
	if method != "GET" {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, strings.TrimRight(*base, "/")+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+*token)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("Desk returned %s", resp.Status)
	}
	var result json.RawMessage
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	if !*raw {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(result)
}
