// Ephemeral task worker CLI support: --output-schema loading/validation and
// `odea deliver` (POST /api/v3/sessions/me/deliver).
package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
)

// OutputSchemaMaxBytes matches the server's TaskContractMaxBytes limit (32 KiB).
const OutputSchemaMaxBytes = 32 * 1024

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// ResolveOutputSchema loads an inline JSON Schema string or @path/to/schema.json
// file, validates its JSON syntax and object shape locally before any HTTP call,
// and returns the raw JSON object alongside a normalized argument value (with
// @file resolved to an absolute path when cwd is provided).
func ResolveOutputSchema(raw, cwd string) (json.RawMessage, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", usage(
			"--output-schema cannot be empty",
			"provide an inline JSON Schema object or @path/to/schema.json",
		)
	}

	var data []byte
	normalized := trimmed
	if strings.HasPrefix(trimmed, "@") {
		filePath := strings.TrimSpace(trimmed[1:])
		if filePath == "" {
			return nil, "", usage(
				"--output-schema @file requires a file path",
				"odea spawn ... --output-schema @path/to/schema.json",
			)
		}
		resolved := filePath
		if cwd != "" {
			resolved = AbsolutePath(filePath, cwd)
		}
		b, err := os.ReadFile(resolved)
		if err != nil {
			return nil, "", usage(
				fmt.Sprintf("--output-schema: cannot read %s: %v", filePath, err),
				"check the schema file path and permissions",
			)
		}
		data = bytes.TrimSpace(bytes.TrimPrefix(b, utf8BOM))
		normalized = "@" + resolved
	} else {
		data = bytes.TrimSpace(bytes.TrimPrefix([]byte(trimmed), utf8BOM))
	}

	if len(data) == 0 {
		return nil, "", usage(
			"--output-schema is empty",
			"provide a valid JSON Schema object (e.g. '{\"type\":\"object\"}')",
		)
	}
	if len(data) > OutputSchemaMaxBytes {
		return nil, "", usage(
			fmt.Sprintf("--output-schema exceeds %d bytes (got %d)", OutputSchemaMaxBytes, len(data)),
			"provide a compact JSON Schema object",
		)
	}
	if !json.Valid(data) {
		return nil, "", usage(
			"--output-schema is not valid JSON",
			"fix the JSON syntax and retry (e.g. '{\"type\":\"object\",\"required\":[\"summary\"]}')",
		)
	}
	if data[0] != '{' {
		return nil, "", usage(
			"--output-schema must be a JSON object",
			"provide a JSON Schema object starting with '{' (e.g. '{\"type\":\"object\"}')",
		)
	}
	return json.RawMessage(data), normalized, nil
}

// FormatDeliverConflict formats a 409 Conflict refusal returned by
// POST /api/v3/sessions/me/deliver so the worker clearly sees why the payload
// was rejected and what to do before retrying.
func FormatDeliverConflict(e *api.Refusal) string {
	why := strings.TrimSpace(e.Why())
	if why == "" {
		why = fmt.Sprintf("HTTP %d", e.Code)
	}
	what := strings.TrimSpace(e.WhatToDo())
	name := e.ErrorName
	if name == "" {
		name = "conflict"
	}
	msg := fmt.Sprintf("409 Conflict (%s): %s", name, why)
	if what != "" {
		msg += "\nwhat_to_do: " + what
	}
	return msg
}

type deliverRequest struct {
	Blocked  string          `json:"blocked,omitempty"`
	Output   json.RawMessage `json:"output,omitempty"`
	ThreadID *int64          `json:"thread_id,omitempty"`
	Summary  string          `json:"summary,omitempty"`
}

type deliverResponse struct {
	Status              jsonStr `json:"status"`
	MessageID           jsonID  `json:"message_id"`
	ThreadID            jsonID  `json:"thread_id"`
	TerminationActionID jsonID  `json:"termination_action_id"`
}

func (g *Operations) deliver(a A, text *string) (Output, error) {
	inlineRaw := strings.TrimSpace(a.String("payload"))
	stdinRaw := ""
	if text != nil {
		stdinRaw = strings.TrimSpace(*text)
	}
	blockedRaw := strings.TrimSpace(a.String("blocked"))

	hasInline := inlineRaw != ""
	hasStdin := stdinRaw != ""
	hasBlocked := blockedRaw != ""

	if hasBlocked && (hasInline || hasStdin) {
		return Output{}, usage(
			"provide either a JSON payload (--json or standard input) or --blocked, not both",
			"odea deliver --json '{...}' | odea deliver <<'EOF' ... EOF | odea deliver --blocked \"<reason>\"",
		)
	}
	if hasInline && hasStdin {
		return Output{}, usage(
			"provide either --json or standard input, not both",
			"odea deliver --json '{...}' or odea deliver <<'EOF' ... EOF",
		)
	}
	if !hasBlocked && !hasInline && !hasStdin {
		return Output{}, usage(
			"provide a JSON payload (--json or standard input) or --blocked \"<reason>\"",
			"odea deliver --json '{...}' | odea deliver <<'EOF' ... EOF | odea deliver --blocked \"<reason>\"",
		)
	}

	var body deliverRequest
	if hasBlocked {
		body.Blocked = blockedRaw
	} else {
		raw := inlineRaw
		if !hasInline {
			raw = stdinRaw
		}
		data := bytes.TrimSpace(bytes.TrimPrefix([]byte(raw), utf8BOM))
		if !json.Valid(data) {
			return Output{}, usage(
				"delivery payload is not valid JSON",
				"fix the JSON syntax and retry (odea deliver --json '{...}' or via standard input)",
			)
		}
		body.Output = json.RawMessage(data)
	}

	if a.Bool("thread") {
		body.ThreadID = strictArgInt64Ptr(a.Any("thread"))
	}
	if summary := strings.TrimSpace(a.String("summary")); summary != "" {
		body.Summary = summary
	}

	rawResp, err := g.callTyped("POST", "/api/v3/sessions/me/deliver", body)
	if err != nil {
		var ra *api.Refusal
		if errors.As(err, &ra) && ra.Code == http.StatusConflict {
			return Output{Code: grammar.REFUSAL, Text: FormatDeliverConflict(ra), Raw: ra.PyBody}, nil
		}
		return Output{}, err
	}
	res, raw, err := decodeReply[deliverResponse](rawResp)
	if err != nil {
		return Output{}, err
	}

	status := res.Status.Val
	if status == "" {
		status = "delivered"
	}
	out := "ok " + status
	if res.MessageID.Truthy() {
		out += " #" + res.MessageID.String()
	}
	if res.ThreadID.Truthy() {
		out += " · thread " + res.ThreadID.String()
	}
	if res.TerminationActionID.Truthy() {
		out += " · termination requested (action " + res.TerminationActionID.String() + ")"
	}
	return Output{Text: out, Raw: raw}, nil
}
