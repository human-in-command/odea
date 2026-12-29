package delivery

import (
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type endCheckTestReply struct {
	Code     int    `json:"code"`
	Ask      bool   `json:"ask"`
	Question string `json:"question"`
}

func TestDeclarationBodyRemoteAndWorktreeRoot(t *testing.T) {
	// Worktree path differs from main repo root: both normalized remote and repo_root are sent.
	sig := contract.Signal{
		Tool:     "claude-code",
		Key:      "sess-wt",
		Cwd:      "/home/dev/alpha/.claude/worktrees/feat-1",
		RepoRoot: "/home/dev/alpha",
		Remote:   "https://alice:secret@forge.example.org:8443/team/alpha.git",
	}
	body := DeclarationBody(sig, "alpha", contract.System{}, nil)
	if body.Remote != "forge.example.org/team/alpha" {
		t.Fatalf("remote = %q, want normalized without credentials/port", body.Remote)
	}
	if body.RepoRoot != "/home/dev/alpha" {
		t.Fatalf("repo_root = %q, want /home/dev/alpha", body.RepoRoot)
	}

	// Main repository root equals cwd: repo_root is omitted as redundant, remote stays.
	mainSig := contract.Signal{
		Tool:     "claude-code",
		Key:      "sess-main",
		Cwd:      "/home/dev/alpha",
		RepoRoot: "/home/dev/alpha",
		Remote:   "git@forge.example.org:team/alpha.git",
	}
	mainBody := DeclarationBody(mainSig, "alpha", contract.System{}, nil)
	if mainBody.Remote != "forge.example.org/team/alpha" {
		t.Fatalf("main remote = %q", mainBody.Remote)
	}
	if mainBody.RepoRoot != "" {
		t.Fatalf("expected repo_root omitted when equal to cwd")
	}
}

func TestDeclareRecordsBaselineAndEndCheckFiresOnce(t *testing.T) {
	var calls []recordedCall
	mergedNow := false
	headCalls := 0

	call := func(method, path string, body any, _ time.Duration, session int64) (any, error) {
		calls = append(calls, recordedCall{method, path, body, session})
		switch path {
		case "/api/v3/sessions":
			return map[string]any{"session_id": 77, "code": "nefar", "wake_mode": "push"}, nil
		case "/api/v3/sessions/77/repository-end-check":
			return map[string]any{"ask": true, "question": "Does your work change what this repository does?"}, nil
		default:
			t.Fatalf("unexpected call: %s %s", method, path)
			return nil, nil
		}
	}

	w := NewWelcome(rawCall(call), fakeMachine{}, nil)
	w.Root = func(string) string { return "/home/dev/alpha" }
	w.Remote = func(string) string { return "forge.example.org/team/alpha" }
	w.Head = func(string) (string, string) {
		headCalls++
		return "main", "sha-initial"
	}
	w.Merged = func(cwd, branch, sha string) (bool, string, int) {
		if cwd != "/home/dev/alpha" || branch != "main" || sha != "sha-initial" {
			t.Fatalf("unexpected merged args: %q %q %q", cwd, branch, sha)
		}
		if !mergedNow {
			return false, "main", 0
		}
		return true, "main", 2
	}

	sig := contract.Signal{Tool: "claude-code", Key: "k-77", Cwd: "/home/dev/alpha/.claude/worktrees/lot2"}
	if _, err := w.Declare(sig, "alpha"); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	// Re-attaching must not overwrite the baseline or re-query Head.
	if _, err := w.Declare(sig, "alpha"); err != nil {
		t.Fatalf("re-Declare: %v", err)
	}
	if headCalls != 1 {
		t.Fatalf("Head called %d times, want 1", headCalls)
	}
	declBody, _ := calls[0].body.(DeclarationPayload)
	if declBody.Remote != "forge.example.org/team/alpha" {
		t.Fatalf("declared remote = %q", declBody.Remote)
	}
	if declBody.RepoRoot != "/home/dev/alpha" {
		t.Fatalf("declared repo_root = %q", declBody.RepoRoot)
	}

	// Before merge: EndCheck makes zero HTTP calls.
	before := len(calls)
	var rep endCheckTestReply
	decodeTestJSON(t, w.EndCheck(map[string]any{"key": "k-77"}, 0, false), &rep)
	if rep.Ask || len(calls) != before {
		t.Fatalf("before merge: rep=%+v calls=%d->%d", rep, before, len(calls))
	}

	// After merge on main: EndCheck calls repository-end-check once and returns the question.
	mergedNow = true
	var repAfter endCheckTestReply
	decodeTestJSON(t, w.EndCheck(map[string]any{"key": "k-77"}, 0, false), &repAfter)
	if !repAfter.Ask || repAfter.Question == "" {
		t.Fatalf("after merge: rep=%+v", repAfter)
	}
	if len(calls) != before+1 || calls[len(calls)-1].path != "/api/v3/sessions/77/repository-end-check" {
		t.Fatalf("expected one end-check HTTP call, got %+v", calls[before:])
	}

	// Second EndCheck for the same session makes zero HTTP calls (at most once).
	afterFirst := len(calls)
	var rep2 endCheckTestReply
	decodeTestJSON(t, w.EndCheck(map[string]any{"key": "k-77"}, 0, false), &rep2)
	if rep2.Ask || len(calls) != afterFirst {
		t.Fatalf("second end-check must be a no-op: rep=%+v", rep2)
	}
}
