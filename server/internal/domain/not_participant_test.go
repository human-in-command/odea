package domain

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

var notParticipantRemedies = []struct {
	name, state, access, want string
}{
	{"open free", ThreadStateOpen, ThreadAccessFree,
		"Enter with `odea join 7 \"<why>\"`, then retry."},
	{"open invitation", ThreadStateOpen, ThreadAccessInvitation,
		"Ask to enter with `odea request-join 7 \"<why>\"`; its creator decides."},
	{"closed free", ThreadStateClosed, ThreadAccessFree,
		"The thread is closed: enter with `odea join 7 \"<why>\"`, then reopen it with `odea reopen 7 \"<why>\"`."},
	{"closed invitation", ThreadStateClosed, ThreadAccessInvitation,
		"The thread is closed and takes no entry request: ask one of its participants to run `odea reopen 7 \"<why>\"`, then run `odea request-join 7 \"<why>\"`."},
	{"archived free", ThreadStateArchived, ThreadAccessFree,
		"The thread is archived and takes no new participant: open a new one with `odea open <subject>`."},
	{"archived invitation", ThreadStateArchived, ThreadAccessInvitation,
		"The thread is archived and takes no new participant: open a new one with `odea open <subject>`."},
}

func TestRefuseNotParticipant(t *testing.T) {
	t.Parallel()
	missing := NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
	reach := []struct {
		name, scope, visibility string
		admitted, refused       bool
	}{
		{"personal", ThreadScopePersonal, "team", true, true},
		{"team", ThreadScopeTeam, "team", true, true},
		{"team for participants", ThreadScopeTeam, "participants", true, false},
		{"personal not admitted", ThreadScopePersonal, "team", false, false},
		{"team not admitted", ThreadScopeTeam, "team", false, false},
	}
	for _, tc := range notParticipantRemedies {
		for _, r := range reach {
			got := RefuseNotParticipant(OutsideThread{
				ID: 7, State: tc.state, Access: tc.access,
				Scope: r.scope, TeamVisibility: r.visibility, Admitted: r.admitted,
			}, missing)
			if !r.refused {
				if got != missing {
					t.Errorf("%s, %s: got %v, want the missing thread answer", tc.name, r.name, got)
				}
				continue
			}
			if got.HTTPStatus() != 403 || got.Code != apiv3.CodeNotParticipant ||
				got.Why != "You are not a participant of thread 7." || got.WhatToDo != tc.want {
				t.Errorf("%s, %s: got %d/%s %q %q, want %q", tc.name, r.name, got.HTTPStatus(), got.Code, got.Why, got.WhatToDo, tc.want)
			}
		}
	}
}

func TestTheRemedyFollowsWhoDecidesAndWhoThePlanNames(t *testing.T) {
	t.Parallel()
	thread := OutsideThread{ID: 7, State: ThreadStateOpen, Scope: ThreadScopePersonal, Access: ThreadAccessInvitation, Admitted: true, IsAuthorless: true}
	if got := RefuseNotParticipant(thread, nil).WhatToDo; got != "Ask to enter with `odea request-join 7 \"<why>\"`; its owner decides." {
		t.Errorf("without an author: %q", got)
	}
	thread.LetsIn = true
	if got := RefuseNotParticipant(thread, nil).WhatToDo; got != "Enter with `odea join 7 \"<why>\"`, then retry." {
		t.Errorf("named by the plan: %q", got)
	}
}

func TestNotParticipantCommandsExist(t *testing.T) {
	t.Parallel()
	known := map[string]bool{}
	files, err := filepath.Glob("../../../connector/grammar/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("grammar files: %v %v", files, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var part struct {
			Commands []struct {
				Name string `json:"name"`
			} `json:"commands"`
		}
		if err := json.Unmarshal(raw, &part); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, c := range part.Commands {
			known[c.Name] = true
		}
	}
	command := regexp.MustCompile("`odea ([a-z-]+)[^`]*`")
	for _, tc := range notParticipantRemedies {
		found := command.FindAllStringSubmatch(tc.want, -1)
		if len(found) == 0 {
			t.Errorf("%s: no command in %q", tc.name, tc.want)
		}
		for _, m := range found {
			if !known[m[1]] {
				t.Errorf("%s: `odea %s` is not in the grammar", tc.name, m[1])
			}
		}
	}
}

func TestNotParticipantHasOneSource(t *testing.T) {
	t.Parallel()
	var sources []string
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), "CodeNotParticipant") {
			sources = append(sources, filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(sources); got != "[../domain/not_participant.go]" {
		t.Errorf("not_participant is built in %s", got)
	}
}
