package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const RepositoryMoveLiveWindow = 30 * time.Minute

type RepositoryMove int

const (
	RepositoryMoveNone RepositoryMove = iota
	RepositoryMoveFollow
	RepositoryMoveAmbiguous
)

type ArrivalFolder struct {
	Proof           string
	CaseInsensitive bool
}

// The repository is already tied to the session by its normalized remote key or an alias, never by name.
type MoveInput struct {
	DeclaredPath     string
	ArrivalPath      string
	DeclaredProof    string
	ArrivalProof     string
	OtherLiveFolders []string
	CaseInsensitive  bool
}

// Pure: it compares paths and proofs, never names.
// With no proof on either side, a folder still worked in by another live session is kept.
func DecideRepositoryMove(in MoveInput) RepositoryMove {
	declared := foldMovePath(in.DeclaredPath, in.CaseInsensitive)
	arrival := foldMovePath(in.ArrivalPath, in.CaseInsensitive)
	if declared == "" || arrival == "" {
		return RepositoryMoveNone
	}
	if arrival == declared || strings.HasPrefix(arrival, declared+"/") {
		return RepositoryMoveNone
	}
	if in.DeclaredProof != "" {
		if in.ArrivalProof != "" && in.ArrivalProof == in.DeclaredProof {
			return RepositoryMoveFollow
		}
		return RepositoryMoveAmbiguous
	}
	for _, folder := range in.OtherLiveFolders {
		f := foldMovePath(folder, in.CaseInsensitive)
		if f != "" && (f == declared || strings.HasPrefix(f, declared+"/")) {
			return RepositoryMoveAmbiguous
		}
	}
	return RepositoryMoveFollow
}

func foldMovePath(path string, caseInsensitive bool) string {
	p := normalizeFSPath(path)
	if caseInsensitive {
		return strings.ToLower(p)
	}
	return p
}

type PresenceChange struct {
	ProjectName      string
	MachineName      string
	DeclaredPath     string
	NewPath          string
	OtherLiveFolders []string
	ClaimedBy        string
	Confirmed        bool
}

func CheckPresenceChange(in PresenceChange) *Refusal {
	if in.Confirmed {
		return nil
	}
	command := fmt.Sprintf("odea projects presence %s --machine %s --path %s --confirm", in.ProjectName, in.MachineName, in.NewPath)
	if strings.TrimSpace(in.ClaimedBy) != "" && foldMovePath(in.NewPath, false) != foldMovePath(in.DeclaredPath, false) {
		return Conflict(apiv3.CodeAmbiguousRepositoryMove,
			fmt.Sprintf("Folder `%s` on `%s` is already declared by project `%s`.", in.NewPath, in.MachineName, in.ClaimedBy),
			fmt.Sprintf("If `%s` really lives there now, resend the same request with confirmed: true, or run `%s`. Otherwise declare another folder.", in.ProjectName, command))
	}
	if strings.TrimSpace(in.DeclaredPath) == "" {
		return nil
	}
	if DecideRepositoryMove(MoveInput{
		DeclaredPath:     in.DeclaredPath,
		ArrivalPath:      in.NewPath,
		OtherLiveFolders: in.OtherLiveFolders,
	}) != RepositoryMoveAmbiguous {
		return nil
	}
	return Conflict(apiv3.CodeAmbiguousRepositoryMove,
		fmt.Sprintf("Project `%s` is still worked in at `%s` on `%s`: declaring `%s` would move it.", in.ProjectName, in.DeclaredPath, in.MachineName, in.NewPath),
		fmt.Sprintf("If the folder really moved, resend the same request with confirmed: true, or run `%s`. If this is a second copy, leave the declaration as is.", command))
}
