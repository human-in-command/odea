package messaging

// Posting messages: entry point, reply resolution and recipient resolution.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) PostMessage(ctx context.Context, actor domain.Actor, in PostMessageInput) (domain.Message, error) {
	if !actor.IsAuthenticated() {
		return domain.Message{}, domain.ErrUnauthorized
	}
	if err := validatePostMessageFiles(in.Files); err != nil {
		return domain.Message{}, err
	}
	content, err := validatePostMessageContent(in)
	if err != nil {
		return domain.Message{}, err
	}
	summary, ref := domain.ValidateMessageSummary(in.Summary)
	if ref != nil {
		return domain.Message{}, ref
	}
	now := s.clock.Now().UTC()
	thread, created, notifyMach, notifyUsers, threadOwnerID, conductCapture, autoClosed, err := s.postMessageInTx(ctx, actor, in, content, summary, now)
	if err != nil {
		shared.RecordConductGuardrailBlock(ctx, s.conductRepo, s.logger, actor, in.ThreadID, threadOwnerID, "post_message", now, err)
		return domain.Message{}, err
	}
	var posted domain.LiveEvent = domain.LiveMessageCreated{
		ThreadID: thread.ID, MessageID: created.ID, Kind: string(created.Kind),
	}
	if created.Kind == domain.MessageKindRequest {
		posted = domain.LiveRequestCreated{ThreadID: thread.ID, MessageID: created.ID, Kind: domain.MessageKind(created.Kind)}
	}
	s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, posted, now)
	if autoClosed != nil {
		s.publishThreadEvent(ctx, thread, notifyMach, notifyUsers, domain.LiveRequestStatusChanged{
			ThreadID:  thread.ID,
			RequestID: autoClosed.MessageID,
			State:     string(autoClosed.State()),
		}, now)
	}
	if created.Kind != domain.MessageKindSystem {
		created.UnwokenNote = s.wakeHibernatedForMessage(ctx, thread, created.AuthorSession, created, actor.Kind == domain.ActorOperator)
	}
	shared.RecordPostMessageConduct(ctx, s.conductRepo, s.logger, conductCapture, now)
	created.Reminders = s.withStepsReminder(ctx, actor, thread, created.Reminders, now)
	return created, nil
}

func validatePostMessageFiles(files []int64) error {
	if len(files) > 20 {
		return domain.InvalidInput(
			apiv3.CodeFileNotAttachable,
			"A message can carry at most 20 files.",
			"Split the files across multiple messages or attach them to a document.",
			apiv3.FieldProblem{Name: "files", Problem: "must contain at most 20 attachment IDs"},
		)
	}
	seenFiles := make(map[int64]struct{}, len(files))
	for _, fid := range files {
		if fid <= 0 {
			return domain.InvalidInput(
				apiv3.CodeFileNotAttachable,
				"Attachment IDs in 'files' must be positive integers.",
				"Pass valid attachment IDs returned by POST /attachments.",
				apiv3.FieldProblem{Name: "files", Problem: "must contain positive attachment IDs"},
			)
		}
		if _, dup := seenFiles[fid]; dup {
			return domain.InvalidInput(
				apiv3.CodeFileNotAttachable,
				fmt.Sprintf("Duplicate attachment ID %d in 'files'.", fid),
				"List each attachment ID at most once.",
				apiv3.FieldProblem{Name: "files", Problem: "contains duplicate attachment IDs"},
			)
		}
		seenFiles[fid] = struct{}{}
	}
	return nil
}

// validatePostMessageContent validates message content, allowing an empty
// body only when files are attached.
func validatePostMessageContent(in PostMessageInput) (string, error) {
	if len(in.Files) > 0 {
		trimmed := strings.TrimSpace(in.Content)
		if trimmed == "" {
			return "", nil
		}
		validated, ref := domain.ValidateMessageContent(trimmed)
		if ref != nil {
			return "", ref
		}
		return validated, nil
	}
	validated, ref := domain.ValidateMessageContent(in.Content)
	if ref != nil {
		return "", ref
	}
	return validated, nil
}

// postMessageInTx runs the whole post flow in one transaction.
func (s *Service) postMessageInTx(ctx context.Context, actor domain.Actor, in PostMessageInput, content, summary string, now time.Time) (domain.Thread, domain.Message, []int64, []int64, *int64, shared.PostConductCapture, *domain.RequestStatus, error) {
	var (
		thread         domain.Thread
		created        domain.Message
		notifyMach     []int64
		notifyUsers    []int64
		threadOwnerID  *int64
		conductCapture shared.PostConductCapture
		autoClosed     *domain.RequestStatus
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		th, part, author, err := s.loadPostMessageThread(txCtx, actor, in.ThreadID, now)
		if err != nil {
			return err
		}
		if err := s.addPostAuthorParticipant(txCtx, th, author, in.AuthorParticipant, now); err != nil {
			return err
		}
		threadOwnerID = th.OwnerUserID
		readsFrom := participantReadsFrom(part)
		replyTo, replyToDefaulted, err := s.resolvePostReplyTo(txCtx, th, author, readsFrom, in)
		if err != nil {
			return err
		}
		if err := s.validatePostReplyFile(txCtx, replyTo, replyToDefaulted, readsFrom, in.ReplyToFile); err != nil {
			return err
		}
		kind, recipients, redirects, optionsJSON, recommended, answerMode, card, humanRecipientIDs, firstHumanHandle, err := s.preparePostMessageTargets(txCtx, actor, th, author, in, now)
		if err != nil {
			return err
		}
		timing, err := s.preparePostQuestionTiming(txCtx, actor, th, author, in, humanRecipientIDs, now)
		if err != nil {
			return err
		}
		isReq := kind == domain.MessageKindRequest
		conductReminders, err := s.keptPostConduct(txCtx, actor, th, author, kind, isReq, in, humanRecipientIDs, firstHumanHandle, content, summary, now, &conductCapture)
		if err != nil {
			return err
		}
		pendingDelivery, pendingDeliveryTotal, err := s.checkPostBlindWrite(txCtx, actor, th, author, part, readsFrom, now)
		if err != nil {
			return err
		}
		if err := s.checkPostGoalReview(txCtx, actor, th, author, kind, replyTo, replyToDefaulted, now); err != nil {
			return err
		}
		msg, err := s.createPostMessageRecord(txCtx, actor, th, author, kind, content, summary, replyTo, replyToDefaulted, optionsJSON, recommended, answerMode, card, timing, in, recipients, now)
		if err != nil {
			return err
		}
		msg, notifyMach, notifyUsers, autoClosed, err = s.finalizePostMessage(txCtx, actor, th, author, msg, in, recipients, conductReminders, pendingDelivery, pendingDeliveryTotal, &conductCapture, now)
		if err != nil {
			return err
		}
		msg.SessionRedirects = redirects
		thread = th
		created = msg
		return nil
	})
	if err != nil {
		return domain.Thread{}, domain.Message{}, nil, nil, threadOwnerID, conductCapture, nil, err
	}
	return thread, created, notifyMach, notifyUsers, threadOwnerID, conductCapture, autoClosed, nil
}

// participantReadsFrom is where the author reads the thread from; zero for an
// author who is not a participant.
func participantReadsFrom(part *domain.ThreadParticipant) int64 {
	if part == nil {
		return 0
	}
	return part.ReadsFrom
}

// keptPostConduct evaluates the conduct of a session's post and keeps its
// capture; only sessions are evaluated, and a failed evaluation leaves kept as
// it was.
func (s *Service) keptPostConduct(txCtx context.Context, actor domain.Actor, th domain.Thread, author resolvedActorIdentity, kind string, isReq bool, in PostMessageInput, humanRecipientIDs []int64, firstHumanHandle, content, summary string, now time.Time, kept *shared.PostConductCapture) ([]domain.ConductReminder, error) {
	if actor.Kind != domain.ActorSession {
		return nil, nil
	}
	reminders, capture, err := s.evaluatePostConduct(txCtx, actor, th, author, kind, isReq, in, humanRecipientIDs, firstHumanHandle, content, summary, now)
	if err != nil {
		return nil, err
	}
	*kept = capture
	return reminders, nil
}

// addPostAuthorParticipant makes the posting author a participant of the thread
// (human interface posts), before the message audience is computed. An existing
// participation is kept as is.
func (s *Service) addPostAuthorParticipant(txCtx context.Context, thread domain.Thread, author resolvedActorIdentity, add bool, now time.Time) error {
	if !add {
		return nil
	}
	_, _, err := s.stores.ParticipantWrites.AddParticipant(txCtx, domain.ThreadParticipant{
		ThreadID:  thread.ID,
		AgentID:   author.agentID,
		Role:      "member",
		JoinedAt:  now,
		ReadsFrom: 0,
	})
	return err
}

func (s *Service) finalizePostMessage(txCtx context.Context, actor domain.Actor, th domain.Thread, author resolvedActorIdentity, msg domain.Message, in PostMessageInput, recipients []resolvedTarget, conductReminders []domain.ConductReminder, pendingDelivery []string, pendingDeliveryTotal int, conductCapture *shared.PostConductCapture, now time.Time) (domain.Message, []int64, []int64, *domain.RequestStatus, error) {
	if err := s.applyPostMessageReplaces(txCtx, actor, th, author, msg.ID, in, now); err != nil {
		return msg, nil, nil, nil, err
	}
	autoClosed, err := s.autoCloseReplyRequest(txCtx, actor, author, msg, now)
	if err != nil {
		return msg, nil, nil, nil, err
	}
	if err := s.stores.ThreadWrites.UpdateThreadLastActivity(txCtx, th.ID, &msg.ID, now); err != nil {
		return msg, nil, nil, nil, err
	}
	// Do not advance thread_receipts on PostMessage: a write must never
	// silently acknowledge unreceived messages from other participants.
	parts, err := s.stores.ParticipantReads.ListParticipants(txCtx, th.ID)
	if err != nil {
		return msg, nil, nil, nil, err
	}
	openReqIDs, err := s.openRequestsForPostReminder(txCtx, actor, th.ID, author)
	if err != nil {
		return msg, nil, nil, nil, err
	}
	msg.RecipientsStatus = s.postRecipientsStatus(txCtx, author, recipients, parts, now)
	msg.Reminders = domain.WithOpenRequestsReminder(conductReminders, openReqIDs)
	msg.PendingDelivery = pendingDelivery
	msg.PendingDeliveryTotal = pendingDeliveryTotal
	conductCapture.PendingDeliveryTotal = pendingDeliveryTotal
	notifyMach, notifyUsers := collectAudience(th, parts)
	notifyMach, err = s.announcementAudience(txCtx, in, th, notifyMach)
	if err != nil {
		return msg, nil, nil, nil, err
	}
	return msg, notifyMach, notifyUsers, autoClosed, nil
}

func (s *Service) loadPostMessageThread(txCtx context.Context, actor domain.Actor, threadID int64, now time.Time) (domain.Thread, *domain.ThreadParticipant, resolvedActorIdentity, error) {
	th, part, err := s.loadAuthorizedThread(txCtx, actor, threadID, true)
	if err != nil {
		return domain.Thread{}, nil, resolvedActorIdentity{}, err
	}
	if th.State == domain.ThreadStateClosed {
		return domain.Thread{}, nil, resolvedActorIdentity{}, domain.Conflict(
			apiv3.CodeThreadClosed,
			"This thread is closed.",
			"Reopen the thread before posting new messages.",
		)
	}
	if th.State == domain.ThreadStateArchived {
		return domain.Thread{}, nil, resolvedActorIdentity{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			"This thread is archived and read-only.",
			"Open a new thread instead.",
		)
	}
	author, err := s.resolveActorIdentity(txCtx, actor, now)
	if err != nil {
		return domain.Thread{}, nil, resolvedActorIdentity{}, err
	}
	return th, part, author, nil
}

func (s *Service) resolvePostReplyTo(txCtx context.Context, th domain.Thread, author resolvedActorIdentity, readsFrom int64, in PostMessageInput) (*int64, bool, error) {
	if in.ReplyToSet {
		if in.ReplyTo == nil {
			return nil, false, nil
		}
		if *in.ReplyTo <= 0 {
			return nil, false, postReplyToNotFound(*in.ReplyTo, th.ID)
		}
		if err := s.validatePostReplyTo(txCtx, th, readsFrom, *in.ReplyTo); err != nil {
			return nil, false, err
		}
		return in.ReplyTo, false, nil
	}
	if in.ReplyTo != nil && *in.ReplyTo > 0 {
		if err := s.validatePostReplyTo(txCtx, th, readsFrom, *in.ReplyTo); err != nil {
			return nil, false, err
		}
		return in.ReplyTo, false, nil
	}
	var receivedUpto int64
	if author.sessionID != nil {
		ru, ruErr := s.stores.Receipts.GetThreadReceiptUpto(txCtx, *author.sessionID, th.ID)
		if ruErr != nil && !errors.Is(ruErr, domain.ErrNotFound) {
			return nil, false, ruErr
		}
		receivedUpto = ru
	}
	defID, defErr := s.stores.MessageDelivery.GetDefaultReplyTo(txCtx, th.ID, author.agentID, readsFrom, receivedUpto)
	if defErr != nil && !errors.Is(defErr, domain.ErrNotFound) {
		return nil, false, defErr
	}
	if defErr == nil && defID != nil {
		return defID, true, nil
	}
	return nil, false, nil
}

// postReplyToNotFound builds the unknown-reply-to refusal.
func postReplyToNotFound(replyToID, threadID int64) error {
	return domain.NotFound(
		apiv3.CodeUnknownReplyTo,
		fmt.Sprintf("Message %d is not a message of thread %d that you can read.", replyToID, threadID),
		"Omit reply_to to default to the last readable message from another author, or pass null.",
	)
}

func (s *Service) validatePostReplyTo(txCtx context.Context, th domain.Thread, readsFrom, replyToID int64) error {
	parent, err := s.stores.MessageReads.GetMessage(txCtx, replyToID)
	if err != nil || parent.ThreadID != th.ID || replyToID < readsFrom {
		return postReplyToNotFound(replyToID, th.ID)
	}
	return nil
}

func (s *Service) resolvePostRecipients(txCtx context.Context, actor domain.Actor, th domain.Thread, author resolvedActorIdentity, in PostMessageInput, now time.Time) (string, []resolvedTarget, []domain.SessionRedirect, error) {
	isReq := in.IsRequest || len(in.RequestRecipients) > 0 || in.Question || in.Announcement || len(in.Options) > 0 || in.Recommended != nil
	if in.Announcement {
		if err := s.validatePostAnnouncement(txCtx, th, author, in); err != nil {
			return "", nil, nil, err
		}
		return domain.MessageKindRequest, nil, nil, nil
	}
	if !isReq {
		return domain.MessageKindMessage, nil, nil, nil
	}
	loader := &lazyPostParts{service: s, threadID: th.ID}
	if len(in.RequestRecipients) > 0 {
		recipients, redirects, err := s.resolveNamedPostRecipients(txCtx, actor, th, author, in, now, loader)
		return domain.MessageKindRequest, recipients, redirects, err
	}
	if in.Question {
		recipients, err := s.resolveQuestionPostRecipient(txCtx, th, in, now, loader)
		return domain.MessageKindRequest, recipients, nil, err
	}
	recipients, err := s.resolveAllPostRecipients(txCtx, th, author, loader)
	return domain.MessageKindRequest, recipients, nil, err
}

// lazyPostParts lazily loads thread participants at most once per post.
type lazyPostParts struct {
	service  *Service
	threadID int64
	parts    []domain.ThreadParticipant
	loaded   bool
}

func (l *lazyPostParts) load(txCtx context.Context) ([]domain.ThreadParticipant, error) {
	if l.loaded {
		return l.parts, nil
	}
	parts, err := l.service.stores.ParticipantReads.ListParticipants(txCtx, l.threadID)
	if err != nil {
		return nil, err
	}
	l.parts = parts
	l.loaded = true
	return parts, nil
}

func (s *Service) resolveNamedPostRecipients(txCtx context.Context, actor domain.Actor, th domain.Thread, author resolvedActorIdentity, in PostMessageInput, now time.Time, loader *lazyPostParts) ([]resolvedTarget, []domain.SessionRedirect, error) {
	recipients := make([]resolvedTarget, 0, len(in.RequestRecipients))
	seen := make(map[string]struct{}, len(in.RequestRecipients))
	for _, raw := range in.RequestRecipients {
		t, err := s.resolveTargetInScope(txCtx, actor, raw, th.ID, th.TeamID)
		if err != nil {
			return nil, nil, err
		}
		if in.Question && !isHumanAgentType(t.agentType) {
			return nil, nil, domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Recipient %q is not a human participant.", raw),
				"Name a human participant or omit 'question' for an agent request.",
				apiv3.FieldProblem{Name: "request.recipients", Problem: "must target a human when question is true"},
			)
		}
		if t.sessionID == nil && !isHumanAgentType(t.agentType) {
			t, err = bindParticipatingSessionTarget(txCtx, t, loader)
			if err != nil {
				return nil, nil, err
			}
		}
		_, isPart, err := s.stores.ParticipantReads.FindParticipant(txCtx, th.ID, t.agentID, t.sessionID)
		if err != nil {
			return nil, nil, err
		}
		if !isPart && t.sessionID == nil && isHumanAgentType(t.agentType) {
			matched, err := s.matchHumanPostParticipant(txCtx, th, t, loader, now)
			if err != nil {
				return nil, nil, err
			}
			t = matched.target
			isPart = matched.isPart
		}
		if !isPart {
			return nil, nil, s.nonParticipantRecipientError(txCtx, actor, th, author, in, raw, t, loader)
		}
		k := participantKey(t.agentID, t.sessionID)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		recipients = append(recipients, t)
	}
	if allSelfTargets(author, recipients) {
		return nil, nil, selfTargetRefusal(actor)
	}
	return recipients, collectSessionRedirects(recipients), nil
}

// humanMatchResult is the outcome of matching a human target to a participant.
type humanMatchResult struct {
	target resolvedTarget
	isPart bool
}

// matchHumanPostParticipant matches a sessionless human target to a human
// participant by name, adding the thread owner when appropriate.
func (s *Service) matchHumanPostParticipant(txCtx context.Context, th domain.Thread, t resolvedTarget, loader *lazyPostParts, now time.Time) (humanMatchResult, error) {
	parts, err := loader.load(txCtx)
	if err != nil {
		return humanMatchResult{target: t}, err
	}
	for _, p := range parts {
		if isHumanAgentType(p.AgentType) && strings.EqualFold(p.AgentName, t.agentName) {
			t.agentID = p.AgentID
			t.sessionID = p.SessionID
			return humanMatchResult{target: t, isPart: true}, nil
		}
	}
	if th.OwnerUserID != nil && t.ownerUserID > 0 && *th.OwnerUserID == t.ownerUserID {
		if _, _, addErr := s.stores.ParticipantWrites.AddParticipant(txCtx, domain.ThreadParticipant{
			ThreadID:  th.ID,
			AgentID:   t.agentID,
			Role:      "member",
			JoinedAt:  now,
			ReadsFrom: 0,
		}); addErr != nil {
			return humanMatchResult{target: t}, addErr
		}
		return humanMatchResult{target: t, isPart: true}, nil
	}
	return humanMatchResult{target: t}, nil
}

// otherSessionHint builds the not-a-participant hint from the target agent's
// other sessions present in the thread.
func otherSessionHint(parts []domain.ThreadParticipant, actor domain.Actor, t resolvedTarget) string {
	var others []string
	for _, p := range parts {
		if p.AgentID != t.agentID || p.SessionCode == "" {
			continue
		}
		if actor.UserID > 0 && p.OwnerUserID > 0 && p.OwnerUserID != actor.UserID && !isHumanAgentType(p.AgentType) {
			continue
		}
		item := p.Handle() + "#" + p.SessionCode
		if role := strings.TrimSpace(p.SessionRole); role != "" {
			item += fmt.Sprintf(" %q", role)
		}
		others = append(others, item)
	}
	if len(others) > 0 {
		return "Other sessions of this agent are in the thread: " + strings.Join(others, ", ") + ". Address one with its #<code>."
	}
	return "Invite the recipient to the thread before sending them a request."
}

// resolveQuestionPostRecipient resolves the sole human participant for a question.
func (s *Service) resolveQuestionPostRecipient(txCtx context.Context, th domain.Thread, in PostMessageInput, now time.Time, loader *lazyPostParts) ([]resolvedTarget, error) {
	parts, err := loader.load(txCtx)
	if err != nil {
		return nil, err
	}
	humans := make([]domain.ThreadParticipant, 0, 2)
	for _, p := range parts {
		if isHumanAgentType(p.AgentType) {
			humans = append(humans, p)
		}
	}
	if len(humans) == 0 && th.OwnerUserID != nil && *th.OwnerUserID > 0 {
		ownerUser, uErr := s.auth.GetUserByID(txCtx, *th.OwnerUserID)
		if uErr != nil && !errors.Is(uErr, domain.ErrNotFound) {
			return nil, uErr
		}
		if uErr == nil && ownerUser.State == "active" {
			humanAgent, err := s.stores.AgentIdentity.EnsureHumanAgent(txCtx, ownerUser, now)
			if err != nil {
				return nil, err
			}
			p, _, addErr := s.stores.ParticipantWrites.AddParticipant(txCtx, domain.ThreadParticipant{
				ThreadID:  th.ID,
				AgentID:   humanAgent.ID,
				Role:      "member",
				JoinedAt:  now,
				ReadsFrom: 0,
			})
			if addErr != nil {
				return nil, addErr
			}
			p.AgentType = humanAgent.AgentType
			if p.AgentType == "" {
				p.AgentType = "human"
			}
			p.AgentName = humanAgent.Name
			humans = append(humans, p)
		}
	}
	if len(humans) == 0 {
		return nil, domain.InvalidInput(
			apiv3.CodeRecipientRequired,
			"No human participant is present in this thread to receive the question.",
			"Invite a human participant or specify recipients explicitly.",
			apiv3.FieldProblem{Name: "request.recipients", Problem: "no human participant found"},
		)
	}
	if len(humans) > 1 {
		return nil, domain.InvalidInput(
			apiv3.CodeRecipientRequired,
			"Multiple human participants are present in this thread.",
			"Specify the target human in 'request.recipients'.",
			apiv3.FieldProblem{Name: "request.recipients", Problem: "recipient required when multiple humans participate"},
		)
	}
	return []resolvedTarget{{
		agentID:   humans[0].AgentID,
		sessionID: humans[0].SessionID,
		agentName: humans[0].AgentName,
		agentType: humans[0].AgentType,
	}}, nil
}

func (s *Service) resolveAllPostRecipients(txCtx context.Context, th domain.Thread, author resolvedActorIdentity, loader *lazyPostParts) ([]resolvedTarget, error) {
	parts, err := loader.load(txCtx)
	if err != nil {
		return nil, err
	}
	soleSessions := soleParticipatingSessions(parts)
	recipients := make([]resolvedTarget, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		sessionID := p.SessionID
		if sessionID == nil && !isHumanAgentType(p.AgentType) {
			if sole := soleSessions[p.AgentID]; sole != nil && sole.SessionID != nil {
				sid := *sole.SessionID
				sessionID = &sid
			}
		}
		if p.AgentID == author.agentID && (sessionID == nil || (author.sessionID != nil && *sessionID == *author.sessionID)) {
			continue
		}
		k := participantKey(p.AgentID, sessionID)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		recipients = append(recipients, resolvedTarget{
			agentID:   p.AgentID,
			sessionID: sessionID,
			agentName: p.AgentName,
			agentType: p.AgentType,
		})
	}
	if len(recipients) == 0 {
		return nil, domain.InvalidInput(
			apiv3.CodeRecipientRequired,
			fmt.Sprintf("Thread %d has no other participant to receive this request.", th.ID),
			"Invite a recipient to the thread or post a plain message without 'request'.",
		)
	}
	return recipients, nil
}
