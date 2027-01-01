package domain

import "testing"

func TestSessionRepoNameAndIsolationAcrossSameToolSessions(t *testing.T) {
	if got := SessionRepoName("/home/alice/projects/agora/", "tactique"); got != "agora" {
		t.Fatalf("SessionRepoName(agora) = %q, want agora", got)
	}
	if got := SessionRepoName(`C:\Users\dev\repos\assistant\`, "tactique"); got != "assistant" {
		t.Fatalf("SessionRepoName(windows) = %q, want assistant", got)
	}
	if got := SessionRepoName("", "fallback-repo"); got != "fallback-repo" {
		t.Fatalf("SessionRepoName(empty) = %q, want fallback-repo", got)
	}

	// The shared agentRepo can be overwritten by another project, so session CWDs are authoritative.
	agoraPaths := []string{"/home/alice/projects/agora"}
	tactiquePaths := []string{"/home/alice/projects/tactique"}

	if !AgentMatchesRepository("tactique", []string{"/home/alice/projects/agora"}, "agora", agoraPaths) {
		t.Fatal("session in agora CWD must match agora repository")
	}
	if AgentMatchesRepository("tactique", []string{"/home/alice/projects/agora"}, "tactique", tactiquePaths) {
		t.Fatal("session in agora CWD must NOT match tactique just because shared agentRepo is tactique")
	}
	if !AgentMatchesRepository("tactique", nil, "tactique", tactiquePaths) {
		t.Fatal("when no session CWD exists, fallback to agentRepo must still match")
	}

	// With declared presence paths, a different folder with the same basename (e.g. /tmp/agora) must not match.
	// AgentMatchesRepository gates sheet write and verify permissions in sessionMatchesRepo.
	if AgentMatchesRepository("agora", []string{"/tmp/agora"}, "agora", agoraPaths) {
		t.Fatal("session in /tmp/agora must NOT match agora when presence paths are declared")
	}
	if !AgentMatchesRepository("tactique", []string{"/home/alice/projects/assistant"}, "perso/assistant", nil) {
		t.Fatal("session in assistant CWD must match perso/assistant when no presence paths are declared")
	}
	if AgentMatchesRepository("assistant", []string{"/home/alice/projects/agora"}, "perso/assistant", nil) {
		t.Fatal("session in agora CWD must NOT match perso/assistant via shared agentRepo")
	}
}
