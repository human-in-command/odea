package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestJudgeSessionPresentation(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		expected, presented string
		want                SessionPresentationVerdict
		code                apiv3.RefusalCode
	}{
		"unprotected, nothing sent":     {"", "", SessionPresentationAccepted, ""},
		"unprotected, a secret is sent": {"", "h1", SessionPresentationAccepted, ""},
		"protected, same secret":        {"h1", "h1", SessionPresentationAccepted, ""},
		"protected, nothing sent":       {"h1", "", SessionPresentationMissing, apiv3.CodeSessionSecretRequired},
		"protected, another secret":     {"h1", "h2", SessionPresentationMismatch, apiv3.CodeSessionSecretInvalid},
	}
	for name, c := range cases {
		got := JudgeSessionPresentation(c.expected, c.presented)
		if got != c.want || got.RefusalCode() != c.code {
			t.Errorf("%s: got %q (%q), want %q (%q)", name, got, got.RefusalCode(), c.want, c.code)
		}
	}
	if len(AllSessionPresentationVerdicts()) != 3 {
		t.Fatal("closed list of verdicts changed")
	}
}

func TestJudgeSessionDeclaration(t *testing.T) {
	t.Parallel()
	none := SessionDeclarationFound{}
	openFree := SessionDeclarationFound{Exists: true}
	openBound := SessionDeclarationFound{Exists: true, SecretHash: "old"}
	closedFree := SessionDeclarationFound{Exists: true}
	closedBound := SessionDeclarationFound{Exists: true, SecretHash: "old"}
	type in struct {
		open, resumable   SessionDeclarationFound
		current, previous string
	}
	cases := map[string]struct {
		in      in
		action  SessionDeclarationAction
		outcome apiv3.SessionSecretOutcome
		refusal apiv3.RefusalCode
	}{
		"nothing found, no secret":           {in{none, none, "", ""}, SessionDeclarationCreate, apiv3.SessionSecretNone, ""},
		"nothing found, secret":              {in{none, none, "new", ""}, SessionDeclarationCreate, apiv3.SessionSecretAdopted, ""},
		"open free, no secret":               {in{openFree, none, "", ""}, SessionDeclarationAttach, apiv3.SessionSecretNone, ""},
		"open free, secret":                  {in{openFree, none, "new", ""}, SessionDeclarationAttachAndBind, apiv3.SessionSecretAdopted, ""},
		"open bound, current matches":        {in{openBound, none, "old", ""}, SessionDeclarationAttach, apiv3.SessionSecretAdopted, ""},
		"open bound, previous matches":       {in{openBound, none, "new", "old"}, SessionDeclarationAttach, apiv3.SessionSecretKept, ""},
		"open bound, previous only":          {in{openBound, none, "", "old"}, SessionDeclarationAttach, apiv3.SessionSecretKept, ""},
		"open bound, none matches":           {in{openBound, none, "x", "y"}, SessionDeclarationRefuse, "", apiv3.CodeSessionProofRequired},
		"open bound, nothing sent":           {in{openBound, none, "", ""}, SessionDeclarationRefuse, "", apiv3.CodeSessionProofRequired},
		"open wins over a resumable one":     {in{openFree, closedBound, "", ""}, SessionDeclarationAttach, apiv3.SessionSecretNone, ""},
		"closed free, no secret":             {in{none, closedFree, "", ""}, SessionDeclarationCreateAndResume, apiv3.SessionSecretNone, ""},
		"closed free, secret":                {in{none, closedFree, "new", ""}, SessionDeclarationCreateAndResume, apiv3.SessionSecretAdopted, ""},
		"closed bound, previous matches":     {in{none, closedBound, "new", "old"}, SessionDeclarationCreateAndResume, apiv3.SessionSecretAdopted, ""},
		"closed bound, previous w/o current": {in{none, closedBound, "", "old"}, SessionDeclarationCreateWithoutResume, apiv3.SessionSecretNone, ""},
		"closed bound, none matches":         {in{none, closedBound, "new", "y"}, SessionDeclarationCreateWithoutResume, apiv3.SessionSecretAdopted, ""},
		"closed bound, nothing sent":         {in{none, closedBound, "", ""}, SessionDeclarationCreateWithoutResume, apiv3.SessionSecretNone, ""},
		"closed bound, current only":         {in{none, closedBound, "old", ""}, SessionDeclarationCreateAndResume, apiv3.SessionSecretAdopted, ""},
		"closed bound, current, other prior": {in{none, closedBound, "old", "y"}, SessionDeclarationCreateAndResume, apiv3.SessionSecretAdopted, ""},
		"closed bound, wrong secret only":    {in{none, closedBound, "new", ""}, SessionDeclarationCreateWithoutResume, apiv3.SessionSecretAdopted, ""},
	}
	for name, c := range cases {
		got := JudgeSessionDeclaration(c.in.open, c.in.resumable, c.in.current, c.in.previous)
		if got.Action != c.action || got.Outcome != c.outcome || got.RefusalCode != c.refusal {
			t.Errorf("%s: got %+v, want %s/%s/%s", name, got, c.action, c.outcome, c.refusal)
		}
		if again := JudgeSessionDeclaration(c.in.open, c.in.resumable, c.in.current, c.in.previous); again != got {
			t.Errorf("%s: the same input must give the same decision", name)
		}
	}
	if len(AllSessionDeclarationActions()) != 6 {
		t.Fatal("closed list of actions changed")
	}
}

func TestSessionIdentityProofOf(t *testing.T) {
	t.Parallel()
	if got := SessionIdentityProofOf(true); got != apiv3.SessionProofSessionSecret {
		t.Errorf("bound session: got %q, want %q", got, apiv3.SessionProofSessionSecret)
	}
	if got := SessionIdentityProofOf(false); got != apiv3.SessionProofMachineToken {
		t.Errorf("unbound session: got %q, want %q", got, apiv3.SessionProofMachineToken)
	}
}

func TestSessionMayTakeLaunch(t *testing.T) {
	t.Parallel()
	free := SessionDeclarationFound{Exists: true}
	bound := SessionDeclarationFound{Exists: true, SecretHash: "old"}
	cases := map[string]struct {
		state  RelaunchState
		closed SessionDeclarationFound
		want   bool
	}{
		"nothing before":              {RelaunchStateNone, SessionDeclarationFound{}, true},
		"never protected":             {RelaunchStateNone, free, true},
		"never protected, resumed":    {RelaunchStateRestarted, free, true},
		"protected, resumed":          {RelaunchStateRestarted, bound, true},
		"protected, not resumed":      {RelaunchStateNone, bound, false},
		"protected, no relaunch said": {"", bound, false},
	}
	for name, c := range cases {
		if got := SessionMayTakeLaunch(c.state, c.closed); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
