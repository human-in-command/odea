package domain

import (
	"cmp"
	"slices"

	"odea/shared/apiv3"
)

const ThreadTeamLimit = 50

type ThreadTeamMember struct {
	SessionID   int64
	AgentID     int64
	RelaunchOf  *int64
	SuccessorID *int64
	Open        bool
	Launched    bool
	Tool        string
	Level       CognitiveLevel
}

func BuildThreadTeam(trees []apiv3.PulsePersonTree, members []ThreadTeamMember) apiv3.ThreadLaunches {
	launched := make(map[int64]bool, len(members))
	visibleMembers := make(map[int64]ThreadTeamMember, len(members))
	replaced := make(map[int64]bool)
	for _, member := range members {
		launched[member.SessionID] = member.Launched
		visibleMembers[member.SessionID] = member
		if member.RelaunchOf != nil {
			replaced[*member.RelaunchOf] = true
		}
	}

	var roots []apiv3.ThreadLaunchNode
	for _, tree := range trees {
		for _, root := range tree.Roots {
			roots = append(roots, threadTeamNodes(root, visibleMembers)...)
		}
	}
	sortThreadTeamNodes(roots)

	named := make(map[int64]bool)
	queue := slices.Clone(roots)
	total := 0
	for next := 0; next < len(queue); next++ {
		total++
		if len(named) < ThreadTeamLimit {
			named[queue[next].SessionID] = true
		}
		queue = append(queue, queue[next].Children...)
	}
	visible := make(map[int64]bool, len(queue))
	for _, node := range queue {
		visible[node.SessionID] = true
	}

	out := apiv3.ThreadLaunches{Sessions: keepThreadTeamNodes(roots, named), Omitted: total - len(named)}
	for _, member := range members {
		if !member.Launched {
			continue
		}
		_, succeeded := launched[derefSessionID(member.SuccessorID)]
		switch {
		case member.Open && !visible[member.SessionID]:
			out.Hidden++
		case !member.Open && !replaced[member.SessionID] && !succeeded:
			out.Ended++
		}
	}
	return out
}

func derefSessionID(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

func threadTeamNodes(node apiv3.PulseTreeNode, members map[int64]ThreadTeamMember) []apiv3.ThreadLaunchNode {
	children := []apiv3.ThreadLaunchNode{}
	for _, child := range node.Children {
		children = append(children, threadTeamNodes(child, members)...)
	}
	sortThreadTeamNodes(children)
	member := members[node.SessionID]
	if !member.Launched {
		return children
	}
	out := apiv3.ThreadLaunchNode{
		SessionID:     node.SessionID,
		Code:          node.Code,
		Handle:        node.Handle,
		Role:          node.Role,
		Tool:          member.Tool,
		State:         node.State,
		Hibernated:    node.Hibernated,
		Launcher:      node.Launcher,
		LauncherHuman: node.LauncherHuman,
		WorkThread:    node.LaunchThread,
		Children:      children,
	}
	if member.Level.Valid() {
		out.Level = &member.Level
	}
	return []apiv3.ThreadLaunchNode{out}
}

func sortThreadTeamNodes(nodes []apiv3.ThreadLaunchNode) {
	slices.SortFunc(nodes, func(left, right apiv3.ThreadLaunchNode) int {
		return cmp.Compare(left.SessionID, right.SessionID)
	})
}

func keepThreadTeamNodes(nodes []apiv3.ThreadLaunchNode, named map[int64]bool) []apiv3.ThreadLaunchNode {
	out := []apiv3.ThreadLaunchNode{}
	for _, node := range nodes {
		if !named[node.SessionID] {
			continue
		}
		node.Children = keepThreadTeamNodes(node.Children, named)
		out = append(out, node)
	}
	return out
}
