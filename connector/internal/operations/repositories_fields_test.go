package operations

import (
	"encoding/json"
	"errors"
	"odea/connector/internal/grammar"
	"strings"
	"testing"

	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

func strptr(value string) *string { return &value }

// sheetWriteSampleBody builds a valid sheet body from the accepted field list:
// every field needs a sample and no sample may name a non-sheet field, so the
// test follows the list instead of a hardcoded copy.
func sheetWriteSampleBody(t *testing.T) wireBody {
	t.Helper()
	samples := wireBody{
		"base_version":      int64(2),
		"title":             "Alpha",
		"mission":           "Serve users.",
		"purpose":           "Why it exists.",
		"what_to_ask":       []string{"one"},
		"responsibilities":  "Responsible.",
		"out_of_scope":      []string{"firewall"},
		"status":            "active",
		"references":        []any{wireBody{"topic": "t", "target_display_name": "other"}},
		"project_key":       "ALPHA",
		"reason":            "because",
		"remote":            "https://example.test/a.git",
		"display_name":      "personal/alpha",
		"lasting_knowledge": "Decisions: docs/decisions.",
	}
	body := make(wireBody, len(apiv3.SheetWriteFields))
	for _, field := range apiv3.SheetWriteFields {
		value, ok := samples[field]
		if !ok {
			t.Fatalf("no sample value for accepted sheet field %q", field)
		}
		body[field] = value
	}
	for field := range samples {
		if _, ok := body[field]; !ok {
			t.Fatalf("sample value for non-sheet field %q", field)
		}
	}
	return body
}

func sheetOps(t *testing.T, project any, writeResponse any, writes *int) *Operations {
	t.Helper()
	return testOps(t, func(method, path string, body any) (any, error) {
		switch {
		case method == "GET" && (strings.HasPrefix(path, "/api/v3/projects/by-name") || strings.HasPrefix(path, "/api/v3/projects/")):
			if project == nil {
				return nil, errors.New("not found")
			}
			return project, nil
		case method == "POST" && path == "/api/v3/projects":
			*writes++
			return pyjson.O("id", int64(9), "display_name", "missing/project", "current_version", int64(1)), nil
		case method == "PUT" && strings.HasPrefix(path, "/api/v3/projects/") && strings.HasSuffix(path, "/sheet"):
			*writes++
			return writeResponse, nil
		case method == "POST" && strings.HasSuffix(path, "/sheet/check"):
			*writes++
			return writeResponse, nil
		default:
			t.Fatalf("unexpected call: %s %s", method, path)
			return nil, nil
		}
	})
}

func TestProjectsRefusesUnknownSheetFieldWithoutWriting(t *testing.T) {
	project := pyjson.O(
		"id", int64(7),
		"display_name", "personal/alpha",
		"current_version", int64(2),
		"sheet", pyjson.O("title", "Alpha", "mission", "Serve users."),
	)
	tests := []struct {
		name string
		args A
		text *string
		want string
	}{
		{"check alone", A{"operation": grammar.Str("check"), "target": grammar.Str("personal/alpha")}, strptr(`{"no_such_field":1}`), "no_such_field"},
		{"edit alone", A{"operation": grammar.Str("edit"), "target": grammar.Str("personal/alpha"), "title": grammar.Str("New")}, strptr(`{"no_such_field":1}`), "no_such_field"},
		{"describe alone", A{"operation": grammar.Str("describe"), "target": grammar.Str("personal/alpha")}, strptr(`{"no_such_field":1}`), "no_such_field"},
		{"known elsewhere", A{"operation": grammar.Str("edit"), "target": grammar.Str("personal/alpha"), "title": grammar.Str("New")}, strptr(`{"context_tags":["work"]}`), "context_tags"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var writes int
			ops := sheetOps(t, project, pyjson.O("ok", true), &writes)
			_, err := ops.projects(tt.args, tt.text)
			if err == nil {
				t.Fatalf("want a refusal, got nil")
			}
			var refusal *local.LocalRefusal
			if !errors.As(err, &refusal) {
				t.Fatalf("want *local.LocalRefusal, got %T: %v", err, err)
			}
			if !strings.Contains(refusal.Why, tt.want) {
				t.Errorf("why = %q, want it to name %q", refusal.Why, tt.want)
			}
			if tt.want == "context_tags" && !strings.Contains(refusal.Why, "changed elsewhere") {
				t.Errorf("why = %q, want it to say where the field changes", refusal.Why)
			}
			if !strings.HasPrefix(refusal.WhatToDo, "accepted sheet fields: ") {
				t.Errorf("what_to_do = %q, want it to list accepted fields", refusal.WhatToDo)
			}
			for _, field := range apiv3.SheetWriteFields {
				if !strings.Contains(refusal.WhatToDo, field) {
					t.Errorf("what_to_do = %q, want accepted field %q", refusal.WhatToDo, field)
				}
			}
			if writes != 0 {
				t.Errorf("%d writes, want 0", writes)
			}
		})
	}
}

func TestProjectsDescribeRefusesUnknownFieldBeforeCreating(t *testing.T) {
	var creates, writes int
	ops := testOps(t, func(method, path string, body any) (any, error) {
		switch {
		case method == "GET" && strings.HasPrefix(path, "/api/v3/projects/by-name"):
			return nil, errors.New("not found")
		case method == "POST" && path == "/api/v3/projects":
			creates++
			return pyjson.O("id", int64(9), "display_name", "missing/project"), nil
		case method == "PUT" && strings.HasPrefix(path, "/api/v3/projects/") && strings.HasSuffix(path, "/sheet"):
			writes++
			return pyjson.O("id", int64(9), "display_name", "missing/project", "current_version", int64(1)), nil
		default:
			t.Fatalf("unexpected call: %s %s", method, path)
			return nil, nil
		}
	})
	_, err := ops.projects(A{"operation": grammar.Str("describe"), "target": grammar.Str("missing/project")}, strptr(`{"no_such_field":1}`))
	if err == nil {
		t.Fatal("want a refusal, got nil")
	}
	if creates != 0 || writes != 0 {
		t.Fatalf("create=%d writes=%d, want 0", creates, writes)
	}
}

func TestProjectsDescribeCreatesThenWritesValidSheet(t *testing.T) {
	var creates, puts int
	var createBody struct {
		DisplayName laxString `json:"display_name"`
	}
	var putBody struct {
		Remote      laxString `json:"remote"`
		BaseVersion strictInt `json:"base_version"`
		DisplayName laxString `json:"display_name"`
	}
	ops := testOps(t, func(method, path string, body any) (any, error) {
		switch {
		case method == "GET" && strings.HasPrefix(path, "/api/v3/projects/by-name"):
			return nil, errors.New("not found")
		case method == "POST" && path == "/api/v3/projects":
			creates++
			_ = decodeRawJSON(rawBytesOf(body), &createBody)
			return pyjson.O("id", int64(9), "display_name", "missing/project"), nil
		case method == "PUT" && strings.HasPrefix(path, "/api/v3/projects/") && strings.HasSuffix(path, "/sheet"):
			puts++
			_ = decodeRawJSON(rawBytesOf(body), &putBody)
			return pyjson.O("id", int64(9), "display_name", "missing/project", "current_version", int64(1)), nil
		default:
			t.Fatalf("unexpected call: %s %s", method, path)
			return nil, nil
		}
	})
	text := `{"title":"New project","mission":"Serve users."}`
	out, err := ops.projects(A{
		"operation": grammar.Str("describe"),
		"target":    grammar.Str("missing/project"),
		"remote":    grammar.Str("https://example.test/new.git")}, &text)
	if err != nil {
		t.Fatalf("valid describe failed: %v", err)
	}
	if creates != 1 || puts != 1 {
		t.Fatalf("creates=%d puts=%d, want 1 and 1", creates, puts)
	}
	if got := createBody.DisplayName.String(); got != "missing/project" {
		t.Errorf("create display_name = %q, want %q", got, "missing/project")
	}
	if got := putBody.Remote.String(); got != "https://example.test/new.git" {
		t.Errorf("PUT remote = %q, want %q", got, "https://example.test/new.git")
	}
	if got, ok := putBody.BaseVersion.Int64(); !ok || got != 0 {
		t.Errorf("PUT base_version = %d (ok=%v), want 0", got, ok)
	}
	if got := putBody.DisplayName.String(); got != "missing/project" {
		t.Errorf("PUT display_name = %q, want %q", got, "missing/project")
	}
	if want := "ok project #9 missing/project · v1"; out.Text != want {
		t.Errorf("output = %q, want %q", out.Text, want)
	}
}

func TestProjectsSheetCheckAcceptsEveryKnownField(t *testing.T) {
	project := pyjson.O(
		"id", int64(7),
		"display_name", "personal/alpha",
		"current_version", int64(2),
		"sheet", pyjson.O("title", "Alpha", "mission", "Serve users."),
	)
	var sent *pyjson.Object
	var writes int
	ops := testOps(t, func(method, path string, body any) (any, error) {
		switch {
		case method == "GET" && strings.HasPrefix(path, "/api/v3/projects/by-name"):
			return project, nil
		case method == "POST" && strings.HasSuffix(path, "/sheet/check"):
			writes++
			sent = asBody(body)
			return pyjson.O("ok", true), nil
		default:
			t.Fatalf("unexpected call: %s %s", method, path)
			return nil, nil
		}
	})
	payload, err := json.Marshal(sheetWriteSampleBody(t))
	if err != nil {
		t.Fatalf("marshal valid sheet: %v", err)
	}
	text := string(payload)
	out, err := ops.projects(A{"operation": grammar.Str("check"), "target": grammar.Str("personal/alpha")}, &text)
	if err != nil {
		t.Fatalf("a valid sheet was refused: %v", err)
	}
	if !strings.Contains(out.Text, "ok pre-flight passed") {
		t.Fatalf("unexpected output: %s", out.Text)
	}
	if writes != 1 {
		t.Fatalf("%d check writes, want 1", writes)
	}
	if sent == nil {
		t.Fatal("no check body was sent")
	}
	for _, field := range apiv3.SheetWriteFields {
		if !sent.Has(field) {
			t.Errorf("sent body is missing accepted field %q", field)
		}
	}
}

func TestProjectsLastingOptionWritesClearsAndLeavesAlone(t *testing.T) {
	project := pyjson.O(
		"id", int64(7),
		"display_name", "personal/alpha",
		"current_version", int64(2),
		"sheet", pyjson.O("title", "Alpha", "mission", "Serve users.", "lasting_knowledge", "docs/adr"),
	)
	tests := []struct {
		name   string
		option A
		want   any
		sent   bool
	}{
		{"absent", A{"title": grammar.Str("New")}, nil, false},
		{"given", A{"lasting": grammar.Str("docs/decisions")}, "docs/decisions", true},
		{"empty", A{"lasting": grammar.Str("")}, "", true},
	}
	for _, operation := range []string{"edit", "describe"} {
		for _, tt := range tests {
			t.Run(operation+" "+tt.name, func(t *testing.T) {
				var sent *pyjson.Object
				ops := testOps(t, func(method, path string, body any) (any, error) {
					if method == "PUT" {
						sent = asBody(body)
					}
					return project, nil
				})
				args := A{"operation": grammar.Str(operation), "target": grammar.Str("personal/alpha")}
				for key, value := range tt.option {
					args[key] = value
				}
				if _, err := ops.projects(args, nil); err != nil {
					t.Fatalf("%s failed: %v", operation, err)
				}
				if sent == nil || sent.Has("lasting_knowledge") != tt.sent {
					t.Fatalf("lasting_knowledge sent = %v, want %v", sent != nil && sent.Has("lasting_knowledge"), tt.sent)
				}
				if got := sent.Get("lasting_knowledge"); tt.sent && got != tt.want {
					t.Errorf("lasting_knowledge = %v, want %q", got, tt.want)
				}
			})
		}
	}
}

func TestProjectsShowPrintsLastingKnowledge(t *testing.T) {
	project := pyjson.O(
		"id", int64(7),
		"display_name", "personal/alpha",
		"sheet", pyjson.O("title", "Alpha", "lasting_knowledge", "docs/adr"),
	)
	ops := testOps(t, func(method, path string, body any) (any, error) { return project, nil })
	out, err := ops.projects(A{"operation": grammar.Str("show"), "target": grammar.Str("personal/alpha")}, nil)
	if err != nil {
		t.Fatalf("show failed: %v", err)
	}
	if want := "lasting decisions and tasks: docs/adr"; !strings.Contains(out.Text, want) {
		t.Errorf("output = %q, want it to contain %q", out.Text, want)
	}
}
