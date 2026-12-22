package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// RepositoryMoveLiveWindow is how recently a session must have been seen to count as
// still working in a folder when no proof tells a move from a clone.
const RepositoryMoveLiveWindow = 30 * time.Minute

// RepositoryMove is the verdict on a session arriving at a path for a repository that
// is already declared on the same machine at another path.
type RepositoryMove int

const (
	// RepositoryMoveNone: the repository is not declared on the machine, or the arrival
	// path is the declared folder or inside it. Declare the arrival path as is.
	RepositoryMoveNone RepositoryMove = iota
	// RepositoryMoveFollow: the declared folder is the folder that arrived, or it is no
	// longer worked in: the declared path follows the arrival path.
	RepositoryMoveFollow
	// RepositoryMoveAmbiguous: the declared folder is another folder, or is still worked
	// in by a live session (a second clone or a copy, not a move). Nothing is rewritten.
	RepositoryMoveAmbiguous
)

// ArrivalFolder is what a connector says of the folder a session arrives in: its proof
// (empty for a linked worktree or when the connector sends none) and whether the
// machine's filesystem ignores path case.
type ArrivalFolder struct {
	Proof           string
	CaseInsensitive bool
}

// MoveInput is what a repository move is decided from. The repository was already tied
// to the arriving session by its normalized remote key or an alias, never by name.
type MoveInput struct {
	DeclaredPath string
	ArrivalPath  string
	// DeclaredProof is the connector's proof of the declared folder, recorded earlier.
	DeclaredProof string
	// ArrivalProof is the connector's proof of the arrival folder. It is empty for a
	// linked worktree, and for a connector that sends none.
	ArrivalProof string
	// OtherLiveFolders are the working folders of the repository's other live sessions
	// on the same machine.
	OtherLiveFolders []string
	// CaseInsensitive: the machine's filesystem ignores path case, as its connector
	// probed. Absent means case matters.
	CaseInsensitive bool
}

// DecideRepositoryMove decides what an arrival does to a declared folder. A proof of
// the same folder follows the move whatever the window; two different proofs never
// move it; an arrival without proof against a declared folder that has one (a worktree)
// never moves it; with no proof on either side, a folder still worked in by another
// live session is kept. Pure: it compares paths and proofs, never names.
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

// PresenceChange is an explicit request to declare a repository at a path on a machine.
type PresenceChange struct {
	ProjectName      string
	MachineName      string
	DeclaredPath     string
	NewPath          string
	OtherLiveFolders []string
	// ClaimedBy names another project that already declares NewPath (or a folder
	// containing it) on the machine; empty when none does.
	ClaimedBy string
	Confirmed bool
}

// CheckPresenceChange refuses, with 409, an explicit declaration that would move a
// folder still worked in by a live session, or take a folder another project declares,
// unless the caller confirmed it. Pure.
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
