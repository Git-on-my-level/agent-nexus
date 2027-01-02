package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

type object = map[string]any

func toolList() []object {
	text := object{"type": "string"}
	integer := object{"type": "integer", "minimum": 0}
	boolean := object{"type": "boolean"}
	fields := func(names string) object {
		m := object{}
		for _, name := range strings.Fields(names) {
			m[name] = text
		}
		return m
	}
	array := func(properties object) object {
		return object{"type": "array", "items": object{"type": "object", "properties": properties}}
	}
	proposal := func() object {
		p := fields("title body situation impact recommendation why if_no_answer expires_at")
		p["approval"], p["supports_replies"] = boolean, boolean
		options := fields("id label value consequence reversibility")
		options["recommended"] = boolean
		p["options"] = array(options)
		p["evidence"] = array(fields("label value"))
		p["review_links"] = array(fields("label url kind"))
		links := array(fields("workspace slug label panel_id entity"))
		links["maxItems"] = 6
		links["description"] = "Dashboards to open from the ask. Workspace defaults to the ask's own."
		p["dashboard_links"] = links
		p["visuals"] = object{"type": "array", "maxItems": 4, "items": object{"type": "object"},
			"description": "Visual report panels shown inside the ask. Each needs type, title and static data, such as metric-strip, chart, table, callout or explanation."}
		image := fields("id caption")
		image["path"] = object{"type": "string", "description": "Local PNG, JPEG or WebP file to upload, instead of id"}
		image["role"] = object{"type": "string", "enum": []string{"before", "after", "screen"}}
		p["attachments"] = array(image)
		item := fields("id label detail consequence")
		item["recommended"] = object{"type": "string", "enum": []string{"approve", "reject", "defer"}}
		p["items"] = array(item)
		return p
	}
	ask := proposal()
	for _, k := range strings.Fields("idempotency_key subject_ref supersedes webhook_url") {
		ask[k] = text
	}
	ask["request_state"] = object{}
	revise := proposal()
	revise["id"], revise["version"], revise["request_key"], revise["details"] = text, integer, text, text
	tool := func(name, description string, props object, required ...string) object {
		schema := object{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return object{"name": "desk_" + name, "description": description, "inputSchema": schema}
	}
	return []object{
		tool("ask", "File an ask. Reuse idempotency_key on retries.", ask, "title"),
		tool("await", "Poll comma-separated ask ids for an answer, close or follow-up. Wait up to 30s.", fields("ids wait"), "ids"),
		tool("events", "Read human events. Omit after to start at head, use 0 to replay.", object{"after": integer, "limit": integer, "wait": text, "kinds": text}),
		tool("thread", "Read an owned thread.", fields("id"), "id"),
		tool("reply", "Return an agent reply to the human.", object{"id": text, "body": text, "version": integer, "request_key": text, "supports_replies": boolean}, "id", "body"),
		tool("revise", "Update proposal fields. Use details for the proposal and body for the journal entry.", revise, "id"),
	}
}

func (c deskClient) callTool(name string, args object) (string, error) {
	if args == nil {
		args = object{}
	}
	method, path := "GET", ""
	switch name {
	case "desk_events", "desk_await":
		q := url.Values{}
		for k, v := range args {
			q.Set(k, fmt.Sprint(v))
		}
		path = "/events?"
		if name == "desk_await" {
			path = "/asks?"
			if q.Get("ids") == "" {
				return "", errors.New("ids required")
			}
			if !q.Has("wait") {
				q.Set("wait", "30s")
			}
		}
		path += q.Encode()
	case "desk_ask":
		method, path = "POST", "/asks"
		if args["idempotency_key"] == nil {
			args["idempotency_key"] = uuid.NewString()
		}
	case "desk_thread", "desk_reply", "desk_revise":
		id, _ := args["id"].(string)
		if id == "" || id == "." || id == ".." || strings.Contains(id, "/") {
			return "", errors.New("invalid thread id")
		}
		delete(args, "id")
		path = "/asks/" + url.PathEscape(id)
		if name != "desk_thread" {
			method = "POST"
			path += "/" + strings.TrimPrefix(name, "desk_")
			if args["request_key"] == nil {
				args["request_key"] = uuid.NewString()
			}
		}
	default:
		return "", errors.New("unknown tool")
	}
	if name == "desk_ask" || name == "desk_revise" {
		if err := c.attachPaths(args); err != nil {
			return "", err
		}
	}
	var buf bytes.Buffer
	err := c.send(method, path, args, &buf, true)
	return strings.TrimSpace(buf.String()), err
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (c deskClient) rpc(line []byte) object {
	var r rpcRequest
	response := object{"jsonrpc": "2.0", "id": nil}
	fail := func(code int, msg string) object {
		response["error"] = object{"code": code, "message": msg}
		return response
	}
	if !json.Valid(line) {
		return fail(-32700, "Parse error")
	}
	if json.Unmarshal(line, &r) != nil || r.JSONRPC != "2.0" || r.Method == "" {
		return fail(-32600, "Invalid Request")
	}
	if r.ID == nil {
		return nil
	}
	response["id"] = r.ID
	switch r.Method {
	case "initialize":
		var init struct {
			Protocol string `json:"protocolVersion"`
		}
		if json.Unmarshal(r.Params, &init) != nil {
			return fail(-32602, "Invalid params")
		}
		switch init.Protocol {
		case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
		default:
			init.Protocol = "2025-06-18"
		}
		response["result"] = object{"protocolVersion": init.Protocol, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "anx", "version": version}}
	case "ping":
		response["result"] = object{}
	case "tools/list":
		response["result"] = object{"tools": toolList()}
	case "tools/call":
		var p struct {
			Name      string
			Arguments object
		}
		d := json.NewDecoder(bytes.NewReader(r.Params))
		d.UseNumber()
		if d.Decode(&p) != nil {
			return fail(-32602, "Invalid params")
		}
		known := false
		for _, tool := range toolList() {
			if tool["name"] == p.Name {
				known = true
				break
			}
		}
		if !known {
			return fail(-32602, "Unknown tool")
		}
		if p.Arguments == nil {
			p.Arguments = object{}
		}
		text, err := c.callTool(p.Name, p.Arguments)
		if err != nil {
			text = err.Error()
			if k, _ := p.Arguments["idempotency_key"].(string); k != "" {
				text += "\nidempotency_key=" + k
			} else if k, _ := p.Arguments["request_key"].(string); k != "" {
				text += "\nrequest_key=" + k
			}
		}
		response["result"] = object{"content": []object{{"type": "text", "text": text}}, "isError": err != nil}
	default:
		return fail(-32601, "Method not found")
	}
	return response
}

func (c deskClient) mcp(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 512<<10)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		if response := c.rpc(scanner.Bytes()); response != nil {
			if err := encoder.Encode(response); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}
