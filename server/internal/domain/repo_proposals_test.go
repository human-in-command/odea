package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestRepoProposalClosedTypes(t *testing.T) {
	t.Parallel()
	for _, s := range AllRepoProposalStatuses() {
		if !s.Valid() {
			t.Fatalf("status %q should be valid", s)
		}
	}
	if RepoProposalStatus("other").Valid() {
		t.Fatal("unexpected valid status")
	}
	for _, s := range AllRepoProposalStates() {
		if !s.Valid() {
			t.Fatalf("state %q should be valid", s)
		}
	}
	if RepoProposalState("excluded").Valid() {
		t.Fatal("excluded should not be a valid proposal response state")
	}
}

func TestValidateProposeRepoActor(t *testing.T) {
	t.Parallel()

	if ref := ValidateProposeRepoActor(Actor{}); ref == nil || ref.Status != 401 || ref.Code != apiv3.CodeAccessDenied {
		t.Fatalf("anonymous actor got %+v, want 401 access_denied", ref)
	}
	cases := []struct {
		name  string
		actor Actor
	}{
		{"machine only", Actor{Kind: ActorMachine, UserID: 1, MachineID: 2}},
		{"operator", Actor{Kind: ActorOperator, UserID: 1}},
		{"gateway kind", Actor{Kind: ActorGateway, UserID: 1, GatewayID: 5}},
		{"session with gateway id", Actor{Kind: ActorSession, UserID: 1, SessionID: 10, GatewayID: 5}},
		{"session with guest agent type", Actor{Kind: ActorSession, UserID: 1, SessionID: 10, AgentType: "guest"}},
		{"session with gateway agent type", Actor{Kind: ActorSession, UserID: 1, SessionID: 10, AgentType: "gateway"}},
		{"session missing ids", Actor{Kind: ActorSession, UserID: 0, SessionID: 10}},
	}
	for _, tc := range cases {
		if ref := ValidateProposeRepoActor(tc.actor); ref == nil || ref.Status != 403 || ref.Code != apiv3.CodeAccessDenied {
			t.Fatalf("%s: got %+v, want 403 access_denied", tc.name, ref)
		}
	}
	okActor := Actor{Kind: ActorSession, UserID: 1, MachineID: 2, SessionID: 10, AgentType: "claude-code"}
	if ref := ValidateProposeRepoActor(okActor); ref != nil {
		t.Fatalf("valid session actor got %+v", ref)
	}
}

func TestValidateProposedRepoPath_InvalidSyntaxAndHomes(t *testing.T) {
	t.Parallel()
	roots := []string{"/home/alice", "/Users/alice", "/root", `C:\Users\alice`, "/srv"}

	badPaths := []string{
		"",
		"   ",
		".",
		"..",
		"relative/repo",
		"./repo",
		"/srv/../etc",
		"/srv/./repo",
		"/",
		"///",
		"C:",
		`C:\`,
		"C:/",
		`\\server\share\repo`,
		"/home",
		"/home/alice",
		"/home/alice/",
		"/Users/alice",
		"/Users/alice/",
		"/root",
		"/root/",
		`C:\Users\alice`,
		`c:/users/alice/`,
	}
	for _, p := range badPaths {
		if canon, ref := ValidateProposedRepoPath(p, roots); ref == nil || ref.Status != 400 || ref.Code != apiv3.CodeInvalidField {
			t.Fatalf("path %q: got canon=%q ref=%+v, want 400 invalid_field", p, canon, ref)
		}
	}
}

func TestValidateProposedRepoPath_RootContainment(t *testing.T) {
	t.Parallel()
	roots := []string{"/srv/work", "/home/alice/dev", `C:\Sources`}

	outside := []string{
		"/srv",
		"/srv/work",
		"/srv/work/",
		"/srv/worker/app",
		"/opt/other/app",
		"/home/alice/dev",
		`C:\Sources`,
		`D:\Other\app`,
	}
	for _, p := range outside {
		if canon, ref := ValidateProposedRepoPath(p, roots); ref == nil || ref.Status != 409 || ref.Code != apiv3.CodeRepositoryOutsideRoots {
			t.Fatalf("outside path %q: got canon=%q ref=%+v, want 409 repository_outside_roots", p, canon, ref)
		}
	}

	// Ancestor of a confirmed root must be rejected even if another higher root covers it.
	overlapping := []string{"/srv", "/srv/work/nested"}
	for _, p := range []string{"/srv/work", "/srv/work/nested"} {
		if canon, ref := ValidateProposedRepoPath(p, overlapping); ref == nil || ref.Status != 409 || ref.Code != apiv3.CodeRepositoryOutsideRoots {
			t.Fatalf("overlapping ancestor/equal %q: got canon=%q ref=%+v, want 409 repository_outside_roots", p, canon, ref)
		}
	}

	// No confirmed roots at all -> 409 repository_outside_roots.
	if _, ref := ValidateProposedRepoPath("/srv/work/app", nil); ref == nil || ref.Status != 409 || ref.Code != apiv3.CodeRepositoryOutsideRoots {
		t.Fatalf("empty roots: got %+v, want 409 repository_outside_roots", ref)
	}

	valid := map[string]string{
		"/srv/work/odea/":         "/srv/work/odea",
		"/home/alice/dev/my-proj": "/home/alice/dev/my-proj",
		`C:/Sources/App/`:         `c:\sources\app`,
	}
	for raw, want := range valid {
		got, ref := ValidateProposedRepoPath(raw, roots)
		if ref != nil || got != want {
			t.Fatalf("valid path %q: got (%q, %+v), want (%q, nil)", raw, got, ref, want)
		}
	}
}

func TestValidateProposedRepoName(t *testing.T) {
	t.Parallel()

	disp, req, ref := ValidateProposedRepoName("   ", "/srv/work/odea")
	if ref != nil || disp != "odea" || req != nil {
		t.Fatalf("blank name: got (%q, %v, %+v)", disp, req, ref)
	}
	disp, req, ref = ValidateProposedRepoName("", `c:\sources\win-app`)
	if ref != nil || disp != "win-app" || req != nil {
		t.Fatalf("windows blank name: got (%q, %v, %+v)", disp, req, ref)
	}
	disp, req, ref = ValidateProposedRepoName("  My Project  ", "/srv/work/odea")
	if ref != nil || disp != "My Project" || req == nil || *req != "My Project" {
		t.Fatalf("trimmed name: got (%q, %v, %+v)", disp, req, ref)
	}
	max200 := strings.Repeat("é", 200)
	if disp, req, ref := ValidateProposedRepoName(max200, "/srv/work/odea"); ref != nil || disp != max200 || req == nil {
		t.Fatalf("200-rune name should succeed: got (%q, %v, %+v)", disp, req, ref)
	}
	tooLong := strings.Repeat("é", 201)
	if _, _, ref := ValidateProposedRepoName(tooLong, "/srv/work/odea"); ref == nil || ref.Status != 400 || ref.Code != apiv3.CodeInvalidField {
		t.Fatalf("201-rune name: got %+v, want 400 invalid_field", ref)
	}
	for _, bad := range []string{"bad\nname", "bad\tname", "bad\x00name", "bad\x7fname"} {
		if _, _, ref := ValidateProposedRepoName(bad, "/srv/work/odea"); ref == nil || ref.Status != 400 || ref.Code != apiv3.CodeInvalidField {
			t.Fatalf("control char %q: got %+v, want 400 invalid_field", bad, ref)
		}
	}
}
