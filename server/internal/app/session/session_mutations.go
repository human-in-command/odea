package session

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type PatchSessionInput struct {
	HasRole         bool
	Role            string
	HasPresence     bool
	Presence        string
	HasPresenceNote bool
	PresenceNote    string
}

func (s *Service) PatchSession(ctx context.Context, actor domain.Actor, sessionID int64, in PatchSessionInput) (domain.SessionDetail, error) {
	detail, err := s.loadPatchableSession(ctx, actor, sessionID, in)
	if err != nil {
		return domain.SessionDetail{}, err
	}
	rolePtr, clearRole, err := validatePatchRole(in)
	if err != nil {
		return domain.SessionDetail{}, err
	}
	normPresence, err := normalizePatchPresence(in)
	if err != nil {
		return domain.SessionDetail{}, err
	}
	normNote, err := validatePatchPresenceNote(in)
	if err != nil {
		return domain.SessionDetail{}, err
	}
	now := s.clock.Now().UTC()
	updated := detail
	if in.HasRole {
		updated, err = s.patchSessionRoleTx(ctx, detail, sessionID, rolePtr, clearRole, now)
		if err != nil {
			return domain.SessionDetail{}, err
		}
	}
	s.applyPatchPresence(ctx, sessionID, in, normPresence, normNote, now)
	return updated, nil
}

func (s *Service) ChangeRole(ctx context.Context, actor domain.Actor, sessionID int64, role string) (domain.SessionDetail, error) {
	if strings.TrimSpace(role) == "" {
		return domain.SessionDetail{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Role must be a single line of at most %d characters.", apiv3.RoleMaxLen),
			"Provide a short single-line role.",
			apiv3.FieldProblem{Name: "role", Problem: "must not be empty"},
		)
	}
	return s.PatchSession(ctx, actor, sessionID, PatchSessionInput{HasRole: true, Role: role})
}

func checkOperatorSessionOwner(actor domain.Actor, action domain.SessionActionKind, detail domain.SessionDetail) error {
	if actor.Kind != domain.ActorOperator {
		return nil
	}
	if !domain.CanPerformSessionAction(action, domain.SessionActionRelation{
		Owner: detail.OwnerUserID > 0 && detail.OwnerUserID == actor.UserID,
	}) {
		return domain.Forbidden(
			apiv3.CodeForeignSession,
			"You cannot access a session belonging to another machine.",
			"Use a credential for the owning machine or an operator account.",
		)
	}
	return nil
}

func (s *Service) loadPatchableSession(ctx context.Context, actor domain.Actor, sessionID int64, in PatchSessionInput) (domain.SessionDetail, error) {
	detail, err := s.GetSession(ctx, actor, sessionID)
	if err != nil {
		return domain.SessionDetail{}, err
	}
	if err := checkOperatorSessionOwner(actor, domain.SessionActionChangeRole, detail); err != nil {
		return domain.SessionDetail{}, err
	}
	if actor.Kind == domain.ActorSession && actor.SessionID != sessionID {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"A session may only modify itself.",
			"Target your own session identifier.",
		)
	}
	if detail.EndedAt != nil {
		return domain.SessionDetail{}, domain.Conflict(
			apiv3.CodeSessionEnded,
			fmt.Sprintf("Session %d has already ended.", sessionID),
			"Ended sessions cannot be modified.",
		)
	}
	if !in.HasRole && !in.HasPresence && !in.HasPresenceNote {
		return domain.SessionDetail{}, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"At least one mutable field (role, presence, or presence_note) must be provided.",
			"Provide 'role', 'presence', and/or 'presence_note'.",
		)
	}
	return detail, nil
}

func validatePatchRole(in PatchSessionInput) (*string, bool, error) {
	if !in.HasRole {
		return nil, false, nil
	}
	trimmed := strings.TrimSpace(in.Role)
	if trimmed == "" {
		return nil, true, nil
	}
	if strings.ContainsAny(trimmed, "\r\n") || len([]rune(trimmed)) > 60 {
		return nil, false, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Role must be a single line of at most 60 characters.",
			"Provide a short single-line role.",
			apiv3.FieldProblem{Name: "role", Problem: "must be single-line and <= 60 characters"},
		)
	}
	return &trimmed, false, nil
}

func normalizePatchPresence(in PatchSessionInput) (string, error) {
	if !in.HasPresence {
		return "", nil
	}
	normPresence := strings.ToLower(strings.TrimSpace(in.Presence))
	switch normPresence {
	case "", "available", "busy", "away":
		return normPresence, nil
	case "disponible":
		return "available", nil
	case "occupee":
		return "busy", nil
	case "absente":
		return "away", nil
	default:
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Presence must be one of available, busy, away, or null.",
			"Provide a valid presence value or null to clear it.",
			apiv3.FieldProblem{Name: "presence", Problem: "must be available, busy, away, or null"},
		)
	}
}

func validatePatchPresenceNote(in PatchSessionInput) (string, error) {
	if !in.HasPresenceNote {
		return "", nil
	}
	normNote := strings.TrimSpace(in.PresenceNote)
	if normNote != "" && (strings.ContainsAny(normNote, "\r\n") || len([]rune(normNote)) > 120) {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Presence note must be a single line of at most 120 characters.",
			"Provide a short single-line presence note or null to clear it.",
			apiv3.FieldProblem{Name: "presence_note", Problem: "must be single-line and <= 120 characters"},
		)
	}
	return normNote, nil
}

func (s *Service) patchSessionRoleTx(ctx context.Context, detail domain.SessionDetail, sessionID int64, rolePtr *string, clearRole bool, now time.Time) (domain.SessionDetail, error) {
	var updated domain.SessionDetail
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		u, txErr := s.patchSessionRoleInTx(txCtx, detail, sessionID, rolePtr, clearRole, now)
		updated = u
		return txErr
	})
	if err != nil {
		return domain.SessionDetail{}, err
	}
	return updated, nil
}

type roleHolder struct {
	Code      string `json:"code"`
	Role      string `json:"role"`
	SessionID int64  `json:"session_id"`
}

func (s *Service) patchSessionRoleInTx(txCtx context.Context, detail domain.SessionDetail, sessionID int64, rolePtr *string, clearRole bool, now time.Time) (domain.SessionDetail, error) {
	if rolePtr != nil {
		holder, hErr := s.stores.Bindings.FindRoleHolder(txCtx, detail.AgentID, *rolePtr, sessionID)
		if hErr != nil {
			return domain.SessionDetail{}, hErr
		}
		if holder != nil {
			return domain.SessionDetail{}, domain.Conflict(
				apiv3.CodeRoleTaken,
				fmt.Sprintf("Role %q is already held by open session %q (#%d) of %s.", *rolePtr, holder.Code, holder.ID, detail.Handle()),
				fmt.Sprintf("Choose another role, or ask session %q to change theirs.", holder.Code),
			).WithDetail("role", *rolePtr).
				WithDetail("held_by", roleHolder{Code: holder.Code, Role: holder.Role, SessionID: holder.ID})
		}
	}
	return s.stores.Lifecycle.PatchSession(txCtx, sessionID, rolePtr, clearRole, now)
}

func (s *Service) applyPatchPresence(ctx context.Context, sessionID int64, in PatchSessionInput, normPresence, normNote string, now time.Time) {
	if (!in.HasPresence && !in.HasPresenceNote) || s.ephemeral == nil {
		return
	}
	cur, err := s.ephemeral.GetPresence(ctx, sessionID)
	if err != nil {
		slog.Warn("session: presence read failed, skipping presence patch",
			slog.Int64("session_id", sessionID),
			slog.String("error", err.Error()),
		)
		return
	}
	var next ports.SessionPresence
	if cur != nil {
		next = *cur
	}
	next.SessionID = sessionID
	next.LastSeenAt = now
	tNow := now
	if in.HasPresence {
		if normPresence == "" {
			next.Presence = ""
			next.PresenceNote = ""
			next.PresenceAt = nil
		} else {
			next.Presence = normPresence
			next.PresenceAt = &tNow
			if in.HasPresenceNote {
				next.PresenceNote = normNote
			}
		}
	} else if in.HasPresenceNote {
		next.PresenceNote = normNote
		next.PresenceAt = &tNow
	}
	_ = s.ephemeral.UpsertPresence(ctx, next, presenceTTL)
}

func (s *Service) CloseSession(ctx context.Context, actor domain.Actor, sessionID int64, reason string) (domain.SessionDetail, error) {
	detail, err := s.GetSession(ctx, actor, sessionID)
	if err != nil {
		return domain.SessionDetail{}, err
	}
	if err := checkOperatorSessionOwner(actor, domain.SessionActionStop, detail); err != nil {
		return domain.SessionDetail{}, err
	}
	if actor.Kind == domain.ActorSession && actor.SessionID != sessionID {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeForeignSession,
			"A session may only detach itself.",
			"Target your own session identifier.",
		)
	}
	if detail.EndedAt != nil {
		return detail, nil
	}
	now := s.clock.Now().UTC()
	var closed domain.SessionDetail
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		openAct, findErr := s.stores.Bindings.FindOpenTerminateAction(txCtx, sessionID)
		if findErr != nil {
			return findErr
		}
		var openStop *apiv3.SessionEndReason
		if openAct != nil {
			r, rErr := shared.TerminateActionEndReason(*openAct)
			if rErr != nil {
				return rErr
			}
			openStop = &r
		}
		endReason := domain.ResolveObservedEnd(openStop)
		var txErr error
		closed, txErr = s.stores.Lifecycle.CloseSession(txCtx, sessionID, endReason, now)
		return txErr
	})
	return closed, err
}

type CapabilityDefinition struct {
	ID     string                 `json:"id"`
	Label  string                 `json:"label"`
	Level  domain.CapabilityLevel `json:"level"`
	Scope  domain.CapabilityScope `json:"scope"`
	Method string                 `json:"method"`
}

var capabilityCatalog = []CapabilityDefinition{
	{
		ID:     "odea/session.wake.push",
		Label:  "be woken while idle by Odea",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.livrer",
	},
	{
		ID:     "odea/session.context.read",
		Label:  "report context usage",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.lire_contexte",
	},
	{
		ID:     "odea/session.model.read",
		Label:  "report current model",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.lire_modele",
	},
	{
		ID:     "odea/session.busy.read",
		Label:  "report whether it is mid-turn or idle",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.lire_etat_du_tour",
	},
	{
		ID:     "odea/session.activity.read",
		Label:  "report whether it is working, waiting on someone, or idle",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.lire_activite",
	},
	{
		ID:     "odea/session.tokens.read",
		Label:  "count tokens consumed",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.lire_tokens",
	},
	{
		ID:     "odea/session.permission.answer",
		Label:  "receive permission answers from Odea",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.repondre_permission",
	},
	{
		ID:     "odea/session.compact.trigger",
		Label:  "compact on request from Odea",
		Level:  "tool",
		Scope:  "session",
		Method: "AdaptateurOutil.compacter",
	},
	{
		ID:     "odea/host.session.spawn",
		Label:  "spawn a session on the host",
		Level:  "tool",
		Scope:  "installation",
		Method: "AdaptateurOutil.lancer",
	},
	{
		ID:     "odea/session.terminate",
		Label:  "terminate a session spawned by Odea",
		Level:  "tool",
		Scope:  "installation",
		Method: "AdaptateurOutil.terminer",
	},
	{
		ID:     "odea/session.effort.set",
		Label:  "change reasoning effort of a live session",
		Level:  "tool",
		Scope:  "installation",
		Method: "AdaptateurOutil.poser_raisonnement",
	},
	{
		ID:     "odea/host.sessions.list",
		Label:  "list live sessions on the host",
		Level:  "tool",
		Scope:  "installation",
		Method: "AdaptateurOutil.lister_sessions",
	},
	{
		ID:     "odea/host.models.list",
		Label:  "list tool models",
		Level:  "tool",
		Scope:  "installation",
		Method: "AdaptateurOutil.catalogue_modeles",
	},
	{
		ID:     "odea/host.tool.update",
		Label:  "update a tool on the host",
		Level:  "tool",
		Scope:  "installation",
		Method: "AdaptateurOutil.mettre_a_jour",
	},
	{
		ID:     "odea/host.fs.browse",
		Label:  "browse host directories",
		Level:  "machine",
		Scope:  "machine",
		Method: "AdaptateurMachine.parcourir",
	},
	{
		ID:     "odea/account.quota.read",
		Label:  "read account quotas",
		Level:  "provider",
		Scope:  "account",
		Method: "AdaptateurFournisseur.lire_quotas",
	},
}

type ServerCapabilitiesFeatures struct {
	Enrollment bool `json:"enrollment"`
	Machines   bool `json:"machines"`
	Metrics    bool `json:"metrics"`
	Sessions   bool `json:"sessions"`
	Welcome    bool `json:"welcome"`
}

type ServerCapabilities struct {
	APIVersion    string                     `json:"api_version"`
	Auth          []string                   `json:"auth"`
	Capabilities  []CapabilityDefinition     `json:"capabilities"`
	Contract      int                        `json:"contract"`
	Features      ServerCapabilitiesFeatures `json:"features"`
	ServerVersion string                     `json:"server_version"`
	Version       int                        `json:"version"`
}

func (s *Service) Capabilities() ServerCapabilities {
	ver := s.version
	if ver == "" {
		ver = "dev"
	}
	caps := make([]CapabilityDefinition, len(capabilityCatalog))
	copy(caps, capabilityCatalog)
	return ServerCapabilities{
		Version:       2,
		Contract:      1,
		Capabilities:  caps,
		APIVersion:    "v3",
		ServerVersion: ver,
		Features: ServerCapabilitiesFeatures{
			Enrollment: true,
			Sessions:   true,
			Welcome:    true,
			Machines:   true,
			Metrics:    true,
		},
		Auth: []string{
			"machine_token",
			"session_header",
			"interface_cookie",
			"gateway_token",
		},
	}
}
