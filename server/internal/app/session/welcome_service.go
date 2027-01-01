package session

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type WelcomeOptions struct {
	Short   bool
	Access  string // "api" | "command"
	BaseURL string
}

type WelcomeSheet struct {
	Session domain.SessionDetail
	Data    domain.WelcomeData
	Text    string
	Launch  *sessionports.WelcomeLaunchAction // the launch this session answers, if any
}

func (s *Service) GetWelcome(ctx context.Context, actor domain.Actor, sessionID int64) (WelcomeSheet, error) {
	return s.GetWelcomeWithOptions(ctx, actor, sessionID, WelcomeOptions{})
}

func (s *Service) GetWelcomeWithOptions(ctx context.Context, actor domain.Actor, sessionID int64, opts WelcomeOptions) (WelcomeSheet, error) {
	detail, err := s.loadWelcomeSession(ctx, actor, sessionID)
	if err != nil {
		return WelcomeSheet{}, err
	}
	access, baseURL := normalizeWelcomeAccess(opts)
	now := s.clock.Now().UTC()
	data := s.welcomeBaseData(detail, opts, access, baseURL)
	s.applyWelcomeSessionPresence(ctx, detail.ID, &data)
	extras, err := s.stores.WelcomeContext.GetWelcomeSessionExtras(ctx, detail.ID)
	if err != nil {
		return WelcomeSheet{}, err
	}
	s.applyWelcomeExtras(detail, extras, now, &data)
	launchAct, err := s.stores.WelcomeContext.GetAttachedLaunchAction(ctx, detail.ID, detail.AgentID)
	if err != nil {
		return WelcomeSheet{}, err
	}
	data.Birth = BuildWelcomeBirth(launchAct, extras, detail.RelaunchState)
	data.KeptCode = extras.RelaunchOfCode != nil && *extras.RelaunchOfCode != "" && *extras.RelaunchOfCode == detail.Code
	s.applyWelcomeBirthTaskContract(launchAct, &data)
	if err := s.applyWelcomeInstallationCapabilities(ctx, detail, extras, &data); err != nil {
		return WelcomeSheet{}, err
	}
	if err := s.applyWelcomeSeat(ctx, detail, &data); err != nil {
		return WelcomeSheet{}, err
	}
	if err := s.applyWelcomeTail(ctx, actor, detail, &data, extras, now); err != nil {
		return WelcomeSheet{}, err
	}
	text := domain.RenderWelcomeSheet(data, now)
	return WelcomeSheet{
		Session: detail,
		Data:    data,
		Text:    text,
		Launch:  launchAct,
	}, nil
}

func (s *Service) loadWelcomeSession(ctx context.Context, actor domain.Actor, sessionID int64) (domain.SessionDetail, error) {
	detail, err := s.GetSession(ctx, actor, sessionID)
	if err != nil {
		return domain.SessionDetail{}, err
	}
	if actor.Kind == domain.ActorSession && actor.SessionID != sessionID {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"A session may only read its own welcome sheet.",
			"Target your own session identifier.",
		)
	}
	return detail, nil
}

func normalizeWelcomeAccess(opts WelcomeOptions) (string, string) {
	access := strings.ToLower(strings.TrimSpace(opts.Access))
	switch access {
	case "command", "commande":
		access = "command"
	default:
		access = "api"
	}
	return access, strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
}

func (s *Service) welcomeBaseData(detail domain.SessionDetail, opts WelcomeOptions, access, baseURL string) domain.WelcomeData {
	var rolePtr *string
	if detail.Role != "" {
		r := detail.Role
		rolePtr = &r
	}
	data := domain.WelcomeData{
		Location: s.location,
		Lang:     "en",
		Identity: domain.WelcomeIdentity{
			Handle:      detail.Handle(),
			Name:        detail.AgentName,
			Machine:     detail.MachineName,
			AgentType:   detail.AgentType,
			Repo:        detail.Repo,
			SessionID:   detail.ID,
			SessionCode: detail.Code,
			SessionRole: rolePtr,
		},
		Session: domain.WelcomeSessionInfo{
			ID:            detail.ID,
			Code:          detail.Code,
			Role:          rolePtr,
			WakeMode:      detail.WakeMode,
			EffectiveMode: "poll",
			Adapter:       detail.Adapter,
			StartedAt:     detail.StartedAt,
			RelaunchState: domain.RelaunchState(detail.RelaunchState),
		},
		Birth:       domain.WelcomeBirth{Kind: "manual"},
		Invitations: []domain.WelcomeInvitation{},
		Threads: domain.WelcomeThreads{
			Items:  []domain.WelcomeFreshThread{},
			Others: []domain.WelcomeCompactThread{},
			Unread: []domain.WelcomeCompactThread{},
		},
		Requests: domain.WelcomeRequests{
			Items: []domain.WelcomeRequestItem{},
		},
		Breadcrumbs: domain.WelcomeBreadcrumbs{
			Items: []domain.WelcomeBreadcrumbItem{},
		},
		Stale:                 []domain.WelcomeStaleItem{},
		Gaps:                  domain.WelcomeGaps{Tool: detail.AgentType, Items: []domain.WelcomeGapItem{}},
		SharedExternalThreads: []int64{},
		ClientZDRThreads:      []int64{},
		Rules:                 domain.WelcomeSheetRules(),
		BaseRules:             domain.WelcomeBaseRules(),
		Short:                 opts.Short,
		Access:                access,
		BaseURL:               baseURL,
		SecretProtected:       detail.SecretHash != "",
	}
	if len(detail.TaskContract) > 0 {
		if tc, tcErr := domain.ParseTaskContractJSON(detail.TaskContract); tcErr == nil {
			data.TaskContract = &tc
		}
	}
	if !opts.Short && access == "command" {
		data.Commands = domain.WelcomeMainCommands()
	}
	return data
}

func (s *Service) applyWelcomeSessionPresence(ctx context.Context, sessionID int64, data *domain.WelcomeData) {
	if s.ephemeral == nil {
		return
	}
	cur, err := s.ephemeral.GetPresence(ctx, sessionID)
	if err != nil || cur == nil || cur.Presence == "" || cur.PresenceAt == nil {
		return
	}
	p := domain.PresenceState(cur.Presence)
	data.Session.Presence = &p
	data.Session.PresenceAt = cur.PresenceAt
	if cur.PresenceNote != "" {
		n := cur.PresenceNote
		data.Session.PresenceNote = &n
	}
}

func (s *Service) applyWelcomeExtras(detail domain.SessionDetail, extras sessionports.WelcomeSessionExtras, now time.Time, data *domain.WelcomeData) {
	data.Session.RelaunchOf = extras.RelaunchOf
	data.Session.RelaunchOfCode = extras.RelaunchOfCode
	data.Session.Shell = extras.Shell
	if osVal := ExtractSystemOS(extras.MachineSystem); osVal != "" {
		data.Session.OS = &osVal
	}
	data.Session.EffectiveMode = welcomeEffectiveMode(detail, extras, now)
}

// welcomeEffectiveMode deduces the effective wake-up mode: the session's
// wake_mode if a deliverer beat within the pulse window, else "poll".
func welcomeEffectiveMode(detail domain.SessionDetail, extras sessionports.WelcomeSessionExtras, now time.Time) domain.WakeMode {
	effectiveMode := domain.WakeModePoll
	if extras.Deliverer != nil && *extras.Deliverer != "" && extras.DelivererAt != nil {
		if now.Sub(*extras.DelivererAt).Seconds() <= domain.WelcomePulseWindowSec {
			effectiveMode = detail.WakeMode
		}
	}
	if !effectiveMode.Valid() {
		effectiveMode = domain.WakeModePoll
	}
	return effectiveMode
}

func (s *Service) applyWelcomeBirthTaskContract(launchAct *sessionports.WelcomeLaunchAction, data *domain.WelcomeData) {
	if data.TaskContract != nil || launchAct == nil || len(launchAct.Parameters) == 0 {
		return
	}
	var lp struct {
		TaskContract json.RawMessage `json:"task_contract"`
	}
	if json.Unmarshal(launchAct.Parameters, &lp) == nil && len(lp.TaskContract) > 0 {
		if tc, tcErr := domain.ParseTaskContractJSON(lp.TaskContract); tcErr == nil {
			data.TaskContract = &tc
		}
	}
}

func (s *Service) applyWelcomeInstallationCapabilities(ctx context.Context, detail domain.SessionDetail, extras sessionports.WelcomeSessionExtras, data *domain.WelcomeData) error {
	tool := ResolveSessionTool(extras.SessionCapabilities, detail.AgentType)
	data.Gaps.Tool = tool
	instCapsRaw, err := s.stores.WelcomeContext.GetInstallationCapabilities(ctx, detail.MachineID, tool)
	if err != nil {
		return err
	}
	rawGaps, rawStale, repoPaths := ParseInstallationCapabilities(instCapsRaw)
	data.Gaps.Items = domain.FilterWelcomeGaps(rawGaps, string(data.Birth.Kind))
	folder := detail.CWD
	if folder == "" {
		folder = repoPaths[detail.Repo]
	}
	data.Stale = domain.FilterWelcomeStale(rawStale, folder)
	return nil
}

func (s *Service) applyWelcomeSeat(ctx context.Context, detail domain.SessionDetail, data *domain.WelcomeData) error {
	if s.stores.WelcomeSeats == nil {
		return nil
	}
	seat, err := s.stores.WelcomeSeats.GetWelcomeSeat(ctx, detail.OwnerUserID, detail.ID)
	if err != nil {
		return err
	}
	domain.ApplyWelcomeSeat(data, seat)
	return nil
}

func (s *Service) applyWelcomeTail(ctx context.Context, actor domain.Actor, detail domain.SessionDetail, data *domain.WelcomeData, extras sessionports.WelcomeSessionExtras, now time.Time) error {
	invitations, err := s.stores.WelcomeInbox.ListAcceptedInvitations(ctx, detail.ID)
	if err != nil {
		return err
	}
	data.Invitations = invitations

	// Open threads orientation view (excluding brief message for spawned sessions).
	var briefExclude map[int64]int64
	if data.Birth.Thread != nil && data.Birth.BriefMessageID != nil {
		briefExclude = map[int64]int64{data.Birth.Thread.ID: *data.Birth.BriefMessageID}
	}
	threadRows, err := s.stores.WelcomeInbox.ListWelcomeOpenThreads(ctx, detail.AgentID, detail.ID, domain.WelcomeScanThreads, briefExclude)
	if err != nil {
		return err
	}
	hasHumanThread, err := s.stores.WelcomeContext.HasHumanOpenThread(ctx, detail.AgentID, detail.ID)
	if err != nil {
		return err
	}
	data.HasHumanThread = hasHumanThread
	domain.ApplyWelcomeProfile(data)
	data.Threads = BuildWelcomeThreads(threadRows, detail, now, s.location)
	effectiveMode := data.Session.EffectiveMode

	reqItems, reqTotal, err := s.stores.WelcomeInbox.ListAndMarkWelcomeRequests(ctx, detail.AgentID, detail.ID, domain.WelcomeShownMarks, effectiveMode, now)
	if err != nil {
		return err
	}
	data.Requests = domain.WelcomeRequests{
		Items: reqItems,
		Total: reqTotal,
		More:  reqTotal > len(reqItems),
	}

	bcItems, bcTotal, err := s.stores.WelcomeInbox.ListAndMarkWelcomeBreadcrumbs(ctx, detail.AgentID, detail.ID, domain.WelcomeShownMarks, effectiveMode, now)
	if err != nil {
		return err
	}
	data.Breadcrumbs = domain.WelcomeBreadcrumbs{
		Items: bcItems,
		Total: bcTotal,
		More:  bcTotal > len(bcItems),
	}

	if !extras.IsLiaison {
		repoIn, err := s.stores.WelcomeContext.GetWelcomeRepositoryInput(ctx, detail.OwnerUserID, detail.MachineID, extras.RepositoryID, detail.Repo, detail.CWD)
		if err != nil {
			return err
		}
		data.Repository = domain.BuildWelcomeRepository(repoIn, false, now, data.Access == "command")
	}

	sharedIDs, err := s.stores.WelcomeInbox.ListSharedExternalThreads(ctx, detail.AgentID, detail.ID, detail.OwnerUserID, now)
	if err != nil {
		return err
	}
	data.SharedExternalThreads = sharedIDs

	if data.ClientZDRThreads, err = clientZDRThreads(ctx, s.stores.ThreadZDR, detail.OwnerUserID, detail.ID); err != nil {
		return err
	}

	inboxPending, err := s.stores.WelcomeInbox.CountInboxPending(ctx, detail.AgentID, detail.ID, detail.StartedAt)
	if err != nil {
		return err
	}
	data.InboxPending = inboxPending
	data.Waiting = domain.WelcomeWaiting{
		Requests:       data.Requests.Total,
		Inbox:          inboxPending,
		UnreadMessages: data.Threads.UnreadMessages,
		UnreadThreads:  data.Threads.UnreadThreads,
	}

	askHuman, err := s.stores.WelcomeContext.GetOwnerHuman(ctx, detail.OwnerUserID)
	if err != nil {
		return err
	}
	data.QuestionHuman = askHuman

	// Announcements, last: they are marked received, so nothing may fail after.
	news, err := s.ClaimAgentNews(ctx, actor)
	if err != nil {
		return err
	}
	data.News = make([]string, 0, len(news))
	for _, n := range news {
		data.News = append(data.News, n.Line)
	}
	return nil
}

func clientZDRThreads(ctx context.Context, zdr ports.ThreadZDRRepository, ownerUserID, sessionID int64) ([]int64, error) {
	out := []int64{}
	if ownerUserID <= 0 || zdr == nil {
		return out, nil
	}
	state, err := zdr.LoadThreadZDR(ctx, ownerUserID, ports.ThreadZDRScope{SessionID: sessionID})
	if err != nil || state == nil {
		return out, err
	}
	for _, n := range state.Notices() {
		if len(out) == 0 || out[len(out)-1] != n.ThreadID {
			out = append(out, n.ThreadID)
		}
	}
	return out, nil
}
