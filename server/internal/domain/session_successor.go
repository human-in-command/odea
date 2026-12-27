package domain

// MaxHandoffSuccessorHops bounds how many completed handoff hops target
// resolution will follow before treating the chain as broken.
const MaxHandoffSuccessorHops = 32

// SessionRedirect records that a targeted ended session code was resolved
// through a completed handoff chain to a live successor session.
type SessionRedirect struct {
	FromCode string
	ToCode   string
}

// ResolveLiveHandoffSuccessor walks completed handoff successors starting from
// initial until it reaches a live (or hibernated) session, or stops on a
// dead-end, cycle, or hop limit.
func ResolveLiveHandoffSuccessor(
	initial SessionDetail,
	next func(sessionID int64) (SessionDetail, bool, error),
) (SessionDetail, *SessionRedirect, bool, error) {
	if initial.EndedAt == nil || initial.Hibernated {
		return initial, nil, true, nil
	}
	curr := initial
	visited := map[int64]struct{}{initial.ID: {}}
	for hop := 0; hop < MaxHandoffSuccessorHops; hop++ {
		succ, found, err := next(curr.ID)
		if err != nil {
			return SessionDetail{}, nil, false, err
		}
		if !found {
			return initial, nil, false, nil
		}
		if _, seen := visited[succ.ID]; seen {
			return initial, nil, false, nil
		}
		visited[succ.ID] = struct{}{}
		if succ.EndedAt == nil || succ.Hibernated {
			return succ, &SessionRedirect{
				FromCode: initial.Code,
				ToCode:   succ.Code,
			}, true, nil
		}
		curr = succ
	}
	return initial, nil, false, nil
}
