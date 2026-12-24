package ui

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

const (
	defaultMachineOnlineWindow = 5 * time.Minute
	defaultNetworkWindowHours  = 24
	maxWindowHours             = 720
)

// Stores groups the persistence ports required by the UI service.
type Stores struct {
	Views                 uiports.ViewsRepository
	OverviewViews         uiports.UIOverviewViewsRepository
	TeamContexts          ports.TeamContextRepository
	ToolAccountActions    uiports.ToolAccountActionsRepository
	ToolAccountPrefs      uiports.ToolAccountPreferencesRepository
	MachineActions        uiports.MachineActionsRepository
	MachineInventory      uiports.MachineInventoryRepository
	ThreadPermissions     uiports.UIThreadPermissionsRepository
	ReconnectStreams      uiports.UIReconnectStreamsRepository
	SessionCompact        uiports.UISessionCompactRepository
	ThreadSettings        uiports.UIThreadSettingsRepository
	RepoColors            uiports.UIRepoColorsRepository
	JoinRequestsWrite     uiports.UIJoinRequestsWriteRepository
	Launch                uiports.UILaunchRepository
	LaunchConsent         uiports.LaunchConsentRepository
	Erase                 uiports.UIEraseRepository
	Invitations           uiports.UIInvitationsRepository
	OrgAdmin              uiports.UIOrgAdminRepository
	OrgInvitationsAdmin   uiports.UIOrgInvitationsAdminRepository
	OrgTeamsAdmin         uiports.UIOrgTeamsAdminRepository
	OrgMembers            uiports.UIOrgMembersRepository
	OrgAccountState       uiports.UIOrgAccountStateRepository
	AvailabilitiesRead    uiports.UIAvailabilitiesReadRepository
	TeamAgents            uiports.UITeamAgentsRepository
	AvailabilityLiaison   uiports.UIAvailabilityLiaisonLookupRepository
	AvailabilitiesWrite   uiports.UIAvailabilitiesWriteRepository
	MachineLaunchScope    uiports.UIMachineLaunchScopeRepository
	Questions             uiports.UIQuestionsRepository
	QuestionReminders     uiports.QuestionReminderRepository
	AutoAnswers           uiports.AutoAnswerRepository
	AutoAnswerSettings    uiports.AutoAnswerSettingsRepository
	ThreadAdmin           uiports.UIThreadAdminRepository
	MessageThread         uiports.UIMessageThreadRepository
	ForgeAliases          uiports.UIForgeAliasesRepository
	DataMarks             uiports.UIDataMarksRepository
	Boot                  uiports.UIBootRepository
	Actions               uiports.UIActionsRepository
	Events                uiports.UIEventsRepository
	Presets               uiports.UIPresetsRepository
	Account               uiports.UIAccountRepository
	People                uiports.UIPeopleRepository
	PeopleAdmin           uiports.UIPeopleAdminRepository
	Machines              uiports.UIMachinesRepository
	SessionMeta           uiports.UISessionMetaRepository
	AutoHandoff           uiports.UIAutoHandoffRepository
	Quotas                uiports.UIQuotasRepository
	Recent                uiports.UIRecentRepository
	PresenceActivity      uiports.UIPresenceActivityRepository
	ForYouSections        uiports.UIForYouSectionsRepository
	ForYouThreads         uiports.UIForYouThreadsRepository
	ForYouHistory         uiports.UIForYouHistoryRepository
	OverviewSessions      uiports.UIOverviewSessionsRepository
	OverviewActors        uiports.UIOverviewActorsRepository
	OverviewThreads       uiports.UIOverviewThreadsRepository
	HistoryLives          uiports.UIHistoryLivesRepository
	OverviewThreadMembers uiports.UIOverviewThreadMembersRepository
	OverviewSharing       uiports.UIOverviewSharingRepository
	OverviewWork          uiports.UIOverviewWorkRepository
	Browse                uiports.UIBrowseRepository
	TeamVisibility        uiports.UITeamVisibilityRepository
	Visibility            uiports.UIVisibilityRepository
	ProjectIndex          uiports.UIProjectIndexRepository
	ThreadContext         uiports.UIThreadContextRepository
}

// Service orchestrates projections and operator actions for the web interface
// (/api/v3/ui/*) and /api/v3/selfdoc.
type Service struct {
	stores    Stores
	ephemeral ports.PresenceStore
	clock     ports.Clock
	version   string
}

// NewService constructs a UI Service.
func NewService(stores Stores, clk ports.Clock, version string) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	if version == "" {
		version = "dev"
	}
	return &Service{
		stores:  stores,
		clock:   clk,
		version: version,
	}
}

// SetEphemeralStore attaches the volatile presence store used to check whether
// a handoff successor is currently working.
func (s *Service) SetEphemeralStore(e ports.PresenceStore) {
	s.ephemeral = e
}

// TeamContexts exposes the team context tag repository of the underlying UI repository.
func (s *Service) TeamContexts() ports.TeamContextRepository {
	if s == nil {
		return nil
	}
	return s.stores.TeamContexts
}

// UIOverviewResult bundles aggregate overview counters with server timestamp metadata.
type UIOverviewResult struct {
	Counts      uiports.UIOverviewCounts
	WindowHours int
	ServerTime  time.Time
}

// UINetworkResult bundles the 3D network graph with window and timestamp metadata.
type UINetworkResult struct {
	Graph       uiports.UINetworkGraph
	WindowHours int
	ServerTime  time.Time
}

// UISelfDoc describes the server version, capabilities, and key API routes.
type UISelfDoc struct {
	Version      string            `json:"version"`
	APIVersion   string            `json:"api_version"`
	ServerTime   string            `json:"server_time"`
	Capabilities map[string]any    `json:"capabilities"`
	Routes       map[string]string `json:"routes"`
}

func requireUIActor(actor domain.Actor) (userID int64, isPlatformAdmin bool, err error) {
	if !actor.IsAuthenticated() {
		return 0, false, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required for UI endpoints.",
			"Sign in via POST /api/v3/ui/login.",
		)
	}
	if actor.Kind == domain.ActorOperator && actor.UserID > 0 {
		return actor.UserID, actor.PlatformAdmin, nil
	}
	return 0, false, domain.Forbidden(
		apiv3.CodeNotOperator,
		"Human interface authentication is required for this UI endpoint.",
		"Authenticate with an interface session cookie.",
	)
}

// GetMe returns the signed-in user's profile, organizations, and basic preferences.
func (s *Service) GetMe(ctx context.Context, actor domain.Actor) (uiports.UIUserProfile, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.UIUserProfile{}, err
	}
	profile, err := s.stores.Views.GetUserProfile(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UIUserProfile{}, domain.NotFound(
				apiv3.CodeNotFound,
				"Authenticated user record was not found.",
				"Sign in again with a valid account.",
			)
		}
		return uiports.UIUserProfile{}, err
	}
	return profile, nil
}

// GetForYou aggregates pending requests, enrollments, project alerts, unseen handoffs,
// and unresolved drifts awaiting human review.
func (s *Service) GetForYou(ctx context.Context, actor domain.Actor) (uiports.UIForYouData, error) {
	return s.getForYou(ctx, actor, s.stores.Views.GetForYou)
}

// GetForYouWithoutAlerts loads the For You dashboard data without duplicating
// project alerts or unused drifts when the caller loads alerts through ProjectsService.
func (s *Service) GetForYouWithoutAlerts(ctx context.Context, actor domain.Actor) (uiports.UIForYouData, error) {
	return s.getForYou(ctx, actor, s.stores.Views.GetForYouWithoutAlerts)
}

// ForYouProjectAlerts loads only the open project alerts of the actor.
func (s *Service) ForYouProjectAlerts(ctx context.Context, actor domain.Actor) ([]uiports.UIProjectAlert, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.stores.Views.ListForYouProjectAlerts(ctx, userID)
}

func (s *Service) getForYou(
	ctx context.Context,
	actor domain.Actor,
	load func(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error),
) (uiports.UIForYouData, error) {
	userID, isAdmin, err := requireUIActor(actor)
	if err != nil {
		return uiports.UIForYouData{}, err
	}
	now := s.clock.Now().UTC()
	data, err := load(ctx, userID, isAdmin, now)
	if err != nil {
		return uiports.UIForYouData{}, err
	}
	if len(data.UnseenHandoffs) > 0 {
		data.UnseenHandoffs, err = FilterForYouHandoffs(ctx, data.UnseenHandoffs, s.ephemeral, now)
		data.SuccessorPresenceUnread = !shared.NewUnreadParts(nil).Read(ctx, apiv3.UnreadPartSuccessorPresence, err)
	}
	return data, nil
}

// FilterForYouHandoffs applies the pure domain For You handoff card rule to
// unseen handoffs, enriched with live successor presence when available. A
// failed presence read is returned with the cards decided without it.
func FilterForYouHandoffs(ctx context.Context, unseen []uiports.UIUnseenHandoff, eph ports.PresenceStore, now time.Time) ([]uiports.UIUnseenHandoff, error) {
	var presences map[int64]ports.SessionPresence
	var readErr error
	if eph != nil {
		succIDs := unseenHandoffSuccessorIDs(unseen)
		if len(succIDs) > 0 {
			loaded, err := eph.GetPresences(ctx, succIDs)
			if readErr = err; err == nil {
				presences = loaded
			}
		}
	}
	out := make([]uiports.UIUnseenHandoff, 0, len(unseen))
	for _, h := range unseen {
		var pres *ports.SessionPresence
		if h.SuccessorSessionID != nil && presences != nil {
			if p, ok := presences[*h.SuccessorSessionID]; ok {
				pres = &p
			}
		}
		dec := domain.EvaluateForYouHandoffCard(forYouHandoffFacts(h, pres), now)
		if !dec.Show {
			continue
		}
		h.Silent = dec.Silent
		out = append(out, h)
	}
	return out, readErr
}

func unseenHandoffSuccessorIDs(unseen []uiports.UIUnseenHandoff) []int64 {
	seen := make(map[int64]struct{})
	var ids []int64
	for _, h := range unseen {
		if h.State != domain.HandoffStateDone || h.SuccessorSessionID == nil || *h.SuccessorSessionID <= 0 {
			continue
		}
		id := *h.SuccessorSessionID
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func forYouHandoffFacts(h uiports.UIUnseenHandoff, pres *ports.SessionPresence) domain.ForYouHandoffFacts {
	facts := domain.ForYouHandoffFacts{
		State:                 h.State,
		Seen:                  h.SeenAt != nil,
		AbandonedAt:           h.AbandonedAt,
		DoneAt:                h.DoneAt,
		SessionEnded:          h.SessionEnded,
		LaterHandoffSucceeded: h.LaterHandoffSucceeded,
		HasSuccessor:          h.SuccessorSessionID != nil,
		SuccessorEnded:        h.SuccessorEnded,
		SuccessorWorked:       h.SuccessorWorked,
	}
	if pres != nil {
		facts.SuccessorLastBusyAt = pres.LastBusyAt
		facts.SuccessorPulseState = pres.PulseState
		facts.SuccessorPresence = &domain.PresenceFacts{
			InTurn:        pres.InTurn,
			ActivityState: pres.ActivityState,
			ActivityAt:    pres.ActivityAt,
			LastSeenAt:    pres.LastSeenAt,
			Ended:         h.SuccessorEnded,
		}
	}
	return facts
}

// GetOverview returns high-level UI counters for the signed-in user.
func (s *Service) GetOverview(ctx context.Context, actor domain.Actor, windowHours int) (UIOverviewResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return UIOverviewResult{}, err
	}
	if windowHours < 0 || windowHours > maxWindowHours {
		return UIOverviewResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"window_h must be between 0 and 720.",
			"Pass a valid window_h query parameter (e.g. 3, 24, 168, 720, or 0).",
			apiv3.FieldProblem{Name: "window_h", Problem: "must be between 0 and 720"},
		)
	}
	now := s.clock.Now().UTC()
	counts, err := s.stores.OverviewViews.GetOverviewCounts(ctx, userID, now.Add(-defaultMachineOnlineWindow))
	if err != nil {
		return UIOverviewResult{}, err
	}
	return UIOverviewResult{
		Counts:      counts,
		WindowHours: windowHours,
		ServerTime:  now,
	}, nil
}

// GetNetwork returns the machines, sessions, threads, and links for the 3D network view.
func (s *Service) GetNetwork(ctx context.Context, actor domain.Actor, windowHours int) (UINetworkResult, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return UINetworkResult{}, err
	}
	if windowHours < 0 || windowHours > maxWindowHours {
		return UINetworkResult{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"window_h must be between 0 and 720.",
			"Pass a valid window_h query parameter (e.g. 3, 24, 168, 720, or 0).",
			apiv3.FieldProblem{Name: "window_h", Problem: "must be between 0 and 720"},
		)
	}
	now := s.clock.Now().UTC()
	var since time.Time
	if windowHours > 0 {
		since = now.Add(-time.Duration(windowHours) * time.Hour)
	}
	graph, err := s.stores.OverviewViews.GetNetworkGraph(ctx, userID, since, now.Add(-defaultMachineOnlineWindow))
	if err != nil {
		return UINetworkResult{}, err
	}
	return UINetworkResult{
		Graph:       graph,
		WindowHours: windowHours,
		ServerTime:  now,
	}, nil
}

// ListActivity returns recent audit and activity log entries visible to the user.
func (s *Service) ListActivity(ctx context.Context, actor domain.Actor, filter uiports.UIActivityFilter) ([]uiports.UIActivityEntry, error) {
	userID, isAdmin, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	return s.stores.OverviewViews.ListActivity(ctx, userID, isAdmin, filter)
}

// SelfDoc returns machine-readable self-documentation of server capabilities and key routes.
func (s *Service) SelfDoc() UISelfDoc {
	return UISelfDoc{
		Version:    s.version,
		APIVersion: "v3",
		ServerTime: s.clock.Now().UTC().Format(time.RFC3339Nano),
		Capabilities: map[string]any{
			"sse_ui_events":      true,
			"connector_longpoll": true,
			"projects_directory": true,
			"content_documents":  true,
			"orchestration":      true,
		},
		Routes: map[string]string{
			"health":         "GET /api/v3/health",
			"selfdoc":        "GET /api/v3/selfdoc",
			"capabilities":   "GET /api/v3/capabilities",
			"ui_me":          "GET /api/v3/ui/me",
			"ui_for_you":     "GET /api/v3/ui/for-you",
			"ui_overview":    "GET /api/v3/ui/overview",
			"ui_network":     "GET /api/v3/ui/network",
			"ui_activity":    "GET /api/v3/ui/activity",
			"ui_selfdoc":     "GET /api/v3/ui/selfdoc",
			"ui_events":      "GET /api/v3/ui/events",
			"threads":        "GET /api/v3/threads",
			"sessions":       "GET /api/v3/sessions",
			"machines":       "GET /api/v3/machines",
			"projects":       "GET /api/v3/projects",
			"connector_wait": "POST /api/v3/connector/wait",
		},
	}
}
