package httpx

import (
	"odea/server/internal/domain"
)

// SessionProjectRow is what a session says about where it works, and who owns its machine.
type SessionProjectRow struct {
	SessionID    int64
	Input        domain.SessionProjectInput
	MachineOwner int64
}

// ForYouSpaces is the derived work/personal context of a For You card: the
// spaces it belongs to, or all of them. The interface filters on it.
type ForYouSpaces struct {
	AllSpaces bool     `json:"all_spaces"`
	Spaces    []string `json:"spaces"`
	// unreadable keeps the Unreadable flag of the set for the space filter; it is not on the wire.
	unreadable bool
}

func (s *ForYouSpaces) SetSpaces(set domain.SpaceSet) {
	s.Spaces = NonNilStrings(set.Keys)
	s.AllSpaces = set.AllSpaces
	s.unreadable = set.Unreadable
}

func (s ForYouSpaces) SpaceSet() domain.SpaceSet {
	return domain.SpaceSet{Keys: s.Spaces, AllSpaces: s.AllSpaces, Unreadable: s.unreadable}
}

// ForYouThreadContext is the context of a thread card: its spaces, its
// projects, and whether it awaits the viewer or holds one of their wakeups.
type ForYouThreadContext struct {
	ForYouSpaces
	AwaitsMe        bool     `json:"awaits_me"`
	ContextProjects []string `json:"context_projects"`
	MyWakeup        bool     `json:"my_wakeup"`
}

func (c *ForYouThreadContext) SetContext(tc ThreadContext) {
	c.SetSpaces(tc.Spaces)
	c.ContextProjects = NonNilStrings(tc.Projects)
	c.AwaitsMe = tc.AwaitsMe
	c.MyWakeup = tc.MyWakeup
}

// SpaceScoped is a For You card that carries its derived spaces.
type SpaceScoped interface {
	SpaceSet() domain.SpaceSet
}

// KeepVisibleCards returns the cards visible under the space filter, and how
// many were dropped.
func KeepVisibleCards[T SpaceScoped](items []T, mode string) ([]T, int) {
	kept := make([]T, 0, len(items))
	for _, it := range items {
		if domain.SpaceSetVisible(it.SpaceSet(), mode) {
			kept = append(kept, it)
		}
	}
	return kept, len(items) - len(kept)
}

// forYouThreadScoped is a typed card of one thread.
type forYouThreadScoped interface {
	SpacedThreadID() int64
	SetSpaces(set domain.SpaceSet)
}

// ApplyThreadSpaces gives each typed card the spaces of its thread.
func ApplyThreadSpaces[T any, P interface {
	*T
	forYouThreadScoped
}](items []T, contexts map[int64]ThreadContext) {
	for i := range items {
		p := P(&items[i])
		p.SetSpaces(contexts[p.SpacedThreadID()].Spaces)
	}
}

// forYouSessionScoped is a typed card of one session.
type forYouSessionScoped interface {
	SpacedSessionID() int64
	SetSpaces(set domain.SpaceSet)
}

// ApplySessionSpaces gives each typed card the spaces of its session.
func ApplySessionSpaces[T any, P interface {
	*T
	forYouSessionScoped
}](items []T, spaces map[int64]domain.SpaceSet) {
	for i := range items {
		p := P(&items[i])
		p.SetSpaces(spaces[p.SpacedSessionID()])
	}
}

// KeepContextItems returns the items visible under the space filter
// (`domain.SpaceSetVisible` on each item's spaces); the list itself without a filter.
func KeepContextItems[T SpaceScoped](items []T, mode string) []T {
	if mode == "" || mode == domain.SpaceKeyAll {
		return items
	}
	kept, _ := KeepVisibleCards(items, mode)
	return kept
}

// UnreadableSpaces marks each id as unreadable: its project could not be read, so a space
// filter hides it (see domain.SpaceSet.Unreadable).
func UnreadableSpaces(ids []int64) map[int64]domain.SpaceSet {
	out := make(map[int64]domain.SpaceSet, len(ids))
	for _, id := range ids {
		out[id] = domain.SpaceSet{Unreadable: true}
	}
	return out
}

// ResolveSessionProject resolves a session's project for userID; on another
// user's machine, only the linked repository counts.
func ResolveSessionProject(userID int64, idx *domain.ProjectIndex, in domain.SessionProjectInput, machineOwner int64) (domain.ProjectIndexRepo, bool) {
	if machineOwner != userID {
		in = domain.SessionProjectInput{RepositoryID: in.RepositoryID}
	}
	return idx.Resolve(in)
}

// ResolveSessionSpacesFromRows resolves each session's SpaceSet using an
// already-loaded ProjectIndex and session project rows.
func ResolveSessionSpacesFromRows(userID int64, idx *domain.ProjectIndex, rows []SessionProjectRow) map[int64]domain.SpaceSet {
	out := make(map[int64]domain.SpaceSet, len(rows))
	for _, row := range rows {
		if p, ok := ResolveSessionProject(userID, idx, row.Input, row.MachineOwner); ok {
			out[row.SessionID] = domain.SpaceSet{
				Keys:      domain.UnionSpaceKeys([][]string{p.Spaces}),
				AllSpaces: p.AllSpaces,
			}
		}
	}
	return out
}

func MapKeys(set map[int64]struct{}) []int64 {
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out
}
