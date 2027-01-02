package ui

import (
	"context"
	uiapp "odea/server/internal/app/ui"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type forYouProjectAlertJSON = httpx.ForYouProjectAlertJSON

// ForYouPayloadJSON is the response of GET /api/v3/ui/for-you.
// Lists are always [] (never null); guide is null once an agent has replied;
// refs is absent when there are no questions or no resolved references.
type ForYouPayloadJSON struct {
	AbandonedHandoffs      []forYouHandoffJSON                `json:"abandoned_handoffs"`
	Agreements             []apiv3.Agreement                  `json:"agreements"`
	Badge                  int                                `json:"badge"`
	Compactions            []ForYouCompactionJSON             `json:"compactions"`
	ContextSessions        []ForYouContextSessionJSON         `json:"context_sessions"`
	Decks                  []DeckInboxItemJSON                `json:"decks"`
	Disconnections         []forYouDisconnectionJSON          `json:"disconnections"`
	Documents              []DeckInboxItemJSON                `json:"documents"`
	Enrollments            []httpx.EnrollmentJSON             `json:"enrollments"`
	FactorChanges          []ForYouFactorChangeJSON           `json:"factor_changes"`
	GatewayProposals       []forYouGatewayProposalJSON        `json:"gateway_proposals"`
	Guide                  *domain.NewcomerGuide              `json:"guide"`
	JoinRequests           []ForYouJoinRequestJSON            `json:"join_requests"`
	LaunchConsents         []apiv3.LaunchConsentCard          `json:"launch_consents"`
	LaunchRefusals         []ForYouLaunchRefusalJSON          `json:"launch_refusals"`
	NewLogins              []forYouLoginJSON                  `json:"new_logins"`
	PendingAgentInvites    []forYouAgentInviteJSON            `json:"pending_agent_invites"`
	Permissions            []httpx.PermissionCard             `json:"permissions"`
	ProjectAlerts          []forYouProjectAlertJSON           `json:"project_alerts"`
	Questions              []ForYouQuestionJSON               `json:"questions"`
	Refs                   *httpx.TextRefsResponse            `json:"refs,omitempty"`
	SecretApprovals        []ForYouSecretApprovalJSON         `json:"secret_approvals"`
	SessionEnds            []ForYouSessionEndJSON             `json:"session_ends"`
	ShortCode              bool                               `json:"short_code"`
	StructureRequests      []httpx.ForYouStructureRequestJSON `json:"structure_requests"`
	SubscriptionRequests   []ForYouSubscriptionRequestJSON    `json:"subscription_requests"`
	Threads                []forYouThreadJSON                 `json:"threads"`
	Tints                  *apiv3.ThreadTints                 `json:"tints,omitempty"`
	UnapprovedRepositories []httpx.ForYouUnapprovedRepoJSON   `json:"unapproved_repositories"`
	Unread                 []apiv3.UnreadPart                 `json:"unread,omitempty"`
}

// forYouSections are the lists of the For You payload.
type forYouSections struct {
	questions            []ForYouQuestionJSON
	threads              []forYouThreadJSON
	documents            []DeckInboxItemJSON
	decks                []DeckInboxItemJSON
	compactions          []ForYouCompactionJSON
	contextSessions      []ForYouContextSessionJSON
	joinRequests         []ForYouJoinRequestJSON
	handoffs             []forYouHandoffJSON
	permissions          []httpx.PermissionCard
	disconnections       []forYouDisconnectionJSON
	alerts               []forYouProjectAlertJSON
	newLogins            []forYouLoginJSON
	enrollments          []httpx.EnrollmentJSON
	factorChanges        []ForYouFactorChangeJSON
	pendingInvites       []forYouAgentInviteJSON
	gatewayProposals     []forYouGatewayProposalJSON
	launchConsents       []apiv3.LaunchConsentCard
	launchRefusals       []ForYouLaunchRefusalJSON
	sessionEnds          []ForYouSessionEndJSON
	secretApprovals      []ForYouSecretApprovalJSON
	subscriptionRequests []ForYouSubscriptionRequestJSON
	presenceErr          error
	// unread names the parts of the context reads that could not be read.
	unread *uiapp.UnreadParts
}

func (h *Handler) BuildUIForYouJSON(ctx context.Context, actor domain.Actor, data uiports.UIForYouData) ForYouPayloadJSON {
	now := h.deps.Clock.Now().UTC()
	timer := httpx.StageTimerFromContext(ctx)
	s := forYouSections{
		unread:               uiapp.NewUnreadParts(h.deps.Logger),
		questions:            forYouQuestions(data.PendingRequests, now),
		enrollments:          make([]httpx.EnrollmentJSON, 0, len(data.PendingEnrollments)),
		threads:              make([]forYouThreadJSON, 0),
		documents:            make([]DeckInboxItemJSON, 0),
		decks:                make([]DeckInboxItemJSON, 0),
		compactions:          make([]ForYouCompactionJSON, 0),
		contextSessions:      make([]ForYouContextSessionJSON, 0),
		joinRequests:         make([]ForYouJoinRequestJSON, 0),
		permissions:          make([]httpx.PermissionCard, 0),
		disconnections:       make([]forYouDisconnectionJSON, 0),
		newLogins:            make([]forYouLoginJSON, 0),
		factorChanges:        make([]ForYouFactorChangeJSON, 0),
		pendingInvites:       make([]forYouAgentInviteJSON, 0),
		gatewayProposals:     make([]forYouGatewayProposalJSON, 0),
		launchConsents:       make([]apiv3.LaunchConsentCard, 0),
		launchRefusals:       forYouLaunchRefusals(data.LaunchRefusals),
		sessionEnds:          make([]ForYouSessionEndJSON, 0),
		secretApprovals:      make([]ForYouSecretApprovalJSON, 0),
		subscriptionRequests: make([]ForYouSubscriptionRequestJSON, 0),
	}
	for _, e := range data.PendingEnrollments {
		s.enrollments = append(s.enrollments, httpx.EnrollmentToJSON(e, now))
	}
	s.alerts = h.LoadForYouProjectAlerts(ctx, actor, data, now)
	timer.Mark("project_alerts")
	s.handoffs, s.presenceErr = h.forYouHandoffs(ctx, data.UnseenHandoffs)

	if h.deps.DBReady && actor.UserID > 0 {
		h.loadForYouDatabaseSections(ctx, actor, now, &s, timer)
	}
	h.applyForYouCardContexts(ctx, actor.UserID, &s)
	timer.Mark("spaces")
	return h.forYouPayload(ctx, actor, data, &s)
}

func (h *Handler) loadForYouDatabaseSections(ctx context.Context, actor domain.Actor, now time.Time, s *forYouSections, timer *httpx.StageTimer) {
	s.threads = h.forYouThreads(ctx, actor)
	timer.Mark("threads")
	s.documents, s.decks = h.loadForYouDocumentsAndDecks(ctx, actor.UserID, now)
	timer.Mark("documents_decks")
	extras := h.loadForYouSections(ctx, actor.UserID, now, s)
	s.compactions, s.contextSessions = h.ForYouSessionCards(ctx, actor.UserID, now)
	s.launchConsents = h.forYouSectionConsents(ctx, actor.UserID, extras)
	s.sessionEnds, s.secretApprovals, s.subscriptionRequests = h.forYouOwnerCards(ctx, actor.UserID)
	timer.Mark("sections")
}

func (h *Handler) loadForYouSections(ctx context.Context, userID int64, now time.Time, s *forYouSections) *uiports.UIForYouSectionExtras {
	if h.deps.UI == nil {
		s.permissions = appendPermissionWaitCards(nil, h.LoadOpenPermissionWaitCards(ctx, userID))
		return nil
	}
	raw, err := h.deps.UI.ListForYouSections(ctx, userID, now.Add(-48*time.Hour), now)
	if err != nil {
		s.permissions = appendPermissionWaitCards(nil, h.LoadOpenPermissionWaitCards(ctx, userID))
		return nil
	}
	s.newLogins = mapForYouNewLogins(raw.NewLogins)
	s.factorChanges = mapForYouFactorChanges(raw.FactorChanges)
	s.disconnections = mapForYouDisconnections(raw.Disconnections)
	s.pendingInvites = mapForYouAgentInvites(raw.PendingInvites)
	s.gatewayProposals = mapForYouGatewayProposals(raw.GatewayProposal)
	s.joinRequests = h.buildForYouJoinRequests(ctx, userID, raw.JoinRequests)
	s.permissions = buildForYouPermissions(raw.OpenPermissions, h.forYouWaitCards(ctx, userID, raw.Extras))
	if raw.Extras != nil {
		seedRepoColorMemo(ctx, userID, raw.Extras.RepoColors)
	}
	return raw.Extras
}

func (h *Handler) forYouWaitCards(ctx context.Context, userID int64, extras *uiports.UIForYouSectionExtras) []uiports.PermissionWaitCard {
	if extras == nil {
		return h.LoadOpenPermissionWaitCards(ctx, userID)
	}
	if extras.WaitCardsErr != nil {
		return nil
	}
	return extras.WaitCards
}

func (h *Handler) forYouSectionConsents(ctx context.Context, userID int64, extras *uiports.UIForYouSectionExtras) []apiv3.LaunchConsentCard {
	if extras == nil {
		return h.forYouLaunchConsents(ctx, userID)
	}
	cards, err := make([]apiv3.LaunchConsentCard, 0), extras.ConsentErr
	if err == nil {
		cards, err = h.deps.UI.ForYouLaunchConsentCards(ctx, userID, extras.Consent)
	}
	if err != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.WarnContext(ctx, "launch consent cards could not be read", "error", err)
		}
		return make([]apiv3.LaunchConsentCard, 0)
	}
	return cards
}

// The lists and the resolved references; the badge is computed once, after space filtering and
// unapproved repository loading.
func (h *Handler) forYouPayload(ctx context.Context, actor domain.Actor, data uiports.UIForYouData, s *forYouSections) ForYouPayloadJSON {
	h.markAutoDepartures(ctx, s.questions)
	out := ForYouPayloadJSON{
		AbandonedHandoffs:      s.handoffs,
		Agreements:             h.forYouAgreements(ctx, actor),
		Compactions:            s.compactions,
		ContextSessions:        s.contextSessions,
		Decks:                  s.decks,
		Disconnections:         s.disconnections,
		Documents:              s.documents,
		Enrollments:            s.enrollments,
		FactorChanges:          s.factorChanges,
		GatewayProposals:       s.gatewayProposals,
		Guide:                  data.Guide,
		JoinRequests:           s.joinRequests,
		LaunchConsents:         s.launchConsents,
		LaunchRefusals:         s.launchRefusals,
		NewLogins:              s.newLogins,
		PendingAgentInvites:    s.pendingInvites,
		Permissions:            s.permissions,
		ProjectAlerts:          s.alerts,
		Questions:              s.questions,
		SecretApprovals:        s.secretApprovals,
		SubscriptionRequests:   s.subscriptionRequests,
		SessionEnds:            s.sessionEnds,
		ShortCode:              false,
		StructureRequests:      make([]httpx.ForYouStructureRequestJSON, 0),
		Threads:                s.threads,
		Tints:                  h.cardTints(ctx, actor.UserID, questionAuthors(s.questions)),
		UnapprovedRepositories: make([]httpx.ForYouUnapprovedRepoJSON, 0),
	}
	applyQuestionColors(out.Tints, out.Questions)
	if s.presenceErr != nil && h.deps.Logger != nil {
		h.deps.Logger.WarnContext(ctx, "successor presence could not be read", "error", s.presenceErr)
	}
	// The service filtered the handoffs once already: either pass can fail.
	if s.presenceErr != nil || data.SuccessorPresenceUnread {
		out.Unread = []apiv3.UnreadPart{apiv3.UnreadPartSuccessorPresence}
	}
	// An unreadable project index hides the cards it places under a filter, rather than passing
	// them off as absent.
	out.Unread = append(out.Unread, s.unread.List()...)
	if len(s.questions) > 0 {
		out.Refs = h.reads().ResolveTextRefs(ctx, actor, ForYouQuestionRefTexts(s.questions)...)
	}
	return out
}

func applyDeckThreadProjectsAndColors(
	items []DeckInboxItemJSON,
	contexts map[int64]httpx.ThreadContext,
	repoSlots map[string]int,
	repoColors map[string]string,
) {
	for i := range items {
		projects := contexts[items[i].ThreadID].Projects
		if len(projects) == 0 {
			continue
		}
		pCopy := append([]string(nil), projects...)
		items[i].ContextProjects = &pCopy
		slot, hex := domain.ProjectColor(projects[0], repoSlots, repoColors)
		items[i].ColorSlot = &slot
		if hex != "" {
			items[i].ColorHex = hex
		}
	}
}

func (h *Handler) LoadForYouProjectAlerts(ctx context.Context, actor domain.Actor, data uiports.UIForYouData, _ time.Time) []forYouProjectAlertJSON {
	if h.deps.LoadForYouProjectAlerts != nil {
		return h.deps.LoadForYouProjectAlerts(ctx, actor, data.ProjectAlerts)
	}
	return make([]forYouProjectAlertJSON, 0)
}
