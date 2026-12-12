package executor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Git-on-my-level/agent-nexus/mcp/protocol"
	"github.com/Git-on-my-level/agent-nexus/mcp/redaction"
)

func errorFromResponse(status int, body []byte) error {
	code := "workspace_error"
	jsonRPCCode := protocol.ErrInternal
	switch status {
	case http.StatusBadRequest:
		code = "invalid_arguments"
		jsonRPCCode = protocol.ErrInvalidParams
	case http.StatusUnauthorized, http.StatusForbidden:
		code = "workspace_auth_failed"
		jsonRPCCode = protocol.ErrInvalidParams
	case http.StatusConflict:
		return rejectionError("conflict", status, body)
	case http.StatusUnprocessableEntity:
		return rejectionError("validation_error", status, body)
	case http.StatusTooManyRequests:
		code = "rate_limited"
		jsonRPCCode = protocol.ErrInvalidParams
	}
	message := safeWorkspaceErrorMessage(status, body)
	return toolError(code, message, jsonRPCCode)
}

func rejectionError(code string, status int, body []byte) protocol.ToolError {
	result := toolError(code, safeWorkspaceErrorMessage(status, body), protocol.ErrInvalidParams)
	var fields struct {
		Code        string `json:"code"`
		Hint        string `json:"hint"`
		Retryable   *bool  `json:"retryable"`
		Recoverable *bool  `json:"recoverable"`
		Error       *struct {
			Code        string `json:"code"`
			Hint        string `json:"hint"`
			Retryable   *bool  `json:"retryable"`
			Recoverable *bool  `json:"recoverable"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &fields) == nil {
		if fields.Error != nil {
			if fields.Error.Code != "" {
				fields.Code = fields.Error.Code
			}
			if fields.Error.Hint != "" {
				fields.Hint = fields.Error.Hint
			}
			if fields.Error.Retryable != nil {
				fields.Retryable = fields.Error.Retryable
			}
			if fields.Error.Recoverable != nil {
				fields.Recoverable = fields.Error.Recoverable
			}
		}
		result.WorkspaceCode = redaction.String(fields.Code)
		if fields.Hint != "" {
			result.Hint = redaction.String(fields.Hint)
		}
		if fields.Retryable != nil {
			v := *fields.Retryable
			result.Retryable = &v
		} else if fields.Recoverable != nil {
			v := *fields.Recoverable
			result.Retryable = &v
		}
	}
	return result
}

func safeWorkspaceErrorMessage(status int, body []byte) string {
	base := fmt.Sprintf("workspace returned HTTP %d", status)
	parsed, err := decodeResponseBody(body)
	if err != nil {
		safe := strings.TrimSpace(redaction.String(string(body)))
		if safe == "" || safe == redaction.RedactedEnv {
			return base
		}
		return base + ": " + safe
	}
	if m, ok := parsed.(map[string]any); ok {
		parts := make([]string, 0, 2)
		for _, key := range []string{"code", "error", "message"} {
			if value, ok := m[key]; ok {
				text := strings.TrimSpace(redaction.String(fmt.Sprint(value)))
				if text != "" {
					parts = append(parts, text)
				}
			}
			if len(parts) == 2 {
				break
			}
		}
		if len(parts) > 0 {
			return base + ": " + strings.Join(parts, ": ")
		}
	}
	return base
}

func toolError(code, message string, jsonRPCCode int) protocol.ToolError {
	return protocol.ToolError{Code: code, Message: redaction.String(message), JSONRPCCode: jsonRPCCode}
}
