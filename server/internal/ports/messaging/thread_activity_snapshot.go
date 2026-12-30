package messaging

type ThreadActivity struct {
	Sessions []OpenActivitySessionRow
	Edges    []SpawnActionEdgeRow
	Nodes    []RelevantThreadNodeRow
}
