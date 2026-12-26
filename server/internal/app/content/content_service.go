package content

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// Service core: struct, constructor, shared authorization and
// notification helpers used across the content domain files.

const gatewayCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type Stores struct {
	Threads            contentports.ThreadScopeRepository
	ThreadAgents       contentports.ThreadAgentRepository
	ThreadMessages     contentports.ThreadMessageRepository
	Documents          contentports.DocumentRepository
	Attachments        contentports.AttachmentRepository
	AttachmentArchive  contentports.AttachmentArchiveRepository
	Decks              contentports.DeckReadRepository
	DeckBulk           contentports.DeckBulkReadRepository
	DeckLifecycle      contentports.DeckLifecycleRepository
	DeckMetadata       contentports.DeckMetadataRepository
	DeckReads          contentports.DeckReadStateRepository
	Blocks             contentports.BlockCoreRepository
	BlockFeedback      contentports.BlockFeedbackRepository
	BlockReads         contentports.BlockReadRepository
	BlockMoves         contentports.BlockMoveRepository
	BlockPanels        contentports.BlockPanelRepository
	BlockArchives      contentports.BlockArchiveRepository
	BlockCorrections   contentports.BlockCorrectionRepository
	ProposalAccepts    contentports.ProposalAcceptRepository
	BlockEditReads     contentports.BlockEditReadRepository
	BlockEditWrites    contentports.BlockEditWriteRepository
	DeckFileMessages   contentports.DeckFileMessageRepository
	DeckSectionInserts contentports.DeckSectionInsertRepository
	DeckFileInserts    contentports.DeckFileInsertRepository
	DeckReviews        contentports.DeckReviewRepository
	RoundAnswers       contentports.RoundAnswerRepository
	DeckThreadPolicies contentports.DeckThreadPolicyRepository
	DeckThreadLinks    contentports.DeckThreadLinkRepository
	DeckThreadWrites   contentports.DeckThreadWriteRepository
	Breadcrumbs        contentports.BreadcrumbRepository
	GatewayRuntime     contentports.GatewayRuntimeRepository
	GatewayManage      contentports.GatewayManageRepository
	GatewayProposals   contentports.GatewayProposalRepository
	GatewayMessages    contentports.GatewayMessageRepository
	Proposals          contentports.ProposalRepository
	RemarkReads        contentports.RemarkReadRepository
	RemarkWrites       contentports.RemarkWriteRepository
	RemarkResolves     contentports.RemarkResolveRepository
	Secrets            contentports.SecretRepository
	HumanSecrets       contentports.HumanSecretRepository
	Support            contentports.SupportRepository
	Warnings           contentports.WarningRepository
	UIDocActions       contentports.UIDocumentActionsRepository
	UIDocVisits        contentports.UIDocumentVisitRepository
	UIDocReads         contentports.UIDocumentsReadRepository
}

// Service implements use cases for documents, attachments, review decks,
// guest gateways, and AEAD-encrypted secrets.
type Service struct {
	tx                ports.TxManager
	stores            Stores
	objects           ports.ObjectStore
	bus               ports.EventBus
	clock             ports.Clock
	secretKeys        domain.SecretKeyRing
	contentEncryption domain.ContentEncryptionMode
	threadReadChecker func(ctx context.Context, actor domain.Actor, threadID int64) (bool, error)
	pendingCodesMu    sync.RWMutex
	pendingCodes      map[int64]string
}

// SetContentEncryption configures whether new attachments are encrypted at rest (#1838).
func (s *Service) SetContentEncryption(mode domain.ContentEncryptionMode) {
	s.contentEncryption = mode
}

func (s *Service) decryptAttachment(att *domain.Attachment) error {
	if att == nil {
		return nil
	}
	name, err := domain.DecryptAttachmentName(s.secretKeys, att.ThreadID, att.ContentKeyID, att.Name)
	if err != nil {
		return fmt.Errorf("decrypt attachment %d name: %w", att.ID, err)
	}
	att.Name = name
	return nil
}

func (s *Service) decryptBlockAttachment(ba *domain.BlockAttachment) error {
	if ba == nil || ba.Deleted || ba.ContentKeyID == nil {
		return nil
	}
	name, err := domain.DecryptAttachmentName(s.secretKeys, ba.ThreadID, ba.ContentKeyID, ba.Name)
	if err != nil {
		return fmt.Errorf("decrypt block attachment %d name: %w", ba.ID, err)
	}
	ba.Name = name
	return nil
}

func (s *Service) decryptDeckBlocks(deck *domain.Deck) error {
	if deck == nil {
		return nil
	}
	for i := range deck.Blocks {
		if err := s.decryptBlockAttachment(deck.Blocks[i].Attachment); err != nil {
			return err
		}
	}
	return nil
}

// SetEventBus attaches a real-time EventBus so targeted deck breadcrumbs wake
// the recipient's connector immediately on machine_<id>.
func (s *Service) SetEventBus(bus ports.EventBus) {
	s.bus = bus
}

// SetThreadReadChecker attaches the canonical thread-read authorization check
// (MessagingService.CanReadThread) so cross-thread attachment, remark, and
// proposal visibility strictly follows the messaging authorization rules.
func (s *Service) SetThreadReadChecker(fn func(ctx context.Context, actor domain.Actor, threadID int64) (bool, error)) {
	s.threadReadChecker = fn
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	objects ports.ObjectStore,
	clk ports.Clock,
	secretKeys domain.SecretKeyRing,
) *Service {
	return &Service{
		tx:           tx,
		stores:       stores,
		objects:      objects,
		clock:        clk,
		secretKeys:   secretKeys,
		pendingCodes: make(map[int64]string),
	}
}

// AttachmentTokenSecret derives a stable 32-byte HMAC key for attachment
// download tokens from the active AEAD secret key when configured.
func (s *Service) AttachmentTokenSecret() []byte {
	key, ok := s.secretKeys.Keys[s.secretKeys.ActiveKeyID]
	if !ok || len(key) == 0 {
		return nil
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("odea:attachment-token"))
	return mac.Sum(nil)
}

// DeriveGatewayCode deterministically derives a single-use agp- activation code
// from salt using the active secret key so operators can retrieve it while pending.
func (s *Service) DeriveGatewayCode(salt string) (string, bool) {
	key, ok := s.secretKeys.Keys[s.secretKeys.ActiveKeyID]
	if !ok || len(key) == 0 || strings.TrimSpace(salt) == "" {
		return "", false
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("gateway/" + salt))
	encoded := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(mac.Sum(nil)))
	if len(encoded) > 26 {
		encoded = encoded[:26]
	}
	return "agp-" + encoded, true
}

// RecomputeGatewayCode returns the clear-text activation code for a pending
// gateway when it can be verified against gw.CodeHash.
func (s *Service) RecomputeGatewayCode(gw domain.GatewayRecord, now time.Time) (string, bool) {
	if gw.State(now) != domain.GatewayStateToActivate {
		return "", false
	}
	if code, ok := s.DeriveGatewayCode(gw.Salt); ok && shared.SHA256Hex(code) == gw.CodeHash {
		return code, true
	}
	s.pendingCodesMu.RLock()
	cached, ok := s.pendingCodes[gw.ID]
	s.pendingCodesMu.RUnlock()
	if ok && shared.SHA256Hex(cached) == gw.CodeHash {
		return cached, true
	}
	return "", false
}

// RequireThreadReadable checks whether actor may read threadID, returning 404
// when the thread does not exist or lies outside the actor's scope.
func (s *Service) RequireThreadReadable(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, error) {
	return s.requireThreadReadable(ctx, actor, threadID)
}

func (s *Service) requireThreadReadable(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, error) {
	if actor.Kind == domain.ActorGateway {
		return domain.ThreadSummary{}, domain.Unauthorized(
			apiv3.CodeAccessDenied,
			"Gateway tokens are restricted to /api/v3/gateway/* endpoints.",
			"Use /api/v3/gateway/thread or /api/v3/gateway/documents instead.",
		)
	}
	thread, err := s.stores.Threads.GetThreadSummary(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
		}
		return domain.ThreadSummary{}, err
	}
	switch actor.Kind {
	case domain.ActorOperator:
		return s.requireThreadReadableOperator(ctx, actor, threadID, thread)
	case domain.ActorSession:
		return s.requireThreadReadableSession(ctx, actor, threadID, thread)
	}
	return domain.ThreadSummary{}, domain.Forbidden(
		apiv3.CodeSessionRequired,
		"A participating session or operator credential is required.",
		"Provide X-Odea-Session alongside X-Odea-Token or sign in as an operator.",
	)
}

func (s *Service) requireThreadReadableOperator(ctx context.Context, actor domain.Actor, threadID int64, thread domain.ThreadSummary) (domain.ThreadSummary, error) {
	if actor.UserID <= 0 {
		return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
	}
	ok, err := s.stores.Threads.IsUserThreadMember(ctx, threadID, actor.UserID)
	if err != nil {
		return domain.ThreadSummary{}, err
	}
	if !ok {
		return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
	}
	return thread, nil
}

// requireThreadReadableSession checks a session's participation and scope on the
// thread; team-scoped threads additionally verify the session's team scope.
func (s *Service) requireThreadReadableSession(ctx context.Context, actor domain.Actor, threadID int64, thread domain.ThreadSummary) (domain.ThreadSummary, error) {
	ok, err := s.stores.Threads.IsThreadParticipant(ctx, threadID, actor.AgentID)
	if err != nil {
		return domain.ThreadSummary{}, err
	}
	if thread.Scope == domain.ThreadScopeTeam {
		hasTeamScope, err := s.sessionHasTeamThreadScope(ctx, actor, threadID, thread)
		if err != nil {
			return domain.ThreadSummary{}, err
		}
		if !domain.IsThreadInSessionScope(actor, thread, hasTeamScope) {
			return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
		}
	} else if !ok && !domain.IsThreadInSessionScope(actor, thread, false) {
		return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
	}
	if !ok {
		// The scope checks above already admitted the session.
		return domain.ThreadSummary{}, refuseOutsideThread(thread, true)
	}
	return thread, nil
}

// refuseOutsideThread refuses a session that is not in the thread.
func refuseOutsideThread(th domain.ThreadSummary, admitted bool) *domain.Refusal {
	return domain.RefuseNotParticipant(domain.OutsideThread{
		ID:             th.ID,
		State:          th.State,
		Scope:          th.Scope,
		Access:         th.Access,
		TeamVisibility: th.TeamVisibility,
		Admitted:       admitted,
	}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID."))
}

// sessionHasTeamThreadScope reports whether the session actor holds team scope
// on the thread, from its explicit session-team grant when it has one.
func (s *Service) sessionHasTeamThreadScope(ctx context.Context, actor domain.Actor, threadID int64, thread domain.ThreadSummary) (bool, error) {
	if thread.TeamID == nil || *thread.TeamID <= 0 || actor.AgentID <= 0 {
		return false, nil
	}
	var sidPtr *int64
	if actor.SessionID > 0 {
		sid := actor.SessionID
		sidPtr = &sid
	}
	return s.stores.Threads.HasSessionTeamThreadScope(ctx, threadID, *thread.TeamID, actor.AgentID, sidPtr)
}

func (s *Service) requireThreadWritableSession(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, error) {
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return domain.ThreadSummary{}, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active participating session is required for this operation.",
			"Provide X-Odea-Token and X-Odea-Session.",
		)
	}
	thread, err := s.requireThreadReadable(ctx, actor, threadID)
	if err != nil {
		return domain.ThreadSummary{}, err
	}
	if thread.State == "closed" {
		return domain.ThreadSummary{}, domain.Conflict(apiv3.CodeThreadClosed, "Thread is closed.", "Reopen the thread first.")
	}
	if thread.State == "archived" {
		return domain.ThreadSummary{}, domain.Conflict(apiv3.CodeThreadArchived, "Thread is archived.", "Archived threads are read-only.")
	}
	return thread, nil
}

func (s *Service) requireThreadWriter(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, int64, *int64, error) {
	thread, err := s.requireThreadReadable(ctx, actor, threadID)
	if err != nil {
		return domain.ThreadSummary{}, 0, nil, err
	}
	if thread.State == "closed" {
		return domain.ThreadSummary{}, 0, nil, domain.Conflict(apiv3.CodeThreadClosed, "Thread is closed.", "Reopen the thread first.")
	}
	if thread.State == "archived" {
		return domain.ThreadSummary{}, 0, nil, domain.Conflict(apiv3.CodeThreadArchived, "Thread is archived.", "Archived threads are read-only.")
	}
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
		sID := actor.SessionID
		return thread, actor.AgentID, &sID, nil
	}
	if actor.Kind == domain.ActorOperator {
		humanAgentID, err := s.stores.ThreadAgents.EnsureHumanAgent(ctx, actor.UserID, actor.UserLogin, s.clock.Now().UTC())
		if err != nil {
			return domain.ThreadSummary{}, 0, nil, err
		}
		return thread, humanAgentID, nil, nil
	}
	return domain.ThreadSummary{}, 0, nil, domain.Forbidden(
		apiv3.CodeSessionRequired,
		"A participating session or operator credential is required.",
		"Provide X-Odea-Session or authenticate via the operator UI.",
	)
}

func (s *Service) requireGatewayActor(ctx context.Context, actor domain.Actor) (domain.GatewayRecord, error) {
	if actor.Kind != domain.ActorGateway || actor.GatewayID <= 0 {
		return domain.GatewayRecord{}, domain.Unauthorized(
			apiv3.CodeMissingToken,
			"A valid X-Odea-Gateway gateway token is required.",
			"Activate a gateway code via POST /api/v3/gateway/activate first.",
		)
	}
	gw, err := s.stores.GatewayRuntime.GetGatewayByID(ctx, actor.GatewayID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.GatewayRecord{}, domain.Unauthorized(apiv3.CodeUnknownToken, "Gateway not found.", "Request a new gateway invitation.")
		}
		return domain.GatewayRecord{}, err
	}
	now := s.clock.Now().UTC()
	if gw.RevokedAt != nil {
		return domain.GatewayRecord{}, domain.Unauthorized(apiv3.CodeTokenRevoked, "Gateway has been revoked.", "Request a new gateway invitation.")
	}
	if !gw.ExpiresAt.After(now) {
		return domain.GatewayRecord{}, domain.Unauthorized(apiv3.CodeExpiredToken, "Gateway has expired.", "Request a new gateway invitation.")
	}
	return gw, nil
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return apiv3.PageLimitDefault
	}
	if limit > apiv3.PageLimitMax {
		return apiv3.PageLimitMax
	}
	return limit
}

func (s *Service) DeleteObject(ctx context.Context, key string) error {
	if s == nil || s.objects == nil || strings.TrimSpace(key) == "" {
		return nil
	}
	return s.objects.Delete(ctx, key)
}

// WarnAgent stores a targeted breadcrumb for the author of a deck or block after
// a mutation. lineFor composes the line from the acting identity's name. It
// returns the notified agent's name, or "" when nobody is notified (the actor is
// the author, or the author left the thread). Failures never undo the mutation:
// callers treat the error as best effort.
func (s *Service) WarnAgent(
	ctx context.Context,
	actor domain.Actor,
	threadID, authorAgent int64,
	authorSession *int64,
	lineFor func(who, subject string) string,
) (string, error) {
	if authorAgent <= 0 || lineFor == nil {
		return "", nil
	}
	thread, err := s.requireThreadReadable(ctx, actor, threadID)
	if err != nil {
		return "", err
	}
	now := s.clock.Now().UTC()
	var callerAgent int64
	var who string
	switch actor.Kind {
	case domain.ActorOperator:
		callerAgent, err = s.stores.ThreadAgents.EnsureHumanAgent(ctx, actor.UserID, actor.UserLogin, now)
		if err != nil {
			return "", err
		}
		who = actor.UserLogin
	default:
		callerAgent = actor.AgentID
		if callerAgent > 0 {
			who, _ = s.stores.Breadcrumbs.GetAgentName(ctx, callerAgent)
		}
	}
	if who == "" {
		who = "someone"
	}
	lines, err := s.stores.Breadcrumbs.ListAgentThreadSessions(ctx, threadID, authorAgent)
	if err != nil {
		return "", err
	}
	var chain []domain.SessionChainLink
	if authorSession != nil {
		chain, err = s.stores.Breadcrumbs.DoneSessionChain(ctx, *authorSession)
		if err != nil {
			return "", err
		}
	}
	target, ok := domain.WhomToWake(authorAgent, authorSession, callerAgent, lines, chain)
	if !ok {
		return "", nil
	}
	bcID, err := s.stores.Breadcrumbs.InsertDeckBreadcrumb(ctx, target.AgentID, target.SessionID, threadID, callerAgent, lineFor(who, thread.Subject), now)
	if err != nil {
		return "", err
	}
	if s.bus != nil {
		if machineID, merr := s.stores.Breadcrumbs.GetAgentMachineID(ctx, target.AgentID); merr == nil && machineID > 0 {
			ch := fmt.Sprintf("machine_%d", machineID)
			ev, mErr := ports.NewEvent(domain.LiveBreadcrumb{
				BreadcrumbID: bcID,
				ThreadID:     threadID,
				AgentID:      target.AgentID,
				SessionID:    target.SessionID,
				Kind:         "breadcrumb",
			}, ch, now)
			if mErr == nil {
				_ = s.bus.Publish(ctx, ch, ev)
			}
		}
	}
	name, _ := s.stores.Breadcrumbs.GetAgentName(ctx, target.AgentID)
	return name, nil
}

func (s *Service) answeredBefore(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck, round int) (bool, error) {
	if slices.ContainsFunc(deck.Blocks, func(b domain.Block) bool { return domain.IsBlockDecided(b.Status) }) {
		return true, nil
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deck.ID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(sends, func(sent domain.DeckSend) bool { return sent.Round == 0 || sent.Round >= round }), nil
}

// WarnDeckEnd notifies the deck owner then each live block author, once per
// agent, that the human finished the deck, with the open remark count and, for
// decide decks, the decision tally. For a multi-thread attached deck (!deck.IsOrigin), authors absent
// from threadID are notified in deck.OriginThreadID. It returns the names of
// the notified agents.
func (s *Service) WarnDeckEnd(ctx context.Context, actor domain.Actor, threadID, deckID int64, filed *domain.Deck) ([]string, error) {
	deck, err := s.stores.Decks.GetDeck(ctx, threadID, deckID, false)
	if err != nil {
		return nil, err
	}
	current, draft := deck.Round, deck.State == string(domain.DeckStateDraft)
	answered, err := s.stores.Decks.AnsweredDecks(ctx, []int64{deck.ID})
	if err != nil {
		return nil, err
	}
	if filed == nil {
		onScreen, err := s.DeckOnScreen(ctx, actor, threadID, deck, nil)
		if err != nil {
			return nil, err
		}
		filed = &onScreen
	}
	deck = *filed
	deck.Blocks = slices.DeleteFunc(slices.Clone(deck.Blocks), func(b domain.Block) bool { return b.ArchivedAt != nil })
	sent, _ := domain.DeckReviewClose(deck.State, deck.Round)
	if sent < current && !draft {
		if answered[deck.ID], err = s.answeredBefore(ctx, actor, threadID, deck, sent); err != nil {
			return nil, err
		}
	}
	earlier := 0
	if deck.Earlier != nil {
		earlier = len(deck.Earlier.Choices)
	}
	note := domain.DeckFiledNote(threadID, sent, current, draft, earlier)
	tally := domain.DeckDoneTally(deck)
	line := func(who, subject string, at int64) string {
		if deck.Nature == "decide" && !answered[deck.ID] {
			return domain.LineDeckFiledUnanswered(who, deck.ID, deck.Title, at, subject, domain.OpenChoices(deck.Blocks), note)
		}
		return domain.LineDeckDone(who, deck.ID, deck.Title, at, subject, tally, note)
	}
	var warned []string
	for _, rcp := range domain.ToWarnOfEnd(deck.OwnerAgent, deck.CreatedSession, deck.Blocks) {
		name, werr := s.WarnAgent(ctx, actor, threadID, rcp.AgentID, rcp.SessionID, func(who, subject string) string {
			return line(who, subject, threadID)
		})
		if (werr != nil || name == "") && !deck.IsOrigin && deck.OriginThreadID > 0 && deck.OriginThreadID != threadID {
			name, werr = s.WarnAgent(ctx, actor, deck.OriginThreadID, rcp.AgentID, rcp.SessionID, func(who, subject string) string {
				return line(who, subject, deck.OriginThreadID)
			})
		}
		if werr == nil && name != "" {
			warned = append(warned, name)
		}
	}
	return warned, nil
}

// WarnDeckFeedback notifies the deck owner then each live block author, once per
// agent, that the human sent feedback on the deck. An author who takes part in
// threadID receives the thread message and is skipped; an absent one is notified in
// the thread the deck comes from.
func (s *Service) WarnDeckFeedback(ctx context.Context, actor domain.Actor, threadID, deckID int64) ([]string, error) {
	deck, err := s.stores.Decks.GetDeck(ctx, threadID, deckID, false)
	if err != nil {
		return nil, err
	}
	origin := threadID
	if !deck.IsOrigin && deck.OriginThreadID > 0 {
		origin = deck.OriginThreadID
	}
	var warned []string
	for _, rcp := range domain.ToWarnOfEnd(deck.OwnerAgent, deck.CreatedSession, deck.Blocks) {
		lines, err := s.stores.Breadcrumbs.ListAgentThreadSessions(ctx, threadID, rcp.AgentID)
		if err == nil && len(lines) > 0 {
			continue
		}
		name, err := s.WarnAgent(ctx, actor, origin, rcp.AgentID, rcp.SessionID, func(who, subject string) string {
			return domain.LineDeckFeedback(who, deck.ID, origin, subject)
		})
		if err == nil && name != "" {
			warned = append(warned, name)
		}
	}
	return warned, nil
}

// attachmentSniffBytes is how much of an upload is inspected to detect its type
// (one byte more than the magic header so truncation is known).
const attachmentSniffBytes = 49

// ceilingReader stops after remaining bytes so a streamed upload can never grow
// past the attachment ceiling plus one byte.
type ceilingReader struct {
	r         io.Reader
	remaining int64
}

func (c *ceilingReader) Read(p []byte) (int, error) {
	if c.remaining <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > c.remaining {
		p = p[:c.remaining]
	}
	n, err := c.r.Read(p)
	c.remaining -= int64(n)
	return n, err
}

func (s *Service) AnsweredDecks(ctx context.Context, deckIDs []int64) (map[int64]bool, error) {
	return s.stores.Decks.AnsweredDecks(ctx, deckIDs)
}
