package local

import (
	"errors"
	"os"
	"testing"

	"odea/connector/internal/contract"
)

func TestEvidenceOf(t *testing.T) {
	cases := []struct {
		name string
		f    CallerFacts
		want CallerEvidence
	}{
		{"proof", CallerFacts{Link: LinkDesignation, ProofMatches: true}, EvidenceProof},
		{"proof over a tool variable", CallerFacts{Link: LinkToolVariable, ProofMatches: true}, EvidenceProof},
		{"own process", CallerFacts{Link: LinkProcess}, EvidenceProcess},
		{"designation alone", CallerFacts{Link: LinkDesignation}, EvidenceNone},
		{"designation from a tool shell", CallerFacts{Link: LinkDesignation,
			ShellLink: contract.ShellLinkToolVariable, BelowToolProcess: true}, EvidenceNone},
		{"tool variable below its process", CallerFacts{Link: LinkToolVariable,
			ShellLink: contract.ShellLinkToolVariable, BelowToolProcess: true}, EvidenceToolShell},
		{"tool variable outside its process", CallerFacts{Link: LinkToolVariable,
			ShellLink: contract.ShellLinkToolVariable}, EvidenceNone},
		{"tool process and variable", CallerFacts{Link: LinkToolProcessVariable,
			ShellLink: contract.ShellLinkToolVariable}, EvidenceToolShell},
		{"tool variable of a proof tool", CallerFacts{Link: LinkToolVariable,
			ShellLink: contract.ShellLinkProof, BelowToolProcess: true}, EvidenceNone},
		{"tool variable of an unlinkable tool", CallerFacts{Link: LinkToolVariable,
			ShellLink: contract.ShellLinkNone, BelowToolProcess: true}, EvidenceNone},
		{"tool process and variable of an undeclared tool", CallerFacts{Link: LinkToolProcessVariable}, EvidenceNone},
	}
	for _, c := range cases {
		if got := EvidenceOf(c.f); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAdmitCaller(t *testing.T) {
	for _, e := range []CallerEvidence{EvidenceProof, EvidenceProcess, EvidenceToolShell, EvidenceNone} {
		if err := AdmitCaller(e, false, `"ralab"`); err != nil {
			t.Errorf("unprotected, %s: identified as before, got %v", e, err)
		}
		err := AdmitCaller(e, true, `"ralab"`)
		if e != EvidenceNone {
			if err != nil {
				t.Errorf("protected, %s: admitted, got %v", e, err)
			}
			continue
		}
		var rl *LocalRefusal
		if !errors.As(err, &rl) || rl.Code != "session_proof_required" || rl.Why == "" || rl.WhatToDo == "" {
			t.Fatalf("protected, no evidence: session_proof_required with why and what to do, got %v", err)
		}
	}
}

type linkTool struct {
	hintTool
	link    contract.ShellLink
	process string
}

func (o linkTool) ShellLink() contract.ShellLink { return o.link }
func (o linkTool) IsProcess(argv []string) bool  { return len(argv) > 0 && argv[0] == o.process }

type commandLineMachine struct {
	contract.Machine
	lines map[int][]string
}

func (m commandLineMachine) CommandLine(pid int) ([]string, error) {
	if l, ok := m.lines[pid]; ok {
		return l, nil
	}
	return nil, os.ErrNotExist
}

func protecting(sessions map[int64]string) Protection {
	return func(session int64) ProtectionState {
		proof, ok := sessions[session]
		if !ok {
			return ProtectionState{Status: ProtectionNone}
		}
		return ProtectionState{Status: ProtectionProtected, Proof: proof}
	}
}

func unreadableProtection(status ProtectionStatus) Protection {
	return func(int64) ProtectionState {
		return ProtectionState{Status: status}
	}
}

func TestCheckCaller(t *testing.T) {
	const proof = "proof-of-session-61"
	tools := []contract.Tool{
		hintTool{"claude-code", []string{"CLAUDE_CODE_SESSION_ID"}, false},
		linkTool{hintTool{"codex", []string{"CODEX_THREAD_ID"}, true}, contract.ShellLinkToolVariable, "codex"},
	}
	m := commandLineMachine{lines: map[int][]string{4241: {"bash"}, 3000: {"codex", "app-server"}}}
	protection := protecting(map[int64]string{61: proof, 31: "proof-of-thread-31"})
	unreadable := unreadableProtection(ProtectionUnreadable)
	claude := func(link CallerLink) *Identification {
		return &Identification{SessionID: 61, Code: "ralab", AgentType: "claude-code", Link: link}
	}
	codex := &Identification{SessionID: 31, Code: "nalvo", AgentType: "codex", Link: LinkToolVariable}
	cases := []struct {
		name     string
		id       *Identification
		asc      []int
		hints    map[string]string
		prot     Protection
		wantCode string
	}{
		{"own shell, proof carried", claude(LinkDesignation), nil, map[string]string{ProofVariable: proof}, protection, ""},
		{"another shell naming it", claude(LinkDesignation), nil, map[string]string{"ODEA_SESSION_ID": "61"}, protection, "session_proof_required"},
		{"another session's proof", claude(LinkDesignation), nil, map[string]string{ProofVariable: "proof-of-thread-31"}, protection, "session_proof_required"},
		{"own process among the ancestors", claude(LinkProcess), []int{4241}, nil, protection, ""},
		{"unprotected session named", &Identification{SessionID: 52, AgentType: "claude-code", Link: LinkDesignation}, nil, nil, protection, ""},
		{"no protection known", claude(LinkDesignation), nil, nil, nil, ""},
		{"codex thread below the daemon", codex, []int{4241, 3000}, nil, protection, ""},
		{"codex thread from another shell", codex, []int{4241}, nil, protection, "session_proof_required"},
		{"unreadable secrets with proof", claude(LinkDesignation), nil, map[string]string{ProofVariable: proof}, unreadable, CodeSessionSecretsUnreadable},
		{"unreadable secrets with own process", claude(LinkProcess), []int{4241}, nil, unreadable, CodeSessionSecretsUnreadable},
		{"unreadable secrets with tool shell", codex, []int{4241, 3000}, nil, unreadable, CodeSessionSecretsUnreadable},
		{"unreadable secrets with designation", claude(LinkDesignation), nil, nil, unreadable, CodeSessionSecretsUnreadable},
		{"unknown protection status", claude(LinkDesignation), nil, nil, unreadableProtection("unknown"), CodeSessionSecretsUnreadable},
	}
	for _, c := range cases {
		err := CheckCaller(c.id, c.asc, c.hints, m, tools, c.prot)
		var refusal *LocalRefusal
		switch {
		case c.wantCode == "" && err != nil:
			t.Errorf("%s: admitted, got %v", c.name, err)
		case c.wantCode != "" && (!errors.As(err, &refusal) || refusal.Code != c.wantCode || refusal.Why == "" || refusal.WhatToDo == ""):
			t.Errorf("%s: want %s with why and what_to_do, got %v", c.name, c.wantCode, err)
		}
	}
}

func TestPickAndCheckCallerToolShellWithExplicitFlag(t *testing.T) {
	sessions := decodeTestSessions(t, `[
		{"session_id": 31, "code": "nalvo", "agent_type": "codex", "session_key": "thread-1"},
		{"session_id": 32, "code": "pruve", "agent_type": "codex", "session_key": "thread-2"}
	]`)
	tools := []contract.Tool{
		linkTool{hintTool{"codex", []string{"CODEX_THREAD_ID"}, true}, contract.ShellLinkToolVariable, "codex"},
	}
	m := commandLineMachine{lines: map[int][]string{4241: {"bash"}, 3000: {"codex", "app-server"}}}
	prot := protecting(map[int64]string{31: "p31", 32: "p32"})

	idOwn, err := Pick([]int{4241, 3000}, nil, sessions, tools, map[string]string{"CODEX_THREAD_ID": "thread-1"}, "nalvo")
	if err != nil {
		t.Fatalf("Pick own -s: %v", err)
	}
	if err := CheckCaller(idOwn, []int{4241, 3000}, map[string]string{"CODEX_THREAD_ID": "thread-1"}, m, tools, prot); err != nil {
		t.Fatalf("own -s inside own codex shell must be admitted, got %v", err)
	}
	if err := CheckCaller(idOwn, []int{4241}, map[string]string{"CODEX_THREAD_ID": "thread-1"}, m, tools, prot); err == nil {
		t.Fatal("own -s outside codex process must be refused")
	}
	idOther, err := Pick([]int{4241, 3000}, nil, sessions, tools, map[string]string{"CODEX_THREAD_ID": "thread-1"}, "pruve")
	if err != nil {
		t.Fatalf("Pick other -s: %v", err)
	}
	var rl *LocalRefusal
	if err := CheckCaller(idOther, []int{4241, 3000}, map[string]string{"CODEX_THREAD_ID": "thread-1"}, m, tools, prot); !errors.As(err, &rl) || rl.Code != "session_proof_required" {
		t.Fatalf("other -s inside codex shell: expected session_proof_required, got %v", err)
	}
}

func TestPickSaysHowItLinked(t *testing.T) {
	sessions := testSessions(t)
	tools := []contract.Tool{
		hintTool{"claude-code", []string{"CLAUDE_CODE_SESSION_ID"}, false},
		linkTool{hintTool{"zcode", []string{"ZCODE_SESSION_ID"}, true}, contract.ShellLinkToolVariable, "zcode-cli"},
	}
	cases := []struct {
		name     string
		asc      []int
		proc     map[int][2]string
		hints    map[string]string
		explicit string
		want     CallerLink
	}{
		{"tool process", []int{4242, 1000}, map[int][2]string{1000: {"claude-code", "cle-70"}}, nil, "", LinkProcess},
		{"declared pid", []int{4242, 2000}, nil, nil, "", LinkProcess},
		{"multi-session process and its variable", []int{4242, 900}, map[int][2]string{900: {"zcode", "sess_other"}},
			map[string]string{"ZCODE_SESSION_ID": "sess_abc"}, "", LinkToolProcessVariable},
		{"tool variable alone", []int{4242}, nil, map[string]string{"ZCODE_SESSION_ID": "sess_abc"}, "", LinkToolVariable},
		{"-s", []int{4242}, nil, nil, "ralab", LinkDesignation},
		{"ODEA_SESSION_ID", []int{4242}, nil, map[string]string{"ODEA_SESSION_ID": "52"}, "", LinkDesignation},
	}
	for _, c := range cases {
		ident, err := Pick(c.asc, c.proc, sessions, tools, c.hints, c.explicit)
		if err != nil || ident.Link != c.want {
			t.Errorf("%s: %s, got %+v (%v)", c.name, c.want, ident, err)
		}
	}
}
