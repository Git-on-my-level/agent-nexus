package executor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Git-on-my-level/agent-nexus/mcp/catalog"
)

func allowsQuery(tool catalog.Tool) bool {
	if isReadMethod(tool.Metadata.Method) && isListLike(tool) {
		return true
	}
	props, _ := tool.InputSchema["properties"].(map[string]any)
	_, ok := props["query"]
	return ok
}

func allowsBody(tool catalog.Tool) bool {
	props, _ := tool.InputSchema["properties"].(map[string]any)
	_, ok := props["body"]
	return ok
}

func requiredBodyFields(tool catalog.Tool) []string {
	props, _ := tool.InputSchema["properties"].(map[string]any)
	body, _ := props["body"].(map[string]any)
	rawRequired, _ := body["required"].([]string)
	if len(rawRequired) > 0 {
		out := make([]string, len(rawRequired))
		copy(out, rawRequired)
		return out
	}
	rawAny, _ := body["required"].([]any)
	out := make([]string, 0, len(rawAny))
	for _, value := range rawAny {
		if s, ok := value.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func validateBodyFieldType(tool catalog.Tool, field string, value any) error {
	props, _ := tool.InputSchema["properties"].(map[string]any)
	body, _ := props["body"].(map[string]any)
	bodyProps, _ := body["properties"].(map[string]any)
	fieldSchema, _ := bodyProps[field].(map[string]any)
	if len(fieldSchema) == 0 {
		return nil
	}
	typ, _ := fieldSchema["type"].(string)
	switch typ {
	case "", "object":
		if typ == "object" {
			object, ok := value.(map[string]any)
			if !ok && value != nil {
				return fmt.Errorf("body.%s must be an object", field)
			}
			if object != nil {
				nested := tool
				nested.InputSchema = map[string]any{"properties": map[string]any{"body": fieldSchema}}
				var checked validatedArguments
				if err := validateBody(nested, map[string]any{"body": object}, &checked); err != nil {
					return fmt.Errorf("body.%s: %w", field, err)
				}
			}
		}
	case "string":
		if _, ok := value.(string); !ok {
			return fmt.Errorf("body.%s must be a string", field)
		}
	case "integer":
		if _, err := integerValue(value); err != nil {
			return fmt.Errorf("body.%s must be an integer", field)
		}
	case "number":
		switch value.(type) {
		case json.Number, float64, int, int64:
		default:
			return fmt.Errorf("body.%s must be a number", field)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("body.%s must be a boolean", field)
		}
	case "array":
		if _, ok := value.([]any); !ok {
			return fmt.Errorf("body.%s must be an array", field)
		}
	}
	return nil
}

func pathParamNames(path string) []string {
	var names []string
	for {
		start := strings.IndexByte(path, '{')
		if start < 0 {
			return names
		}
		end := strings.IndexByte(path[start:], '}')
		if end < 0 {
			return names
		}
		end += start
		names = append(names, path[start+1:end])
		path = path[end+1:]
	}
}

func isReadMethod(method string) bool {
	method = strings.ToUpper(strings.TrimSpace(method))
	return method == http.MethodGet || method == http.MethodHead
}

func isListLike(tool catalog.Tool) bool {
	commandID := strings.ToLower(tool.Metadata.CommandID)
	path := strings.ToLower(tool.Metadata.Path)
	if strings.Contains(commandID, ".list") || strings.HasSuffix(commandID, ".timeline") || strings.HasSuffix(commandID, ".history") {
		return true
	}
	if strings.Contains(path, "/stream/") || strings.Contains(path, "/logs") {
		return true
	}
	return false
}

func isLargeReadLike(tool catalog.Tool) bool {
	commandID := strings.ToLower(strings.TrimSpace(tool.Metadata.CommandID))
	path := strings.ToLower(strings.TrimSpace(tool.Metadata.Path))
	if commandID == "artifacts.content" {
		return true
	}
	return strings.Contains(path, "/logs") || strings.Contains(path, "/content")
}
