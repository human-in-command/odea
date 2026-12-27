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
	AbandonedHandoffs      []forYouHandoffJSON              `json:"abandoned_handoffs"`
	Badge                  int                              `json:"badge"`
	Compactions            []ForYouCompactionJSON           `json:"compactions"`
	ContextSessions        []ForYouContextSessionJSON       `json:"context_sessions"`
	Decks                  []DeckInboxItemJSON              `json:"decks"`
	Disconnections         []forYouDisconnectionJSON        `json:"disconnections"`
	Documents              []DeckInboxItemJSON              `json:"documents"`
	Enrollments            []httpx.EnrollmentJSON           `json:"enrollments"`
	FactorChanges          []ForYouFactorChangeJSON         `json:"factor_changes"`
	GatewayProposals       []forYouGatewayProposalJSON      `json:"gateway_proposals"`
	Guide                  *domain.NewcomerGuide            `json:"guide"`
	JoinRequests           []ForYouJoinRequestJSON          `json:"join_requests"`
	LaunchConsents         []apiv3.LaunchConsentCard        `json:"launch_consents"`
	NewLogins              []forYouLoginJSON                `json:"new_logins"`
	PendingAgentInvites    []forYouAgentInviteJSON          `json:"pending_agent_invites"`
	Permissions            []httpx.PermissionCard           `json:"permissions"`
	ProjectAlerts          []forYouProjectAlertJSON         `json:"project_alerts"`
	Questions              []ForYouQuestionJSON             `json:"questions"`
	Refs                   *httpx.TextRefsResponse          `json:"refs,omitempty"`
	ShortCode              bool                             `json:"short_code"`
	Threads                []forYouThreadJSON               `json:"threads"`
	UnapprovedRepositories []httpx.ForYouUnapprovedRepoJSON `json:"unapproved_repositories"`
	Unread                 []apiv3.UnreadPart               `json:"unread,omitempty"`
}

// forYouSections are the lists of the For You payload.
type forYouSections struct {
	questions        []ForYouQuestionJSON
	threads          []forYouThreadJSON
	documents        []DeckInboxItemJSON
	decks            []DeckInboxItemJSON
	compactions      []ForYouCompactionJSON
	contextSessions  []ForYouContextSessionJSON
	joinRequests     []ForYouJoinRequestJSON
	handoffs         []forYouHandoffJSON
	permissions      []httpx.PermissionCard
	disconnections   []forYouDisconnectionJSON
	alerts           []forYouProjectAlertJSON
	newLogins        []forYouLoginJSON
	enrollments      []httpx.EnrollmentJSON
	factorChanges    []ForYouFactorChangeJSON
	pendingInvites   []forYouAgentInviteJSON
	gatewayProposals []forYouGatewayProposalJSON
	launchConsents   []apiv3.LaunchConsentCard
	presenceErr      error
	// unread names the parts of the context reads that could not be read.
	unread *uiapp.UnreadParts
}

// BuildUIForYouJSON builds the For You response payload for actor from data.
func (h *Handler) BuildUIForYouJSON(ctx context.Context, actor domain.Actor, data uiports.UIForYouData) ForYouPayloadJSON {
	now := h.deps.Clock.Now().UTC()
	timer := httpx.StageTimerFromContext(ctx)
	s := forYouSections{
		unread:           uiapp.NewUnreadParts(h.deps.Logger),
		questions:        forYouQuestions(data.PendingRequests, now),
		enrollments:      make([]httpx.EnrollmentJSON, 0, len(data.PendingEnrollments)),
		threads:          make([]forYouThreadJSON, 0),
		documents:        make([]DeckInboxItemJSON, 0),
		decks:            make([]DeckInboxItemJSON, 0),
		compactions:      make([]ForYouCompactionJSON, 0),
		contextSessions:  make([]ForYouContextSessionJSON, 0),
		joinRequests:     make([]ForYouJoinRequestJSON, 0),
		permissions:      make([]httpx.PermissionCard, 0),
		disconnections:   make([]forYouDisconnectionJSON, 0),
		newLogins:        make([]forYouLoginJSON, 0),
		factorChanges:    make([]ForYouFactorChangeJSON, 0),
		pendingInvites:   make([]forYouAgentInviteJSON, 0),
		gatewayProposals: make([]forYouGatewayProposalJSON, 0),
		launchConsents:   make([]apiv3.LaunchConsentCard, 0),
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
	h.applyForYouSpaces(ctx, actor.UserID, &s)
	h.applyForYouItemContext(ctx, actor.UserID, &s)
	timer.Mark("spaces")
	return h.forYouPayload(ctx, actor, data, &s)
}

// loadForYouDatabaseSections fills the sections read from the database.
func (h *Handler) loadForYouDatabaseSections(ctx context.Context, actor domain.Actor, now time.Time, s *forYouSections, timer *httpx.StageTimer) {
	s.threads = h.forYouThreads(ctx, actor)
	timer.Mark("threads")
	s.documents, s.decks = h.loadForYouDocumentsAndDecks(ctx, actor.UserID, now)
	timer.Mark("documents_decks")
	h.loadForYouSections(ctx, actor.UserID, now, s)
	s.compactions, s.contextSessions = h.ForYouSessionCards(ctx, actor.UserID, now)
	s.launchConsents = h.forYouLaunchConsents(ctx, actor.UserID)
	timer.Mark("sections")
}

func (h *Handler) loadForYouSections(ctx context.Context, userID int64, now time.Time, s *forYouSections) {
	if h.deps.UI == nil {
		s.permissions = h.appendPermissionWaitCards(ctx, userID, nil)
		return
	}
	raw, err := h.deps.UI.ListForYouSections(ctx, userID, now.Add(-48*time.Hour), now)
	if err != nil {
		s.permissions = h.appendPermissionWaitCards(ctx, userID, nil)
		return
	}
	s.newLogins = mapForYouNewLogins(raw.NewLogins)
	s.factorChanges = mapForYouFactorChanges(raw.FactorChanges)
	s.disconnections = mapForYouDisconnections(raw.Disconnections)
	s.pendingInvites = mapForYouAgentInvites(raw.PendingInvites)
	s.gatewayProposals = mapForYouGatewayProposals(raw.GatewayProposal)
	s.joinRequests = h.buildForYouJoinRequests(ctx, userID, raw.JoinRequests)
	s.permissions = h.buildForYouPermissions(ctx, userID, raw.OpenPermissions)
}

// forYouPayload assembles the For You payload: the lists, their badge count,
// and the resolved references of the questions.
func (h *Handler) forYouPayload(ctx context.Context, actor domain.Actor, data uiports.UIForYouData, s *forYouSections) ForYouPayloadJSON {
	badge := len(s.questions) + len(s.decks) + len(s.compactions) + len(s.joinRequests) +
		len(s.handoffs) + len(s.permissions) + len(s.disconnections) + len(s.alerts) +
		len(s.newLogins) + len(s.enrollments) + len(s.factorChanges) + len(s.pendingInvites) +
		len(s.gatewayProposals) + len(s.launchConsents) -
		// A card about to be answered automatically waits for nobody.
		h.markAutoDepartures(ctx, s.questions)
	out := ForYouPayloadJSON{
		AbandonedHandoffs:      s.handoffs,
		Badge:                  badge,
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
		NewLogins:              s.newLogins,
		PendingAgentInvites:    s.pendingInvites,
		Permissions:            s.permissions,
		ProjectAlerts:          s.alerts,
		Questions:              s.questions,
		ShortCode:              false,
		Threads:                s.threads,
		UnapprovedRepositories: make([]httpx.ForYouUnapprovedRepoJSON, 0),
	}
	if s.presenceErr != nil && h.deps.Logger != nil {
		h.deps.Logger.WarnContext(ctx, "successor presence could not be read", "error", s.presenceErr)
	}
	// The service filtered the handoffs once already: either pass can fail.
	if s.presenceErr != nil || data.SuccessorPresenceUnread {
		out.Unread = []apiv3.UnreadPart{apiv3.UnreadPartSuccessorPresence}
	}
	// The context reads name their own parts: an unreadable project index hides the
	// cards it places under a filter instead of passing them off as absent.
	out.Unread = append(out.Unread, s.unread.List()...)
	if len(s.questions) > 0 {
		out.Refs = h.reads().ResolveTextRefs(ctx, actor, ForYouQuestionRefTexts(s.questions)...)
	}
	return out
}

// applyForYouSpaces derives the work/personal context of every thread-scoped and
// session-scoped card in For You, in one thread batch and one session batch,
// for the interface's context filter.
func (h *Handler) applyForYouSpaces(ctx context.Context, userID int64, s *forYouSections) {
	h.applyForYouThreadSpaces(ctx, userID, s)
	h.applyForYouSessionSpaces(ctx, userID, s)
}

func (h *Handler) applyForYouThreadSpaces(ctx context.Context, userID int64, s *forYouSections) {
	ids := make(map[int64]struct{})
	add := func(id int64) {
		if id > 0 {
			ids[id] = struct{}{}
		}
	}
	for _, t := range s.threads {
		add(t.ThreadID)
	}
	for _, q := range s.questions {
		add(q.ThreadID)
	}
	for _, i := range s.pendingInvites {
		add(i.ThreadOrZero())
	}
	for _, p := range s.gatewayProposals {
		add(p.ThreadOrZero())
	}
	for _, i := range s.documents {
		add(i.ThreadID)
	}
	for _, i := range s.decks {
		add(i.ThreadID)
	}
	for _, jr := range s.joinRequests {
		add(jr.ThreadOrZero())
	}
	contexts := map[int64]httpx.ThreadContext{}
	if len(ids) > 0 {
		contexts = h.reads().LoadThreadContexts(ctx, userID, httpx.MapKeys(ids))
		for _, c := range contexts {
			s.unread.Add(c.Unread...)
		}
	}
	for i := range s.threads {
		s.threads[i].SetContext(contexts[s.threads[i].ThreadID])
	}
	httpx.ApplyThreadSpaces(s.questions, contexts)
	httpx.ApplyThreadSpaces(s.pendingInvites, contexts)
	httpx.ApplyThreadSpaces(s.gatewayProposals, contexts)
	httpx.ApplyThreadSpaces(s.documents, contexts)
	httpx.ApplyThreadSpaces(s.decks, contexts)
	httpx.ApplyThreadSpaces(s.joinRequests, contexts)
	if len(s.decks) > 0 || len(s.documents) > 0 {
		repoSlots, repoColors := h.loadRepoColorSlots(ctx, userID)
		applyDeckThreadProjectsAndColors(s.decks, contexts, repoSlots, repoColors)
		applyDeckThreadProjectsAndColors(s.documents, contexts, repoSlots, repoColors)
	}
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
		slot, hex := projectSlotAndHex(projects[0], repoSlots, repoColors)
		items[i].ColorSlot = &slot
		if hex != "" {
			items[i].ColorHex = hex
		}
	}
}

func projectSlotAndHex(name string, repoSlots map[string]int, repoColors map[string]string) (int, string) {
	key := domain.ProjectIslandKey(domain.ProjectIndexRepo{DisplayName: name})
	slotKey := key
	if slotKey == "" {
		slotKey = name
	}
	slot := domain.RepoColorSlotFromKey(slotKey)
	if s, ok := repoSlots[key]; ok {
		slot = s
	} else if s, ok := repoSlots[name]; ok {
		slot = s
	}
	if hex := repoColors[key]; hex != "" {
		return slot, hex
	}
	return slot, repoColors[name]
}

func (h *Handler) applyForYouSessionSpaces(ctx context.Context, userID int64, s *forYouSections) {
	ids := make(map[int64]struct{})
	add := func(id int64) {
		if id > 0 {
			ids[id] = struct{}{}
		}
	}
	for _, h := range s.handoffs {
		add(h.SessionID)
	}
	for _, c := range s.contextSessions {
		add(c.SessionID)
	}
	for _, c := range s.compactions {
		add(c.session)
	}
	for _, p := range s.permissions {
		add(p.SpacedSessionID())
	}
	spaces := map[int64]domain.SpaceSet{}
	if len(ids) > 0 {
		readSpaces, unread := h.LoadSessionSpaces(ctx, userID, httpx.MapKeys(ids))
		spaces = readSpaces
		s.unread.Add(unread...)
	}
	httpx.ApplySessionSpaces(s.handoffs, spaces)
	httpx.ApplySessionSpaces(s.contextSessions, spaces)
	httpx.ApplySessionSpaces(s.compactions, spaces)
	for i := range s.permissions {
		s.permissions[i].SetSpaces(spaces[s.permissions[i].SpacedSessionID()])
	}
}

// LoadForYouProjectAlerts resolves project alert cards for For You via the configured bridge.
func (h *Handler) LoadForYouProjectAlerts(ctx context.Context, actor domain.Actor, data uiports.UIForYouData, _ time.Time) []forYouProjectAlertJSON {
	if h.deps.LoadForYouProjectAlerts != nil {
		return h.deps.LoadForYouProjectAlerts(ctx, actor, data.ProjectAlerts)
	}
	return make([]forYouProjectAlertJSON, 0)
}
