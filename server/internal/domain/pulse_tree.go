package domain

import (
	"sort"
	"strings"

	"odea/shared/apiv3"
)

// PulseTreeSessionInput describes one visible open or standby session for pure
// launch-tree construction. Caller-facing masking and thread readability must
// already be applied before passing inputs here.
type PulseTreeSessionInput struct {
	SessionID             int64
	AgentID               int64
	OwnerUserID           int64
	OwnerName             string
	Code                  string
	Handle                string
	Role                  string
	State                 SessionState
	Hibernated            bool
	Project               string
	ProjectKey            string
	ProjectSheetTitle     string
	RelaunchOf            *int64
	LaunchRequesterKind   string
	LaunchRequesterSessID *int64
	LaunchRequesterLabel  string
	HasLaunchThreadID     bool
	LaunchThread          *apiv3.PulseLaunchThread
	InCallerOpenThread    bool
	Activity              *apiv3.PulseSessionActivity
}

// PulseTreeAncestorInput describes a visible relaunch_of ancestor or ended
// launcher session used to inherit original launch context and redirect
// children to live successors.
type PulseTreeAncestorInput struct {
	SessionID             int64
	OwnerUserID           int64
	Code                  string
	Handle                string
	RelaunchOf            *int64
	Ended                 bool
	CanonicalSuccessorID  *int64
	LaunchRequesterKind   string
	LaunchRequesterSessID *int64
	LaunchRequesterLabel  string
	HasLaunchThreadID     bool
	LaunchThread          *apiv3.PulseLaunchThread
	InCallerOpenThread    bool
	Activity              *apiv3.PulseSessionActivity
}

type PulseTreeInput struct {
	CallerUserID     int64
	Scope            PulseScope
	ProjectFilter    string
	CallerProject    string
	CallerProjectKey string
	Sessions         []PulseTreeSessionInput
	Ancestors        []PulseTreeAncestorInput
}

type PulseTreeResult struct {
	Trees                   []apiv3.PulsePersonTree
	Filtered                bool
	ScopeProject            string
	HiddenListeningSessions int
}

type pulseLaunchOrigin struct {
	relaunchOf           *int64
	canonicalSuccessorID *int64
	requesterKind        string
	requesterSessID      *int64
	requesterLabel       string
	hasLaunchThreadID    bool
	launchThread         *apiv3.PulseLaunchThread
}

type resolvedPulseSession struct {
	session       PulseTreeSessionInput
	parentID      int64
	launcherLabel *string
	launcherHuman bool
	launchThread  *apiv3.PulseLaunchThread
}

// BuildPulseTrees builds one launch tree per person from visible open/standby
// sessions and their relaunch_of lineage, applying cycle guards and scope filtering.
func BuildPulseTrees(in PulseTreeInput) []apiv3.PulsePersonTree {
	return BuildPulseTreesWithScope(in).Trees
}

func BuildPulseTreesWithScope(in PulseTreeInput) PulseTreeResult {
	if len(in.Sessions) == 0 {
		filtered, scopeProject := resolvePulseTreeScopeMeta(in, nil)
		return PulseTreeResult{
			Trees:        []apiv3.PulsePersonTree{},
			Filtered:     filtered,
			ScopeProject: scopeProject,
		}
	}

	sessions := append([]PulseTreeSessionInput(nil), in.Sessions...)
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].SessionID < sessions[j].SessionID
	})

	openByID := make(map[int64]PulseTreeSessionInput, len(sessions))
	origins := make(map[int64]pulseLaunchOrigin, len(sessions)+len(in.Ancestors))
	for _, a := range in.Ancestors {
		if a.SessionID <= 0 {
			continue
		}
		origins[a.SessionID] = pulseLaunchOrigin{
			relaunchOf:           a.RelaunchOf,
			canonicalSuccessorID: a.CanonicalSuccessorID,
			requesterKind:        a.LaunchRequesterKind,
			requesterSessID:      a.LaunchRequesterSessID,
			requesterLabel:       a.LaunchRequesterLabel,
			hasLaunchThreadID:    a.HasLaunchThreadID,
			launchThread:         a.LaunchThread,
		}
	}
	for _, s := range sessions {
		if s.SessionID <= 0 {
			continue
		}
		openByID[s.SessionID] = s
		origins[s.SessionID] = pulseLaunchOrigin{
			relaunchOf:        s.RelaunchOf,
			requesterKind:     s.LaunchRequesterKind,
			requesterSessID:   s.LaunchRequesterSessID,
			requesterLabel:    s.LaunchRequesterLabel,
			hasLaunchThreadID: s.HasLaunchThreadID,
			launchThread:      s.LaunchThread,
		}
	}

	liveSuccessor := resolvePulseLiveSuccessors(sessions, origins, openByID)
	resolved, parentOf, orderedIDs := resolvePulseSessions(sessions, origins, openByID, liveSuccessor)
	cycleBroken := breakPulseLauncherCycles(parentOf, orderedIDs)
	for sid := range cycleBroken {
		r := resolved[sid]
		r.parentID = 0
		r.launcherLabel = nil
		r.launcherHuman = false
		resolved[sid] = r
	}

	included, filtered, scopeProject := filterPulseTreeScope(in, sessions, parentOf)
	hiddenListening := 0
	if filtered {
		for _, s := range sessions {
			if !included[s.SessionID] && isPulseListeningState(s.State) {
				hiddenListening++
			}
		}
	}
	if len(included) == 0 {
		return PulseTreeResult{
			Trees:                   []apiv3.PulsePersonTree{},
			Filtered:                filtered,
			ScopeProject:            scopeProject,
			HiddenListeningSessions: hiddenListening,
		}
	}

	return PulseTreeResult{
		Trees:                   assemblePulsePersonTrees(in.CallerUserID, sessions, resolved, parentOf, included),
		Filtered:                filtered,
		ScopeProject:            scopeProject,
		HiddenListeningSessions: hiddenListening,
	}
}

func resolvePulseLiveSuccessors(
	sessions []PulseTreeSessionInput,
	origins map[int64]pulseLaunchOrigin,
	openByID map[int64]PulseTreeSessionInput,
) map[int64]int64 {
	liveSuccessor := make(map[int64]int64)
	for sid, orig := range origins {
		if _, alive := openByID[sid]; alive || orig.canonicalSuccessorID == nil {
			continue
		}
		cur := *orig.canonicalSuccessorID
		visited := map[int64]bool{sid: true}
		for cur > 0 && !visited[cur] {
			visited[cur] = true
			if _, alive := openByID[cur]; alive {
				liveSuccessor[sid] = cur
				break
			}
			nextOrig, ok := origins[cur]
			if !ok || nextOrig.canonicalSuccessorID == nil {
				break
			}
			cur = *nextOrig.canonicalSuccessorID
		}
	}
	for _, s := range sessions {
		cur := s.SessionID
		visited := map[int64]bool{cur: true}
		for {
			orig, ok := origins[cur]
			if !ok || orig.relaunchOf == nil || *orig.relaunchOf <= 0 {
				break
			}
			prev := *orig.relaunchOf
			if visited[prev] {
				break
			}
			visited[prev] = true
			if _, alive := openByID[prev]; !alive {
				if _, exists := liveSuccessor[prev]; !exists {
					liveSuccessor[prev] = s.SessionID
				}
			}
			cur = prev
		}
	}
	return liveSuccessor
}

func traceRelaunchLineage(sid int64, origins map[int64]pulseLaunchOrigin) (rootID int64, lineageSet map[int64]bool) {
	lineageSet = map[int64]bool{sid: true}
	cur := sid
	for {
		orig, ok := origins[cur]
		if !ok || orig.relaunchOf == nil || *orig.relaunchOf <= 0 {
			return cur, lineageSet
		}
		prev := *orig.relaunchOf
		if lineageSet[prev] {
			return cur, lineageSet
		}
		lineageSet[prev] = true
		cur = prev
	}
}

func resolvePulseSessions(
	sessions []PulseTreeSessionInput,
	origins map[int64]pulseLaunchOrigin,
	openByID map[int64]PulseTreeSessionInput,
	liveSuccessor map[int64]int64,
) (map[int64]resolvedPulseSession, map[int64]int64, []int64) {
	resolved := make(map[int64]resolvedPulseSession, len(sessions))
	parentOf := make(map[int64]int64, len(sessions))
	orderedIDs := make([]int64, 0, len(sessions))

	for _, s := range sessions {
		if s.SessionID <= 0 {
			continue
		}
		orderedIDs = append(orderedIDs, s.SessionID)
		rootID, lineageSet := traceRelaunchLineage(s.SessionID, origins)
		rootOrig := origins[rootID]

		launchThread := rootOrig.launchThread
		if launchThread == nil && !rootOrig.hasLaunchThreadID {
			launchThread = s.LaunchThread
		}

		parentID, launcherLabel, launcherHuman := resolvePulseSessionLauncher(rootOrig, lineageSet, openByID, liveSuccessor)
		parentOf[s.SessionID] = parentID
		resolved[s.SessionID] = resolvedPulseSession{
			session:       s,
			parentID:      parentID,
			launcherLabel: launcherLabel,
			launcherHuman: launcherHuman,
			launchThread:  launchThread,
		}
	}
	return resolved, parentOf, orderedIDs
}

func resolvePulseSessionLauncher(
	rootOrig pulseLaunchOrigin,
	lineageSet map[int64]bool,
	openByID map[int64]PulseTreeSessionInput,
	liveSuccessor map[int64]int64,
) (parentID int64, launcherLabel *string, launcherHuman bool) {
	switch strings.ToLower(strings.TrimSpace(rootOrig.requesterKind)) {
	case "human", "operator":
		label := strings.TrimSpace(rootOrig.requesterLabel)
		if label == "" {
			label = "human"
		}
		return 0, &label, true
	case "agent":
		if rootOrig.requesterSessID != nil && *rootOrig.requesterSessID > 0 {
			target := *rootOrig.requesterSessID
			if _, alive := openByID[target]; alive {
				parentID = target
			} else if succ, ok := liveSuccessor[target]; ok {
				parentID = succ
			}
			if lineageSet[parentID] {
				parentID = 0
			}
		}
		if parentID > 0 {
			ref := formatPulseNodeRef(openByID[parentID])
			return parentID, &ref, false
		}
		if label := strings.TrimSpace(rootOrig.requesterLabel); label != "" {
			return 0, &label, false
		}
	}
	return 0, nil, false
}

func breakPulseLauncherCycles(parentOf map[int64]int64, orderedIDs []int64) map[int64]bool {
	broken := make(map[int64]bool)
	for _, sid := range orderedIDs {
		cur := sid
		path := []int64{sid}
		pos := map[int64]int{sid: 0}
		for {
			p := parentOf[cur]
			if p <= 0 {
				break
			}
			if startIdx, seen := pos[p]; seen {
				minID := path[startIdx]
				for _, id := range path[startIdx+1:] {
					if id < minID {
						minID = id
					}
				}
				parentOf[minID] = 0
				broken[minID] = true
				break
			}
			pos[p] = len(path)
			path = append(path, p)
			cur = p
		}
	}
	return broken
}

func isPulseListeningState(st SessionState) bool {
	switch st {
	case SessionStateListening, SessionStateBusy, SessionStateHibernated:
		return true
	default:
		return false
	}
}

func resolvePulseTreeScopeMeta(in PulseTreeInput, sessions []PulseTreeSessionInput) (filtered bool, scopeProject string) {
	if in.Scope == PulseScopeAll {
		return false, ""
	}
	if in.Scope == PulseScopeProject {
		target := strings.TrimSpace(in.ProjectFilter)
		if target == "" {
			return false, ""
		}
		for _, s := range sessions {
			if pulseProjectMatches(s, target, "") && strings.TrimSpace(s.Project) != "" {
				return true, strings.TrimSpace(s.Project)
			}
		}
		return true, target
	}
	target := strings.TrimSpace(in.CallerProject)
	targetKey := strings.TrimSpace(in.CallerProjectKey)
	if target == "" && targetKey == "" {
		return false, ""
	}
	if target != "" {
		return true, target
	}
	return true, targetKey
}

func filterPulseTreeScope(
	in PulseTreeInput,
	sessions []PulseTreeSessionInput,
	parentOf map[int64]int64,
) (map[int64]bool, bool, string) {
	included := make(map[int64]bool, len(sessions))
	filtered, scopeProject := resolvePulseTreeScopeMeta(in, sessions)
	if !filtered && in.Scope != PulseScopeProject {
		for _, s := range sessions {
			included[s.SessionID] = true
		}
		return included, false, ""
	}
	if !filtered {
		return included, false, ""
	}

	target := strings.TrimSpace(in.CallerProject)
	targetKey := strings.TrimSpace(in.CallerProjectKey)
	if in.Scope == PulseScopeProject {
		target = strings.TrimSpace(in.ProjectFilter)
		targetKey = ""
	}

	for _, s := range sessions {
		includeByThread := in.Scope == PulseScopeDefault && s.InCallerOpenThread
		if !pulseProjectMatches(s, target, targetKey) && !includeByThread {
			continue
		}
		cur := s.SessionID
		visited := make(map[int64]bool)
		for cur > 0 && !visited[cur] {
			visited[cur] = true
			included[cur] = true
			cur = parentOf[cur]
		}
	}
	return included, true, scopeProject
}

func pulseProjectMatches(s PulseTreeSessionInput, target, targetKey string) bool {
	if targetKey != "" && s.ProjectKey != "" && strings.EqualFold(s.ProjectKey, targetKey) {
		return true
	}
	if target == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(s.Project), target) ||
		strings.EqualFold(strings.TrimSpace(s.ProjectKey), target) ||
		strings.EqualFold(strings.TrimSpace(s.ProjectSheetTitle), target) {
		return true
	}
	targetSlug := NormalizeRepoSlug(target)
	if targetSlug == "" {
		return false
	}
	return NormalizeRepoSlug(s.Project) == targetSlug ||
		NormalizeRepoSlug(s.ProjectSheetTitle) == targetSlug
}

func assemblePulsePersonTrees(
	callerUserID int64,
	sessions []PulseTreeSessionInput,
	resolved map[int64]resolvedPulseSession,
	parentOf map[int64]int64,
	included map[int64]bool,
) []apiv3.PulsePersonTree {
	ownerOrder := make([]int64, 0)
	ownerNames := make(map[int64]string)
	byOwner := make(map[int64][]int64)
	childrenOf := make(map[int64][]int64)
	rootsByOwner := make(map[int64][]int64)

	for _, s := range sessions {
		if !included[s.SessionID] {
			continue
		}
		oid := s.OwnerUserID
		if _, ok := byOwner[oid]; !ok {
			ownerOrder = append(ownerOrder, oid)
			ownerNames[oid] = strings.TrimSpace(s.OwnerName)
		} else if ownerNames[oid] == "" && strings.TrimSpace(s.OwnerName) != "" {
			ownerNames[oid] = strings.TrimSpace(s.OwnerName)
		}
		byOwner[oid] = append(byOwner[oid], s.SessionID)

		p := parentOf[s.SessionID]
		if p > 0 && included[p] && resolved[p].session.OwnerUserID == oid {
			childrenOf[p] = append(childrenOf[p], s.SessionID)
		} else {
			rootsByOwner[oid] = append(rootsByOwner[oid], s.SessionID)
		}
	}

	sort.Slice(ownerOrder, func(i, j int) bool {
		oi, oj := ownerOrder[i], ownerOrder[j]
		if (oi == callerUserID) != (oj == callerUserID) {
			return oi == callerUserID
		}
		ni, nj := strings.ToLower(ownerNames[oi]), strings.ToLower(ownerNames[oj])
		if ni != nj {
			return ni < nj
		}
		return oi < oj
	})

	trees := make([]apiv3.PulsePersonTree, 0, len(ownerOrder))
	for _, oid := range ownerOrder {
		rootIDs := rootsByOwner[oid]
		roots := make([]apiv3.PulseTreeNode, 0, len(rootIDs))
		for _, rid := range rootIDs {
			roots = append(roots, buildPulseTreeNode(rid, resolved, childrenOf))
		}
		trees = append(trees, apiv3.PulsePersonTree{
			OwnerUserID: oid,
			Person:      ownerNames[oid],
			Roots:       roots,
		})
	}
	return trees
}

func buildPulseTreeNode(
	sid int64,
	resolved map[int64]resolvedPulseSession,
	childrenOf map[int64][]int64,
) apiv3.PulseTreeNode {
	r := resolved[sid]
	s := r.session
	var rolePtr *string
	if role := strings.TrimSpace(s.Role); role != "" {
		rolePtr = &role
	}
	var projPtr *string
	if proj := strings.TrimSpace(s.Project); proj != "" {
		projPtr = &proj
	}
	node := apiv3.PulseTreeNode{
		SessionID:     s.SessionID,
		Code:          s.Code,
		Handle:        s.Handle,
		Role:          rolePtr,
		State:         s.State,
		Hibernated:    s.Hibernated || s.State == SessionStateHibernated,
		Project:       projPtr,
		Launcher:      r.launcherLabel,
		LauncherHuman: r.launcherHuman,
		LaunchThread:  r.launchThread,
		Activity:      s.Activity,
	}
	cids := childrenOf[sid]
	if len(cids) > 0 {
		node.Children = make([]apiv3.PulseTreeNode, 0, len(cids))
		for _, cid := range cids {
			node.Children = append(node.Children, buildPulseTreeNode(cid, resolved, childrenOf))
		}
	}
	return node
}

func formatPulseNodeRef(s PulseTreeSessionInput) string {
	if s.Code == "" {
		return s.Handle
	}
	return s.Handle + "#" + s.Code
}
