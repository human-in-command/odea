package operations

import (
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

func TestFileTypedForms(t *testing.T) {
	ops, _ := fakeOperations(nil, nil)
	_, err := ops.fileCmd(A{"target": grammar.Str("download"), "args": grammar.StrList("35", "42")}, nil)
	var localErr *local.LocalRefusal
	if !errors.As(err, &localErr) || localErr.Why != "unknown file action download" || localErr.WhatToDo != "odea file 35 42 [--to <path>]" {
		t.Errorf("file download 35 42 : %v", err)
	}

	_, err = ops.fileCmd(A{"target": grammar.Str("download"), "args": grammar.StrList("x", "y")}, nil)
	if !errors.As(err, &localErr) || localErr.WhatToDo != "odea file <thread> <n> [--to <path>]" {
		t.Errorf("file download x y : %v", err)
	}

	ops, seen := fakeOperations(apiv3.AttachmentArchiveResponse{Name: "plan.pdf"}, nil)
	out, err := ops.fileCmd(A{"target": grammar.Str("archive"), "args": grammar.StrList("#35", "#42")}, nil)
	if err != nil {
		t.Fatalf("file archive #35 #42 : %v", err)
	}
	if out.Text != "file \"plan.pdf\" archived" {
		t.Errorf("file archive #35 #42 : %q", out.Text)
	}
	if len(*seen) != 1 || (*seen)[0].method != "POST" || (*seen)[0].path != "/api/v3/threads/35/attachments/42/archive" {
		t.Errorf("file archive #35 #42 : calls %+v", *seen)
	}
}

func TestNumberWord(t *testing.T) {
	for word, want := range map[string]string{"#35": "35", "35": "35", "#": "#", "#x": "#x", "#-3": "#-3", "#+3": "#+3", "download": "download"} {
		if got := numberWord(word); got != want {
			t.Errorf("numberWord(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestReactUnknownLabelKeepsTheServerSuggestion(t *testing.T) {
	serverRefusal := api.NewRefusal(422, wireBody{
		"error":      "invalid_field",
		"why":        "Invalid reaction \"valid\": expected a single Unicode emoji or known label shortcut.",
		"what_to_do": "Provide a single Unicode emoji, or the label \"approved\" — the closest known one.",
	})
	ops, _ := fakeOperations(nil, serverRefusal)
	_, err := ops.react(A{"thread": grammar.Int64(253), "message": grammar.Int64(14366), "reaction": grammar.Str("valid")}, nil)
	var refusal *api.Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("refusal expected, got %v", err)
	}
	if line := AgoraRefusal(refusal); !strings.Contains(line, "refusal invalid_field:") || !strings.Contains(line, "\"approved\"") {
		t.Errorf("refusal line: %q", line)
	}
}

func TestReactExampleLabelIsInTheArgumentHelp(t *testing.T) {
	gram, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	cmd := gram.Command("react")
	for _, a := range cmd.Args {
		if a.Name == "reaction" && !strings.Contains(a.Help, "approved ✅") {
			t.Errorf("the <reaction> help does not list approved ✅: %q", a.Help)
		}
	}
	if !strings.Contains(cmd.Example, " approved ") {
		t.Errorf("the react example does not use approved: %q", cmd.Example)
	}
}
