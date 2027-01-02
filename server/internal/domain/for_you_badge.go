package domain

type ForYouBadgeCounts struct {
	Questions              int
	AutoDepartingQuestions int
	BackgroundQuestions    int
	Decks                  int
	Compactions            int
	JoinRequests           int
	AbandonedHandoffs      int
	Permissions            int
	Disconnections         int
	ProjectAlerts          int
	NewLogins              int
	Enrollments            int
	FactorChanges          int
	PendingAgentInvites    int
	GatewayProposals       int
	LaunchConsents         int
	LaunchRefusals         int
	UnapprovedRepositories int
	SessionEnds            int
	SecretApprovals        int
	SubscriptionRequests   int
	Agreements             int
	StructureRequests      int
}

func ForYouBadge(counts ForYouBadgeCounts) int {
	waitingQuestions := counts.Questions - counts.AutoDepartingQuestions - counts.BackgroundQuestions
	if waitingQuestions < 0 {
		waitingQuestions = 0
	}
	total := waitingQuestions +
		counts.Decks +
		counts.Compactions +
		counts.JoinRequests +
		counts.AbandonedHandoffs +
		counts.Permissions +
		counts.Disconnections +
		counts.ProjectAlerts +
		counts.NewLogins +
		counts.Enrollments +
		counts.FactorChanges +
		counts.PendingAgentInvites +
		counts.GatewayProposals +
		counts.LaunchConsents +
		counts.LaunchRefusals +
		counts.UnapprovedRepositories +
		counts.SessionEnds +
		counts.SecretApprovals + counts.SubscriptionRequests + counts.Agreements + counts.StructureRequests
	if total < 0 {
		return 0
	}
	return total
}
