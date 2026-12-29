package local

// Caller-evidence rule for protected sessions (#1641).

import (
	"crypto/subtle"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// ProofVariable carries a session's local proof in its shells; never logged (#1641).
const ProofVariable = "ODEA_SESSION_PROOF"

// CallerEvidence is the closed list of shell-ownership proofs (#1641).
type CallerEvidence string

const (
	EvidenceProof     CallerEvidence = "proof"
	EvidenceProcess   CallerEvidence = "process"
	EvidenceToolShell CallerEvidence = "tool_shell"
	EvidenceNone      CallerEvidence = "none"
)

// EvidenceOf returns the strongest caller evidence from facts (#1641).
func EvidenceOf(facts CallerFacts) CallerEvidence {
	switch {
	case facts.ProofMatches:
		return EvidenceProof
	case facts.Link == LinkProcess:
		return EvidenceProcess
	case facts.ShellLink != contract.ShellLinkToolVariable:
		return EvidenceNone
	case facts.Link == LinkToolProcessVariable,
		facts.Link == LinkToolVariable && facts.BelowToolProcess:
		return EvidenceToolShell
	}
	return EvidenceNone
}

// AdmitCaller admits unprotected sessions as before and requires shell
// evidence beyond a designation for protected sessions (#1641).
func AdmitCaller(evidence CallerEvidence, protected bool, session string) error {
	if !protected {
		return nil
	}
	switch evidence {
	case EvidenceProof, EvidenceProcess, EvidenceToolShell:
		return nil
	}
	return &LocalRefusal{Code: string(apiv3.CodeSessionProofRequired),
		Why: "session " + session + " is protected and this command proves no link to it: " +
			"-s, ODEA_SESSION_ID or a tool variable alone does not prove it",
		WhatToDo: "run the command from a shell of that session, where its proof is set; " +
			"a shell of another session or a terminal cannot act as it"}
}

func CheckCaller(ident *Identification, asc []int, hints map[string]string, machine contract.Machine,
	tools []contract.Tool, protection Protection) error {
	if ident == nil || protection == nil {
		return nil
	}
	state := protection(ident.SessionID)
	switch state.Status {
	case ProtectionNone:
		return nil
	case ProtectionProtected:
		tool := toolNamed(ident.AgentType, tools)
		facts := CallerFacts{Link: ident.Link, ProofMatches: proofMatches(hints[ProofVariable], state.Proof)}
		if links, ok := tool.(contract.LinksShells); ok {
			facts.ShellLink = links.ShellLink()
		}
		if facts.ShellLink == contract.ShellLinkToolVariable && ident.Link == LinkToolVariable {
			facts.BelowToolProcess = belowToolProcess(tool, asc, machine)
		}
		return AdmitCaller(EvidenceOf(facts), true, ident.SessionName())
	default:
		return &LocalRefusal{
			Code: CodeSessionSecretsUnreadable,
			Why: "session " + ident.SessionName() +
				" cannot be verified because the local session secrets file is unreadable",
			WhatToDo: "check permissions and validity of the session secrets file in the connector state directory, " +
				"then retry the command",
		}
	}
}

func proofMatches(carried, kept string) bool {
	if carried == "" || kept == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(carried), []byte(kept)) == 1
}

func toolNamed(name string, tools []contract.Tool) contract.Tool {
	for _, tool := range tools {
		if tool.Name() == name {
			return tool
		}
	}
	return nil
}

func belowToolProcess(tool contract.Tool, asc []int, machine contract.Machine) bool {
	checker, ok := tool.(contract.ChecksProcess)
	if !ok || machine == nil {
		return false
	}
	for _, pid := range asc {
		if argv, err := machine.CommandLine(pid); err == nil && checker.IsProcess(argv) {
			return true
		}
	}
	return false
}
