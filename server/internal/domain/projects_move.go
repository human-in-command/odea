package domain

import (
	"strings"
	"time"
)

// RepositoryMoveLiveWindow is how recently a session must have been seen to count as
// still working in a folder when telling a move from a clone.
const RepositoryMoveLiveWindow = 30 * time.Minute

// RepositoryMove is the verdict on a session arriving at a path for a repository that
// is already declared on the same machine at another path.
type RepositoryMove int

const (
	// RepositoryMoveNone: the repository is not declared on the machine, or the arrival
	// path is the declared folder or inside it. Declare the arrival path as is.
	RepositoryMoveNone RepositoryMove = iota
	// RepositoryMoveFollow: the declared folder is no longer worked in, so the
	// repository moved: the declared path follows the arrival path.
	RepositoryMoveFollow
	// RepositoryMoveAmbiguous: the declared folder is still worked in by a live session
	// (a second clone or a copy, not a move). Nothing is rewritten.
	RepositoryMoveAmbiguous
)

// DecideRepositoryMove decides, from the repository's declared path on a machine, the
// path a session arrives at (already tied to that repository by its normalized remote
// key or an alias, never by name) and the working folders of the repository's other live
// sessions on the same machine. Pure: it compares paths only and never guesses by name.
func DecideRepositoryMove(declaredPath, arrivalPath string, otherLiveFolders []string) RepositoryMove {
	declared := strings.ToLower(normalizeFSPath(declaredPath))
	arrival := strings.ToLower(normalizeFSPath(arrivalPath))
	if declared == "" || arrival == "" {
		return RepositoryMoveNone
	}
	if arrival == declared || strings.HasPrefix(arrival, declared+"/") {
		return RepositoryMoveNone
	}
	for _, folder := range otherLiveFolders {
		f := strings.ToLower(normalizeFSPath(folder))
		if f != "" && (f == declared || strings.HasPrefix(f, declared+"/")) {
			return RepositoryMoveAmbiguous
		}
	}
	return RepositoryMoveFollow
}
