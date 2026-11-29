package server

import "strings"

type errorMetadata struct {
	Recoverable bool
	Hint        string
}

var defaultErrorMetadata = map[string]errorMetadata{
	"outcome_unknown":            {Recoverable: false, Hint: "Read current state before submitting another mutation. Do not retry a move if the card is already in the requested column."},
	"busy":                       {Recoverable: true, Hint: "Wait for Retry-After, refresh the concurrency token, and retry."},
	"auth_admin_required":        {Recoverable: false, Hint: "A human must explicitly grant this agent administration access through Access or auth admins grant."},
	"human_required":             {Recoverable: false, Hint: "This action requires the human's own credentials."},
	"host_self_revoke":           {Recoverable: false, Hint: "Ask a human or an auth-admin on another host to revoke this host."},
	"forbidden":                  {Recoverable: false, Hint: "These credentials were accepted but lack access to this resource. Confirm the acting principal, or ask a workspace admin for access."},
	"authorization_denied":       {Recoverable: false, Hint: "These credentials were accepted but lack access to this resource. Confirm the acting principal, or ask a workspace admin for access."},
	"access_denied":              {Recoverable: false, Hint: "Verify the deployment mode and endpoint access policy, then retry with the required auth context."},
	"actor_exists":               {Recoverable: true, Hint: "Use a different actor id or read existing actors before retrying."},
	"actor_registry_unavailable": {Recoverable: false, Hint: "Actor registry is unavailable; retry later or escalate to operator."},
	"agent_revoked":              {Recoverable: false, Hint: "This agent identity is permanently revoked. Ask a workspace auth-admin to review host enrollment and choose an unused agent name if you need another identity."},
	"ask_body_invalid":           {Recoverable: true, Hint: "Provide event.payload.body as a Markdown string and retry."},
	"ask_title_invalid":          {Recoverable: true, Hint: "Use a non-empty one-line title and move detail into payload.body, then retry."},
	"ask_title_too_long":         {Recoverable: true, Hint: "Shorten the title to at most 160 characters and move detail into payload.body, then retry."},
	"auth_unavailable":           {Recoverable: false, Hint: "Authentication is not configured on this core instance; retry later or escalate to operator."},
	"auth_required":              {Recoverable: true, Hint: "Attach a valid Bearer token and retry."},
	"cli_outdated":               {Recoverable: true, Hint: "Upgrade CLI to the minimum compatible version exposed by `/meta/handshake`."},
	"conflict":                   {Recoverable: true, Hint: "Reload current state and retry with a fresh concurrency token."},
	"dev_actor_mode_required":    {Recoverable: true, Hint: "This endpoint is disabled outside dedicated development/test builds."},
	"invalid_json":               {Recoverable: true, Hint: "Provide valid JSON request body and retry."},
	"invalid_markdown":           {Recoverable: true, Hint: "Remove unsupported control characters or split extremely long markdown lines before retrying."},
	"invalid_request":            {Recoverable: true, Hint: "Fix request shape/fields and retry."},
	"invalid_token":              {Recoverable: true, Hint: "Refresh or rotate credentials, then retry."},
	"key_mismatch":               {Recoverable: true, Hint: "Rotate key material and retry token exchange."},
	"last_active_principal":      {Recoverable: true, Hint: "Retry with `allow_human_lockout=true` and a non-empty `human_lockout_reason` only for explicit break-glass recovery; it can leave the workspace inaccessible."},
	"meta_unavailable":           {Recoverable: false, Hint: "Generated command metadata is unavailable; retry later or escalate."},
	"method_not_allowed":         {Recoverable: true, Hint: "Use the HTTP method documented for this endpoint."},
	"not_found":                  {Recoverable: true, Hint: "Verify the target resource exists and retry."},
	"not_open":                   {Recoverable: false, Hint: "This ask is no longer open. Refresh Decide."},
	"primitives_unavailable":     {Recoverable: false, Hint: "Primitive store is unavailable; retry later or escalate."},
	"rate_limited":               {Recoverable: true, Hint: "Retry after the advertised backoff or reduce request rate."},
	"schema_unavailable":         {Recoverable: false, Hint: "Schema subsystem is unavailable; retry later or escalate."},
	"storage_unavailable":        {Recoverable: true, Hint: "Retry after core storage health recovers."},
	"request_too_large":          {Recoverable: true, Hint: "Reduce request size or split the upload before retrying."},
	"quota_exceeded":             {Recoverable: false, Hint: "Remove content or raise the configured workspace limit."},
	"workspace_read_only":        {Recoverable: true, Hint: "Remove content to get back under quota or wait for operators to restore read/write access."},
	"stream_unavailable":         {Recoverable: false, Hint: "Streaming is unavailable on this core instance; use polling endpoints."},
	"unknown_actor_id":           {Recoverable: true, Hint: "Register/select a valid actor id before mutating state."},
	"username_taken":             {Recoverable: true, Hint: "Use a different username and retry registration/update."},
	"internal_error":             {Recoverable: false, Hint: "Retry once; if it persists, escalate with logs and request context."},
}

func errorPayload(code string, message string) map[string]any {
	code = strings.TrimSpace(code)
	message = strings.TrimSpace(message)
	if message == "" {
		message = "request failed"
	}
	metadata, ok := defaultErrorMetadata[code]
	if !ok {
		metadata = errorMetadata{
			Recoverable: false,
			Hint:        "Review error details and endpoint usage, then retry if appropriate.",
		}
	}
	return map[string]any{
		"code":        code,
		"message":     message,
		"recoverable": metadata.Recoverable,
		"hint":        metadata.Hint,
	}
}
