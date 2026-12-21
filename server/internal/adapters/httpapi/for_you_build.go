package httpapi

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machineshttp "odea/server/internal/adapters/httpapi/machines"
	projectshttp "odea/server/internal/adapters/httpapi/projects"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

type forYouProjectAlertJSON = httpx.ForYouProjectAlertJSON

// forYouPayloadJSON is the response of GET /api/v3/ui/for-you.
// Lists are always [] (never null); guide is null once an agent has replied;
// refs is absent when there are no questions or no resolved references.
type forYouPayloadJSON struct {
	AbandonedHandoffs      []forYouHandoffJSON                     `json:"abandoned_handoffs"`
	Badge                  int                                     `json:"badge"`
	Compactions            []forYouCompactionJSON                  `json:"compactions"`
	ContextSessions        []forYouContextSessionJSON              `json:"context_sessions"`
	Decks                  []deckInboxItemJSON                     `json:"decks"`
	Disconnections         []forYouDisconnectionJSON               `json:"disconnections"`
	Documents              []deckInboxItemJSON                     `json:"documents"`
	Enrollments            []machineshttp.EnrollmentJSON           `json:"enrollments"`
	FactorChanges          []forYouFactorChangeJSON                `json:"factor_changes"`
	GatewayProposals       []forYouGatewayProposalJSON             `json:"gateway_proposals"`
	Guide                  *domain.NewcomerGuide                   `json:"guide"`
	JoinRequests           []forYouJoinRequestJSON                 `json:"join_requests"`
	NewLogins              []forYouLoginJSON                       `json:"new_logins"`
	PendingAgentInvites    []forYouAgentInviteJSON                 `json:"pending_agent_invites"`
	Permissions            []permissionCard                        `json:"permissions"`
	ProjectAlerts          []forYouProjectAlertJSON                `json:"project_alerts"`
	Questions              []forYouQuestionJSON                    `json:"questions"`
	Refs                   *httpx.TextRefsResponse                 `json:"refs,omitempty"`
	ShortCode              bool                                    `json:"short_code"`
	Threads                []forYouThreadJSON                      `json:"threads"`
	UnapprovedRepositories []machineshttp.ForYouUnapprovedRepoJSON `json:"unapproved_repositories"`
}

// forYouSections are the lists of the For You payload.
type forYouSections struct {
	questions        []forYouQuestionJSON
	threads          []forYouThreadJSON
	documents        []deckInboxItemJSON
	decks            []deckInboxItemJSON
	compactions      []forYouCompactionJSON
	contextSessions  []forYouContextSessionJSON
	joinRequests     []forYouJoinRequestJSON
	handoffs         []forYouHandoffJSON
	permissions      []permissionCard
	disconnections   []forYouDisconnectionJSON
	alerts           []forYouProjectAlertJSON
	newLogins        []forYouLoginJSON
	enrollments      []machineshttp.EnrollmentJSON
	factorChanges    []forYouFactorChangeJSON
	pendingInvites   []forYouAgentInviteJSON
	gatewayProposals []forYouGatewayProposalJSON
}

func (rt *Router) buildUIForYouJSON(ctx context.Context, actor domain.Actor, data uiports.UIForYouData) forYouPayloadJSON {
	now := rt.deps.Clock.Now().UTC()
	timer := httpx.StageTimerFromContext(ctx)
	s := forYouSections{
		questions:        forYouQuestions(data.PendingRequests, now),
		enrollments:      make([]machineshttp.EnrollmentJSON, 0, len(data.PendingEnrollments)),
		threads:          make([]forYouThreadJSON, 0),
		documents:        make([]deckInboxItemJSON, 0),
		decks:            make([]deckInboxItemJSON, 0),
		compactions:      make([]forYouCompactionJSON, 0),
		contextSessions:  make([]forYouContextSessionJSON, 0),
		joinRequests:     make([]forYouJoinRequestJSON, 0),
		permissions:      make([]permissionCard, 0),
		disconnections:   make([]forYouDisconnectionJSON, 0),
		newLogins:        make([]forYouLoginJSON, 0),
		factorChanges:    make([]forYouFactorChangeJSON, 0),
		pendingInvites:   make([]forYouAgentInviteJSON, 0),
		gatewayProposals: make([]forYouGatewayProposalJSON, 0),
	}
	for _, e := range data.PendingEnrollments {
		s.enrollments = append(s.enrollments, machineshttp.EnrollmentToJSON(e, now))
	}
	s.alerts = rt.loadForYouProjectAlerts(ctx, actor, data, now)
	timer.Mark("project_alerts")
	s.handoffs = rt.forYouHandoffs(ctx, data.UnseenHandoffs)

	if rt.deps.DBReady && actor.UserID > 0 {
		rt.loadForYouDatabaseSections(ctx, actor, now, &s, timer)
	}
	rt.applyForYouSpaces(ctx, actor.UserID, &s)
	return rt.forYouPayload(ctx, actor, data, &s)
}

// loadForYouDatabaseSections fills the sections read from the database.
func (rt *Router) loadForYouDatabaseSections(ctx context.Context, actor domain.Actor, now time.Time, s *forYouSections, timer *httpx.StageTimer) {
	s.threads = rt.forYouThreads(ctx, actor)
	timer.Mark("sections")
	s.documents, s.decks = rt.loadForYouDocumentsAndDecks(ctx, actor.UserID, now)
	timer.Mark("documents_decks")
	s.joinRequests = rt.loadForYouJoinRequests(ctx, actor.UserID, now)
	timer.Mark("join_requests")
	rt.loadForYouSimpleSections(ctx, actor.UserID, s)
	s.compactions, s.contextSessions = rt.forYouSessionCards(ctx, actor.UserID, now)
	s.permissions = rt.forYouPermissions(ctx, actor.UserID, now)
}

func (rt *Router) loadForYouSimpleSections(ctx context.Context, userID int64, s *forYouSections) {
	if rt.deps.UI == nil {
		return
	}
	raw, err := rt.deps.UI.ListForYouSimpleSections(ctx, userID)
	if err != nil {
		return
	}
	s.newLogins = mapForYouNewLogins(raw.NewLogins)
	s.factorChanges = mapForYouFactorChanges(raw.FactorChanges)
	s.disconnections = mapForYouDisconnections(raw.Disconnections)
	s.pendingInvites = mapForYouAgentInvites(raw.PendingInvites)
	s.gatewayProposals = mapForYouGatewayProposals(raw.GatewayProposal)
}

// forYouPayload assembles the For You payload: the lists, their badge count,
// and the resolved references of the questions.
func (rt *Router) forYouPayload(ctx context.Context, actor domain.Actor, data uiports.UIForYouData, s *forYouSections) forYouPayloadJSON {
	badge := len(s.questions) + len(s.decks) + len(s.compactions) + len(s.joinRequests) +
		len(s.handoffs) + len(s.permissions) + len(s.disconnections) + len(s.alerts) +
		len(s.newLogins) + len(s.enrollments) + len(s.factorChanges) + len(s.pendingInvites) +
		len(s.gatewayProposals)
	out := forYouPayloadJSON{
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
		NewLogins:              s.newLogins,
		PendingAgentInvites:    s.pendingInvites,
		Permissions:            s.permissions,
		ProjectAlerts:          s.alerts,
		Questions:              s.questions,
		ShortCode:              false,
		Threads:                s.threads,
		UnapprovedRepositories: make([]machineshttp.ForYouUnapprovedRepoJSON, 0),
	}
	if len(s.questions) > 0 {
		out.Refs = rt.reads().ResolveTextRefs(ctx, actor, forYouQuestionRefTexts(s.questions)...)
	}
	return out
}

// applyForYouSpaces derives the work/personal context of every thread-scoped and
// session-scoped card in For You, in one thread batch and one session batch,
// for the interface's context filter.
func (rt *Router) applyForYouSpaces(ctx context.Context, userID int64, s *forYouSections) {
	rt.applyForYouThreadSpaces(ctx, userID, s)
	rt.applyForYouSessionSpaces(ctx, userID, s)
}

func (rt *Router) applyForYouThreadSpaces(ctx context.Context, userID int64, s *forYouSections) {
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
		add(i.ThreadID)
	}
	for _, p := range s.gatewayProposals {
		add(p.ThreadID)
	}
	for _, i := range s.documents {
		add(i.ThreadID)
	}
	for _, i := range s.decks {
		add(i.ThreadID)
	}
	for _, jr := range s.joinRequests {
		add(jr.ThreadID)
	}
	contexts := map[int64]httpx.ThreadContext{}
	if len(ids) > 0 {
		contexts = rt.reads().LoadThreadContexts(ctx, userID, httpx.MapKeys(ids))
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
}

func (rt *Router) applyForYouSessionSpaces(ctx context.Context, userID int64, s *forYouSections) {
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
		spaces = rt.loadSessionSpaces(ctx, userID, httpx.MapKeys(ids))
	}
	httpx.ApplySessionSpaces(s.handoffs, spaces)
	httpx.ApplySessionSpaces(s.contextSessions, spaces)
	httpx.ApplySessionSpaces(s.compactions, spaces)
	for i := range s.permissions {
		s.permissions[i].SetSpaces(spaces[s.permissions[i].SpacedSessionID()])
	}
}

type uiProjectAlertsAdapter struct {
	svc *uiapp.Service
}

func toProjectsUIAlerts(alerts []uiports.UIProjectAlert) []projectshttp.UIProjectAlert {
	out := make([]projectshttp.UIProjectAlert, len(alerts))
	for i, a := range alerts {
		out[i] = projectshttp.UIProjectAlert{
			ID:             a.ID,
			RepositoryID:   a.RepositoryID,
			RepositoryKey:  a.RepositoryKey,
			RepositoryName: a.RepositoryName,
			Spaces:         a.Spaces,
			AllSpaces:      a.AllSpaces,
			Kind:           a.Kind,
			BaseVersion:    a.BaseVersion,
			NewVersion:     a.NewVersion,
			ActorLabel:     a.ActorLabel,
			Reason:         a.Reason,
			CreatedAt:      a.CreatedAt,
		}
	}
	return out
}

func (a uiProjectAlertsAdapter) ForYouProjectAlerts(ctx context.Context, actor domain.Actor) ([]projectshttp.UIProjectAlert, error) {
	alerts, err := a.svc.ForYouProjectAlerts(ctx, actor)
	if err != nil {
		return nil, err
	}
	return toProjectsUIAlerts(alerts), nil
}

func (rt *Router) loadForYouProjectAlerts(ctx context.Context, actor domain.Actor, data uiports.UIForYouData, _ time.Time) []forYouProjectAlertJSON {
	var uiAlerts projectshttp.UIForYouAlertsLookup
	if rt.deps.UI != nil {
		uiAlerts = uiProjectAlertsAdapter{svc: rt.deps.UI}
	}
	return projectshttp.LoadForYouProjectAlerts(ctx, rt.deps.Projects, uiAlerts, actor, toProjectsUIAlerts(data.ProjectAlerts))
}
