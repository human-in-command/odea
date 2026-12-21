package domain

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const statusBadRequest = 400

// RepoProposalStatus describes the outcome status of POST /api/v3/projects/propose.
type RepoProposalStatus string

// Repository proposal outcome statuses.
const (
	RepoProposalStatusPending          RepoProposalStatus = "pending"
	RepoProposalStatusAlreadyConfirmed RepoProposalStatus = "already_confirmed"
)

// AllRepoProposalStatuses returns every valid repository proposal status.
func AllRepoProposalStatuses() []RepoProposalStatus {
	return []RepoProposalStatus{RepoProposalStatusPending, RepoProposalStatusAlreadyConfirmed}
}

// Valid reports whether s is a defined repository proposal status.
func (s RepoProposalStatus) Valid() bool { return inList(s, AllRepoProposalStatuses()) }

// RepoProposalState describes the persisted inventory state of a proposed repository.
type RepoProposalState string

// Repository proposal inventory states.
const (
	RepoProposalStateDetected  RepoProposalState = "detected"
	RepoProposalStateConfirmed RepoProposalState = "confirmed"
)

// AllRepoProposalStates returns every valid repository proposal state.
func AllRepoProposalStates() []RepoProposalState {
	return []RepoProposalState{RepoProposalStateDetected, RepoProposalStateConfirmed}
}

// Valid reports whether s is a defined repository proposal state.
func (s RepoProposalState) Valid() bool { return inList(s, AllRepoProposalStates()) }

// ValidateProposeRepoActor enforces that only a personal agent session may
// propose a repository for owner approval (no anonymous, gateway, machine-only,
// or human operator credentials).
func ValidateProposeRepoActor(actor Actor) *Refusal {
	if !actor.IsAuthenticated() {
		return Unauthorized(
			apiv3.CodeAccessDenied,
			"Authentication as a personal agent session is required to propose a repository.",
			"Authenticate with X-Odea-Token and X-Odea-Session.",
		)
	}
	if actor.Kind != ActorSession || actor.SessionID <= 0 || actor.UserID <= 0 || actor.GatewayID != 0 || IsGatewayAgentType(actor.AgentType) {
		return Forbidden(
			apiv3.CodeAccessDenied,
			"Only personal agent sessions may propose a repository for owner approval.",
			"Call this endpoint from an active non-guest agent session.",
		)
	}
	return nil
}

// ValidateProposedRepoPathSyntax canonicalizes rawPath and rejects missing,
// relative, root, non-canonical, or home directory paths with 400 invalid_field.
func ValidateProposedRepoPathSyntax(rawPath string) (string, *Refusal) {
	canon := CanonicalRepoPathKey(rawPath)
	if canon == "" {
		return "", NewRefusal(
			statusBadRequest,
			apiv3.CodeInvalidField,
			"A valid absolute non-root repository path is required.",
			"Provide an absolute directory path without '.', '..', or trailing drive roots.",
		).WithFields(apiv3.FieldProblem{Name: "path", Problem: "must be an absolute non-root path without relative segments"})
	}
	if isHomeDirectoryPath(canon) {
		return "", NewRefusal(
			statusBadRequest,
			apiv3.CodeInvalidField,
			"A home directory cannot be proposed as a repository.",
			"Provide a project directory inside a confirmed root instead of a home directory.",
		).WithFields(apiv3.FieldProblem{Name: "path", Problem: "cannot be a home directory"})
	}
	return canon, nil
}

// ValidateProposedRepoPath validates rawPath syntax and ensures it sits strictly
// under a confirmed root on the target machine (neither equal to nor an
// ancestor of any confirmed root).
func ValidateProposedRepoPath(rawPath string, confirmedRoots []string) (string, *Refusal) {
	canon, ref := ValidateProposedRepoPathSyntax(rawPath)
	if ref != nil {
		return "", ref
	}
	for _, r := range confirmedRoots {
		if SameRepoPath(canon, r) || UnderRootPath(r, canon) {
			return "", Conflict(
				apiv3.CodeRepositoryOutsideRoots,
				"Proposed repository path cannot be equal to or an ancestor of a confirmed root.",
				"Propose a subdirectory inside one of the machine's confirmed roots.",
			)
		}
	}
	for _, r := range confirmedRoots {
		if UnderRootPath(canon, r) && !SameRepoPath(canon, r) {
			return canon, nil
		}
	}
	return "", Conflict(
		apiv3.CodeRepositoryOutsideRoots,
		"Proposed repository path is outside the machine's confirmed roots.",
		"Propose a directory inside one of the machine's confirmed roots or ask the owner to add a root.",
	)
}

// ValidateProposedRepoName validates an optional display name for a proposed
// repository, returning the effective display name and the optional stored
// requested_name (nil when omitted/blank).
func ValidateProposedRepoName(rawName, canonicalKey string) (string, *string, *Refusal) {
	trimmed := strings.TrimSpace(rawName)
	if trimmed == "" {
		base := TruncateRunes(RepoProposalBaseName(canonicalKey), 200)
		return base, nil, nil
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", nil, NewRefusal(
				statusBadRequest,
				apiv3.CodeInvalidField,
				"Repository name must not contain control characters.",
				"Remove control characters from 'name' and retry.",
			).WithFields(apiv3.FieldProblem{Name: "name", Problem: "must not contain control characters"})
		}
	}
	if utf8.RuneCountInString(trimmed) > 200 {
		return "", nil, NewRefusal(
			statusBadRequest,
			apiv3.CodeInvalidField,
			"Repository name must be at most 200 characters.",
			"Shorten 'name' to 200 characters or fewer and retry.",
		).WithFields(apiv3.FieldProblem{Name: "name", Problem: "must be at most 200 characters"})
	}
	return trimmed, &trimmed, nil
}

// RepoProposalBaseName returns the base folder name of a canonical repository path key.
func RepoProposalBaseName(canonicalKey string) string {
	clean := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(canonicalKey), "\\", "/"), "/")
	if clean == "" {
		return ""
	}
	base := path.Base(clean)
	if base == "." || base == "/" {
		return clean
	}
	return base
}

func isHomeDirectoryPath(canon string) bool {
	if canon == "" {
		return false
	}
	if IsWindowsStylePath(canon) {
		// CanonicalRepoPathKey already lowercases Windows paths and uses backslashes.
		if len(canon) < 9 || canon[1] != ':' || !strings.HasPrefix(canon[2:], `\users`) {
			return false
		}
		rest := canon[8:]
		if rest == "" {
			return true
		}
		if !strings.HasPrefix(rest, `\`) {
			return false
		}
		userSeg := rest[1:]
		return userSeg != "" && !strings.Contains(userSeg, `\`)
	}
	if canon == "/root" || canon == "/home" || canon == "/Users" || canon == "/users" {
		return true
	}
	for _, prefix := range []string{"/home/", "/Users/", "/users/"} {
		if strings.HasPrefix(canon, prefix) {
			rest := strings.TrimPrefix(canon, prefix)
			return rest != "" && !strings.Contains(rest, "/")
		}
	}
	return false
}
