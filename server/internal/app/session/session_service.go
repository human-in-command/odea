package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

const (
	sessionCodeAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	presenceTTL         = 5 * time.Minute
)

type DeclareSessionInput struct {
	AgentType  string
	Adapter    string
	Name       string
	Repo       string
	Role       string
	SessionKey string
	WakeMode   string
	PID        *int
	CWD        string
	Remote     string
	RepoRoot   string
	// FolderProof and PathCaseInsensitive come from the connector: the proof of the
	// session's git root folder and whether the machine's filesystem ignores path case.
	FolderProof         string
	PathCaseInsensitive bool
	ActionID            *int64
	// SecretHash and PreviousSecretHash are the hashes of the secrets sent with
	// the declaration; "" when not sent. The secrets stop at the HTTP boundary.
	SecretHash         domain.SessionSecretHash
	PreviousSecretHash domain.SessionSecretHash
}

type SpawnAttacher interface {
	AttachDeclaredSession(ctx context.Context, machineID int64, sess domain.SessionDetail, actionID *int64) error
}

type DeclareSessionResult struct {
	Session        domain.SessionDetail
	Outcome        string // "created", "attached", or "resumed"
	RelaunchOf     *int64
	RelaunchOfCode string
	RepositoryID   *int64
	Ignored        []domain.SessionIgnoredField
	SecretOutcome  apiv3.SessionSecretOutcome
}

type Stores struct {
	Lifecycle      sessionports.Lifecycle
	Bindings       sessionports.SessionBindings
	Queries        sessionports.Queries
	Secrets        sessionports.SessionSecrets
	News           sessionports.AgentNewsRepository
	WelcomeContext sessionports.WelcomeContextRepository
	WelcomeSeats   sessionports.WelcomeSeatRepository
	WelcomeInbox   sessionports.WelcomeInboxRepository
	Activity       sessionports.SessionActivityRepository
	Capabilities   sessionports.SessionCapabilitiesRepository
	Pulse          sessionports.SessionPulseRepository
	PulseWakeups   sessionports.SessionPulseWakeupRepository
	ThreadTeam     sessionports.SessionThreadTeamRepository
	Support        sessionports.SessionSupportRepository
	Candidates     sessionports.SessionCandidatesRepository
	UIList         sessionports.SessionUIListRepository
	Takeovers      sessionports.SessionTakeoverRepository
	Shades         sessionports.SessionShadeRepository
	Usage          sessionports.SessionUsageRepository
	LaunchUsage    sessionports.SessionLaunchUsageRepository
	AccountUsage   sessionports.AccountUsageRepository
	UsageBatch     sessionports.SessionUsageBatchRepository
	AdminMeta      sessionports.ConnectorSessionMetaRepository
	ThreadZDR      ports.ThreadZDRRepository
	Installations  sessionports.InstallationLookup
}

type Service struct {
	tx            ports.TxManager
	stores        Stores
	ephemeral     ports.PresenceStore
	clock         ports.Clock
	version       string
	spawnAttacher SpawnAttacher
	location      *time.Location
}

// SetLocation sets the instance time zone of the times shown in the welcome
// sheet (default UTC).
func (s *Service) SetLocation(loc *time.Location) {
	s.location = loc
}

func (s *Service) SetSpawnAttacher(attacher SpawnAttacher) {
	s.spawnAttacher = attacher
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	ephemeral ports.PresenceStore,
	clk ports.Clock,
	version string,
) *Service {
	return &Service{
		tx:        tx,
		stores:    stores,
		ephemeral: ephemeral,
		clock:     clk,
		version:   version,
	}
}

// DeclareSession creates a new session (or resumes an active session matching
// session_key) on the authenticated machine.
func (s *Service) DeclareSession(ctx context.Context, actor domain.Actor, in DeclareSessionInput) (DeclareSessionResult, error) {
	idn, err := validateDeclareSessionInput(actor, in)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	now := s.clock.Now().UTC()
	res, err := s.declareSessionTx(ctx, actor, in, idn, now)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	s.recordDeclaredSessionPresence(ctx, res, now)
	if s.mayAnswerLaunch(in, idn) {
		_ = s.spawnAttacher.AttachDeclaredSession(ctx, actor.MachineID, res.Session, in.ActionID)
		if refreshed, getErr := s.stores.Queries.GetSessionByID(ctx, res.Session.ID); getErr == nil { // best effort: the declaration is saved and answered as written
			res.Session = refreshed
		}
		s.acceptInvitationsAfterLaunch(ctx, res, now)
	}
	return res, nil
}

func (s *Service) mayAnswerLaunch(in DeclareSessionInput, idn declareSessionIdentity) bool {
	return s.spawnAttacher != nil && (in.ActionID != nil || idn.sessionKey != "")
}

// The line of an accepted invitation names the session by its code, which a
// handoff gives only at attachment (#3111).
func (s *Service) acceptInvitationsAfterLaunch(ctx context.Context, res DeclareSessionResult, now time.Time) {
	if res.Outcome == "attached" {
		return
	}
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.tx.WithinTx(bounded, func(txCtx context.Context) error {
		_, err := s.stores.Bindings.AcceptPendingInvitations(txCtx, res.Session.AgentID, res.Session.ID, now)
		return err
	}); err != nil {
		slog.Warn("session: pending invitations left waiting",
			slog.Int64("session_id", res.Session.ID),
			slog.String("error", err.Error()),
		)
	}
}

type declareSessionIdentity struct {
	agentType   string
	adapter     string
	repo        string
	name        string
	role        string
	rawRemote   string
	cleanRemote string
	cleanRoot   string
	cleanCWD    string
	folder      domain.ArrivalFolder
	sessionKey  string
	wakeMode    domain.WakeMode
}

func validateDeclareSessionInput(actor domain.Actor, in DeclareSessionInput) (declareSessionIdentity, error) {
	if actor.MachineID <= 0 {
		return declareSessionIdentity{}, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"A machine token is required to declare a session.",
			"Authenticate with X-Odea-Token from an enrolled machine.",
		)
	}
	agentType := domain.CanonicalAgentType(in.AgentType)
	if agentType == "" {
		agentType = domain.CanonicalAgentType(in.Adapter)
	}
	if agentType == "" {
		agentType = "agent"
	}
	// A session is never a human: human-authored messages are what approve
	// high-impact actions (the max launch level), so a connector cannot
	// declare one.
	if domain.IsHumanAgentType(agentType) {
		return declareSessionIdentity{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"A session cannot be declared with the human agent type.",
			"Declare the session with its tool's agent type (claude-code, codex, gemini, ...).",
			apiv3.FieldProblem{Name: "agent_type", Problem: "human is reserved for people"},
		)
	}
	adapter := strings.TrimSpace(in.Adapter)
	if adapter == "" {
		adapter = agentType
	}
	repo := domain.NormalizeRepositorySlug(in.Repo)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		if domain.AgentTypeNature(agentType) == domain.AgentNatureApplication {
			return declareSessionIdentity{}, domain.InvalidInput(
				apiv3.CodeIncompleteIdentity,
				"An application session must declare an explicit name.",
				"Provide a non-empty 'name' between 2 and 63 characters.",
				apiv3.FieldProblem{Name: "name", Problem: "is required for application agents"},
			)
		}
		name = domain.DerivedAgentName(agentType, repo)
	}
	if len(name) < 2 || len(name) > 63 {
		return declareSessionIdentity{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Agent name must be between 2 and 63 characters.",
			"Provide a valid agent name between 2 and 63 characters.",
			apiv3.FieldProblem{Name: "name", Problem: "must be between 2 and 63 characters"},
		)
	}
	role := strings.TrimSpace(in.Role)
	if role != "" && (strings.ContainsAny(role, "\r\n") || utf8.RuneCountInString(role) > apiv3.RoleMaxLen) {
		return declareSessionIdentity{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Role must be a single line of at most %d characters.", apiv3.RoleMaxLen),
			"Provide a short single-line role.",
			apiv3.FieldProblem{Name: "role", Problem: fmt.Sprintf("must be single-line and <= %d characters", apiv3.RoleMaxLen)},
		)
	}
	rawRemote := strings.TrimSpace(in.Remote)
	return declareSessionIdentity{
		agentType:   agentType,
		adapter:     adapter,
		repo:        repo,
		name:        name,
		role:        role,
		rawRemote:   rawRemote,
		cleanRemote: domain.NormalizeRemote(rawRemote, nil),
		cleanRoot:   domain.TruncateRunes(strings.TrimSpace(in.RepoRoot), 1024),
		cleanCWD:    strings.TrimSpace(in.CWD),
		folder:      domain.ArrivalFolder{Proof: domain.TruncateRunes(strings.TrimSpace(in.FolderProof), 200), CaseInsensitive: in.PathCaseInsensitive},
		sessionKey:  strings.TrimSpace(in.SessionKey),
		wakeMode:    declareWakeMode(in.WakeMode, agentType, adapter),
	}, nil
}

func declareWakeMode(rawWakeMode, agentType, adapter string) domain.WakeMode {
	switch strings.ToLower(strings.TrimSpace(rawWakeMode)) {
	case "poussee", "push":
		return domain.WakeModePush
	case "sondage", "poll":
		return domain.WakeModePoll
	default:
		if domain.AgentTypeNature(agentType) == domain.AgentNatureApplication || adapter == "poll" || adapter == "sondage" || adapter == "api" {
			return domain.WakeModePoll
		}
		return domain.WakeModePush
	}
}

func (s *Service) declareSessionTx(ctx context.Context, actor domain.Actor, in DeclareSessionInput, idn declareSessionIdentity, now time.Time) (DeclareSessionResult, error) {
	var res DeclareSessionResult
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		r, txErr := s.declareSessionInTx(txCtx, actor, in, idn, now)
		res = r
		return txErr
	})
	if err != nil {
		return DeclareSessionResult{}, err
	}
	return res, nil
}

func (s *Service) declareSessionInTx(txCtx context.Context, actor domain.Actor, in DeclareSessionInput, idn declareSessionIdentity, now time.Time) (DeclareSessionResult, error) {
	if idn.sessionKey != "" {
		open, err := s.stores.Lifecycle.FindActiveSessionByKey(txCtx, actor.MachineID, idn.sessionKey)
		if err == nil {
			return s.attachDeclaredSessionInTx(txCtx, actor, in, idn, open, now)
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return DeclareSessionResult{}, err
		}
	}
	return s.createDeclaredSessionInTx(txCtx, actor, in, idn, now)
}

func (s *Service) attachDeclaredSessionInTx(txCtx context.Context, actor domain.Actor, in DeclareSessionInput, idn declareSessionIdentity, open domain.SessionDetail, now time.Time) (DeclareSessionResult, error) {
	existing, decision, err := s.proveOpenSessionInTx(txCtx, open, in)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	var ignored []domain.SessionIgnoredField
	var fillRole *string
	if existing.Role == "" && idn.role != "" {
		holder, hErr := s.stores.Bindings.FindRoleHolder(txCtx, existing.AgentID, idn.role, existing.ID)
		if hErr != nil {
			return DeclareSessionResult{}, hErr
		}
		if holder != nil {
			ignored = append(ignored, domain.SessionIgnoredField{
				Field:     "role",
				Announced: idn.role,
				Applied:   existing.Role,
				HeldBy: &domain.RoleHolderSummary{
					SessionID: holder.ID,
					Code:      holder.Code,
					Role:      holder.Role,
				},
				Why: fmt.Sprintf("Role %q is already held by open session %q (#%d) of %s.", idn.role, holder.Code, holder.ID, existing.Handle()),
			})
		} else {
			rCopy := idn.role
			fillRole = &rCopy
		}
	}
	attached, err := s.stores.Lifecycle.UpdateSessionAttachment(txCtx, existing.ID, in.PID, idn.cleanCWD, idn.cleanRemote, idn.cleanRoot, fillRole, now)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	repoID, err := s.stores.Bindings.ResolveAndLinkRepository(txCtx, actor.UserID, attached.ID, actor.MachineName, idn.rawRemote, idn.cleanRoot, idn.cleanCWD, idn.folder)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	return DeclareSessionResult{
		Session:       attached,
		Outcome:       "attached",
		RepositoryID:  repoID,
		Ignored:       append(ignored, ungrantedByDecision(decision, in)...),
		SecretOutcome: decision.Outcome,
	}, nil
}

func (s *Service) createDeclaredSessionInTx(txCtx context.Context, actor domain.Actor, in DeclareSessionInput, idn declareSessionIdentity, now time.Time) (DeclareSessionResult, error) {
	agent, err := s.stores.Bindings.GetOrCreateAgent(txCtx, actor.MachineID, idn.agentType, idn.name, idn.repo, now)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	var ignored []domain.SessionIgnoredField
	roleToCreate := idn.role
	if roleToCreate != "" {
		holder, hErr := s.stores.Bindings.FindRoleHolder(txCtx, agent.ID, roleToCreate, 0)
		if hErr != nil {
			return DeclareSessionResult{}, hErr
		}
		if holder != nil {
			ignored = append(ignored, domain.SessionIgnoredField{
				Field:     "role",
				Announced: roleToCreate,
				Applied:   "",
				HeldBy: &domain.RoleHolderSummary{
					SessionID: holder.ID,
					Code:      holder.Code,
					Role:      holder.Role,
				},
				Why: fmt.Sprintf("Role %q is already held by open session %q (#%d) of %s@%s.", roleToCreate, holder.Code, holder.ID, agent.Name, actor.MachineName),
			})
			roleToCreate = ""
		}
	}
	instID, accID, err := s.resolveDeclaredSessionAccount(txCtx, actor.MachineID, idn)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	resumable, decision, err := s.judgeNewSessionInTx(txCtx, agent.ID, idn.sessionKey, in)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	created, err := s.allocateDeclaredSessionCode(txCtx, actor, in, idn, agent, roleToCreate, instID, accID, now)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	outcome := "created"
	var relaunchOf *int64
	var relaunchOfCode string
	if decision.Action == domain.SessionDeclarationCreateAndResume {
		if err := s.stores.Lifecycle.LinkResumedSession(txCtx, resumable.ID, created.ID, now); err != nil {
			return DeclareSessionResult{}, err
		}
		outcome, relaunchOf, relaunchOfCode = "resumed", &resumable.ID, resumable.Code
		created.RelaunchState = "restarted"
		resumed, err := s.stores.Queries.GetSessionByID(txCtx, created.ID)
		if err != nil {
			return DeclareSessionResult{}, err
		}
		created.Code = resumed.Code
	}
	if !s.mayAnswerLaunch(in, idn) {
		if _, err := s.stores.Bindings.AcceptPendingInvitations(txCtx, agent.ID, created.ID, now); err != nil {
			return DeclareSessionResult{}, err
		}
	}
	repoID, err := s.stores.Bindings.ResolveAndLinkRepository(txCtx, actor.UserID, created.ID, actor.MachineName, idn.rawRemote, idn.cleanRoot, idn.cleanCWD, idn.folder)
	if err != nil {
		return DeclareSessionResult{}, err
	}
	if s.stores.Shades != nil {
		if err := s.stores.Shades.AssignSessionShade(txCtx, created.ID); err != nil {
			return DeclareSessionResult{}, err
		}
	}
	return DeclareSessionResult{
		Session: domain.SessionDetail{
			Session:     created,
			AgentName:   agent.Name,
			AgentType:   agent.AgentType,
			Repo:        agent.Repo,
			MachineID:   actor.MachineID,
			MachineName: actor.MachineName,
			OwnerUserID: actor.UserID,
		},
		Outcome:        outcome,
		RelaunchOf:     relaunchOf,
		RelaunchOfCode: relaunchOfCode,
		RepositoryID:   repoID,
		Ignored:        append(ignored, ungrantedByDecision(decision, in)...),
		SecretOutcome:  decision.Outcome,
	}, nil
}

func (s *Service) resolveDeclaredSessionAccount(ctx context.Context, machineID int64, idn declareSessionIdentity) (*int64, *int64, error) {
	if s.stores.Installations == nil || machineID <= 0 {
		return nil, nil, nil
	}
	cat := domain.ActiveModelCatalog()
	tried := make(map[string]bool, 4)
	for _, raw := range []string{idn.adapter, idn.agentType} {
		for _, candidate := range []string{cat.NormalizeToolAlias(raw), strings.TrimSpace(raw)} {
			key := strings.ToLower(strings.TrimSpace(candidate))
			if key == "" || tried[key] {
				continue
			}
			tried[key] = true
			inst, err := s.stores.Installations.FindInstallationByMachineAndTool(ctx, machineID, candidate)
			if err == nil {
				instID, accID := domain.ResolveSessionAccountAtCreation(inst)
				return instID, accID, nil
			}
			if !errors.Is(err, domain.ErrNotFound) {
				return nil, nil, err
			}
		}
	}
	return nil, nil, nil
}

func (s *Service) allocateDeclaredSessionCode(txCtx context.Context, actor domain.Actor, in DeclareSessionInput, idn declareSessionIdentity, agent domain.Agent, roleToCreate string, instID, accID *int64, now time.Time) (domain.Session, error) {
	var created domain.Session
	for attempt := 0; attempt < 10; attempt++ {
		code, err := shared.RandomFromAlphabet(sessionCodeAlphabet, 5)
		if err != nil {
			return domain.Session{}, err
		}
		if !domain.CanBeSessionCode(code) {
			continue
		}
		created, err = s.stores.Lifecycle.CreateSession(txCtx, domain.Session{
			AgentID:        agent.ID,
			Code:           code,
			Role:           roleToCreate,
			SessionKey:     idn.sessionKey,
			Adapter:        idn.adapter,
			WakeMode:       idn.wakeMode,
			StartedAt:      now,
			LastSeenAt:     now,
			PID:            in.PID,
			CWD:            idn.cleanCWD,
			RepoRemote:     idn.cleanRemote,
			RepoRoot:       idn.cleanRoot,
			InstallationID: instID,
			ToolAccountID:  accID,
			// Its welcome sheet is current: nothing to announce.
			NewsThrough: domain.LatestAgentNewsID(),
			SecretHash:  in.SecretHash,
		})
		if err == nil {
			break
		}
		if !errors.Is(err, domain.ErrConflict) {
			return domain.Session{}, err
		}
	}
	if created.ID == 0 {
		return domain.Session{}, fmt.Errorf("allocate unique session code: %w", domain.ErrConflict)
	}
	return created, nil
}

func (s *Service) recordDeclaredSessionPresence(ctx context.Context, res DeclareSessionResult, now time.Time) {
	// Record volatile live presence outside the SQL transaction without wiping
	// existing activity or turn fields when attaching to an open session.
	if s.ephemeral == nil {
		return
	}
	var p ports.SessionPresence
	if res.Outcome == "attached" {
		cur, err := s.ephemeral.GetPresence(ctx, res.Session.ID)
		if err != nil {
			slog.Warn("session: presence read failed, skipping presence update",
				slog.Int64("session_id", res.Session.ID),
				slog.String("error", err.Error()),
			)
			return
		}
		if cur != nil {
			p = *cur
		}
	}
	p.SessionID = res.Session.ID
	p.LastSeenAt = now
	if p.Presence == "" {
		p.Presence = "available"
	}
	if p.ActivityState == "" {
		p.ActivityState = "idle"
	}
	_ = s.ephemeral.UpsertPresence(ctx, p, presenceTTL)
}

func (s *Service) GetSession(ctx context.Context, actor domain.Actor, sessionID int64) (domain.SessionDetail, error) {
	if !actor.IsAuthenticated() {
		return domain.SessionDetail{}, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required.",
			"Provide a valid machine token or interface session.",
		)
	}
	detail, err := s.stores.Queries.GetSessionByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.SessionDetail{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier and retry.",
			).WithResource("session", sessionID)
		}
		return domain.SessionDetail{}, err
	}
	if actor.Kind == domain.ActorOperator {
		if !domain.CanReadWorkingResource(domain.WorkingReadProjectWork, domain.WorkingReadRelation{
			Owner: detail.OwnerUserID > 0 && detail.OwnerUserID == actor.UserID,
		}) {
			return domain.SessionDetail{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", sessionID),
				"Verify the session identifier and retry.",
			).WithResource("session", sessionID)
		}
	} else if detail.MachineID != actor.MachineID {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"You cannot access a session belonging to another machine.",
			"Use a credential for the owning machine or an operator account.",
		)
	}
	return detail, nil
}

func (s *Service) ListConnectorSessions(ctx context.Context, actor domain.Actor) ([]domain.SessionDetail, error) {
	if actor.MachineID <= 0 {
		return nil, domain.Forbidden(
			apiv3.CodeConnectorOnly,
			"A machine token is required to list connector sessions.",
			"Authenticate with X-Odea-Token from an enrolled machine.",
		)
	}
	return s.stores.Queries.ListActiveSessions(ctx, domain.SessionFilter{
		MachineID: actor.MachineID,
	})
}

func (s *Service) ListSessions(ctx context.Context, actor domain.Actor) ([]domain.SessionDetail, error) {
	if !actor.IsAuthenticated() {
		return nil, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"Authentication is required to list sessions.",
			"Provide a valid machine token or interface session.",
		)
	}
	if actor.UserID <= 0 {
		return []domain.SessionDetail{}, nil
	}
	return s.stores.Queries.ListActiveSessions(ctx, domain.SessionFilter{
		OwnerUserID: actor.UserID,
	})
}
