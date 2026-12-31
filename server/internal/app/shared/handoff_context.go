package shared

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// The reads a successor's brief is built from. Each one is secondary: a
// handoff never fails for it.
type (
	handoffInventoryReader interface {
		BuildSessionThreadInventory(ctx context.Context, sessionID, agentID int64, now time.Time) ([]domain.HandoffThreadInventory, error)
		ListAliveSpawnedSessions(ctx context.Context, sessionID int64) ([]domain.HandoffLaunchedSession, int, error)
	}
	handoffOriginReader interface {
		ResolveHandoffOriginalContext(ctx context.Context, sessionID int64) (string, string, error)
	}
	handoffLastNoteReader interface {
		ResolveHandoffLastKnownNote(ctx context.Context, sessionID int64) (string, time.Time, error)
	}
	handoffTeamReader interface {
		TakesPartInTeamThread(ctx context.Context, sessionID int64) (bool, error)
	}
)

// HandoffSources are the stores of those reads; a nil one is not asked.
type HandoffSources struct {
	Inventory  handoffInventoryReader
	Origin     handoffOriginReader
	LastNote   handoffLastNoteReader
	Team       handoffTeamReader
	Presence   ports.PresenceStore
	Logger     *slog.Logger
	SecretKeys *domain.SecretKeyRing
}

// HandoffPredecessor is the session being taken over. Role and Brief are what
// is kept when the original ones cannot be resolved.
type HandoffPredecessor struct {
	SessionID int64
	AgentID   int64
	Role      string
	Brief     string
}

type HandoffContext struct {
	OriginalRole    string
	OriginalBrief   string
	LastKnownNote   string
	LastKnownNoteAt time.Time
	threads         []domain.HandoffThreadInventory
	launched        []domain.HandoffLaunchedSession
	launchedOmitted int
	unread          domain.HandoffUnread
	teamNotice      bool
}

// Load reads the context of a successor's brief. Call it outside any
// transaction: PostgreSQL refuses every statement after a failed one.
func (src HandoffSources) Load(ctx context.Context, p HandoffPredecessor, now time.Time) HandoffContext {
	logger := src.Logger
	if logger == nil {
		logger = slog.Default()
	}
	failed := func(part string, err error) bool {
		if err != nil {
			logger.LogAttrs(ctx, slog.LevelWarn, "part of a handoff brief could not be read",
				slog.Int64("session", p.SessionID), slog.String("part", part), slog.String("error", err.Error()))
		}
		return err != nil
	}
	c := HandoffContext{OriginalRole: strings.TrimSpace(p.Role), OriginalBrief: strings.TrimSpace(p.Brief)}
	if src.Inventory != nil {
		threads, err := src.Inventory.BuildSessionThreadInventory(ctx, p.SessionID, p.AgentID, now)
		if c.unread.Threads = failed("threads", err); !c.unread.Threads {
			DecryptHandoffInventoryAttachments(src.SecretKeys, threads)
			c.threads = threads
		}
		launched, omitted, err := src.Inventory.ListAliveSpawnedSessions(ctx, p.SessionID)
		if c.unread.Launched = failed("spawned_sessions", err); !c.unread.Launched {
			enrichLaunchedSessionStates(ctx, src.Presence, launched, p.SessionID, logger)
			c.launched, c.launchedOmitted = launched, omitted
		}
	}
	if src.Origin != nil {
		role, brief, err := src.Origin.ResolveHandoffOriginalContext(ctx, p.SessionID)
		if c.unread.Original = failed("original_brief", err); !c.unread.Original {
			if role = strings.TrimSpace(role); role != "" {
				c.OriginalRole = role
			}
			if brief = strings.TrimSpace(brief); brief != "" {
				c.OriginalBrief = brief
			}
		}
	}
	if src.LastNote != nil {
		note, at, err := src.LastNote.ResolveHandoffLastKnownNote(ctx, p.SessionID)
		if !failed("last_handoff_note", err) {
			c.LastKnownNote, c.LastKnownNoteAt = note, at
		}
	}
	if src.Team != nil {
		inTeam, err := src.Team.TakesPartInTeamThread(ctx, p.SessionID)
		// Unknown counts as in a team: the warning costs less than its absence.
		c.teamNotice = failed("team_threads", err) || inTeam
	}
	return c
}

// Instruction renders the successor's brief: in says who hands over to whom and
// why, the context fills the rest.
func (c HandoffContext) Instruction(in domain.HandoffInstructionInput) string {
	in.OriginalRole, in.OriginalBrief = c.OriginalRole, c.OriginalBrief
	in.Threads, in.Launched, in.Unread = c.threads, c.launched, c.unread
	in.LaunchedOmitted = c.launchedOmitted
	in.LastKnownNote = c.LastKnownNote
	if at := c.LastKnownNoteAt; !at.IsZero() {
		in.LastKnownNoteAt = &at
	}
	brief := domain.BuildSuccessorInstruction(in)
	if c.teamNotice {
		brief = domain.TeamSessionNotice + "\n\n" + brief
	}
	return brief
}

// DecryptHandoffInventoryAttachments decrypts attachment names in place when a key ring is configured (#1838).
func DecryptHandoffInventoryAttachments(ring *domain.SecretKeyRing, threads []domain.HandoffThreadInventory) {
	if ring == nil {
		return
	}
	for i := range threads {
		for j := range threads[i].Attachments {
			att := &threads[i].Attachments[j]
			if att.ContentKeyID == nil {
				continue
			}
			if name, err := domain.DecryptAttachmentName(*ring, threads[i].ID, att.ContentKeyID, att.Name); err == nil {
				att.Name = name
			}
		}
	}
}

func enrichLaunchedSessionStates(
	ctx context.Context,
	presence ports.PresenceStore,
	launched []domain.HandoffLaunchedSession,
	parentSessionID int64,
	logger *slog.Logger,
) {
	if presence == nil || len(launched) == 0 {
		return
	}
	var ids []int64
	for _, l := range launched {
		if l.SessionID > 0 {
			ids = append(ids, l.SessionID)
		}
	}
	if len(ids) == 0 {
		return
	}
	presences, err := presence.GetPresences(ctx, ids)
	if err != nil {
		logger.LogAttrs(ctx, slog.LevelWarn, "child session presence could not be read",
			slog.Int64("session", parentSessionID), slog.String("error", err.Error()))
		return
	}
	for i := range launched {
		if launched[i].SessionID <= 0 {
			continue
		}
		pres, ok := presences[launched[i].SessionID]
		inTurn := ok && domain.SessionPresenceIsInTurn(pres.InTurn, pres.ActivityState, pres.PulseState)
		launched[i].State = domain.ClassifyChildSessionState(launched[i].State, inTurn)
	}
}
