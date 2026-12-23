package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// DeliverTaskInput holds the payload submitted to POST /api/v3/sessions/me/deliver.
type DeliverTaskInput struct {
	ThreadID int64
	Output   json.RawMessage
	Blocked  string
	Summary  string
}

// DeliverTaskResult holds the posted delivery message and immediate termination action.
type DeliverTaskResult struct {
	Status      domain.TaskDeliveryStatus
	ThreadID    int64
	Message     domain.Message
	Termination domain.Action
}

// DeliverTask validates an ephemeral task worker's structured output (or explicit
// blockage) against its persisted task_contract, posts the machine-readable result
// in the target thread, and immediately triggers TerminateSession server-side.
func (s *Service) DeliverTask(ctx context.Context, actor domain.Actor, in DeliverTaskInput) (DeliverTaskResult, error) {
	sess, err := s.loadDeliverySession(ctx, actor)
	if err != nil {
		return DeliverTaskResult{}, err
	}
	contract, err := domain.ParseTaskContractJSON(sess.TaskContract)
	if err != nil {
		return DeliverTaskResult{}, fmt.Errorf("parse task contract for session %d: %w", sess.ID, err)
	}

	// Pure domain validation: returns Conflict without terminating on mismatch.
	payload, ref := domain.ValidateTaskDelivery(contract, in.Output, in.Blocked)
	if ref != nil {
		return DeliverTaskResult{}, ref
	}

	targetThreadID, err := s.resolveDeliveryThreadID(ctx, actor, sess, in.ThreadID)
	if err != nil {
		return DeliverTaskResult{}, err
	}
	th, err := s.loadWritableDeliveryThread(ctx, actor, sess, targetThreadID)
	if err != nil {
		return DeliverTaskResult{}, err
	}

	now := s.clock.Now().UTC()
	content, summary, eventData := domain.FormatTaskDeliveryMessage(payload, sess.ID, sess.Code, in.Summary)
	created, err := s.postAndPublishTaskDelivery(ctx, th, sess, content, summary, eventData, now)
	if err != nil {
		return DeliverTaskResult{}, err
	}

	termAct, err := s.TerminateSession(ctx, actor, sess.ID, taskDeliveryTermReason(payload))
	if err != nil && !errors.Is(err, domain.ErrConflict) {
		return DeliverTaskResult{}, err
	}

	return DeliverTaskResult{
		Status:      payload.Status,
		ThreadID:    th.ID,
		Message:     created,
		Termination: termAct,
	}, nil
}

func (s *Service) loadDeliverySession(ctx context.Context, actor domain.Actor) (domain.SessionDetail, error) {
	if !actor.IsAuthenticated() || actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return domain.SessionDetail{}, domain.Forbidden(
			apiv3.CodeSessionRequired,
			"An active agent session is required for /api/v3/sessions/me/deliver.",
			"Provide X-Odea-Session alongside X-Odea-Token.",
		)
	}
	if s.sessions == nil || !s.messaging.IsConfigured() {
		return domain.SessionDetail{}, fmt.Errorf("deliver task: orchestration service dependencies not wired")
	}
	sess, err := s.sessions.GetSessionByID(ctx, actor.SessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.SessionDetail{}, domain.NotFound(
				apiv3.CodeUnknownSession,
				fmt.Sprintf("Session %d was not found.", actor.SessionID),
				"Verify your X-Odea-Session header.",
			)
		}
		return domain.SessionDetail{}, err
	}
	if sess.EndedAt != nil {
		return domain.SessionDetail{}, domain.Conflict(
			apiv3.CodeSessionEnded,
			fmt.Sprintf("Session %d has already ended.", sess.ID),
			"Ended sessions cannot deliver results.",
		)
	}
	if !domain.HasJSONValue(sess.TaskContract) {
		return domain.SessionDetail{}, domain.Conflict(
			domain.CodeNoTaskContract,
			"This session does not have an ephemeral task contract (output_schema).",
			"Use standard thread messaging (POST /api/v3/threads/{thread_id}/messages) for persistent sessions.",
		)
	}
	return sess, nil
}

func (s *Service) resolveDeliveryThreadID(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, requestedThreadID int64) (int64, error) {
	if requestedThreadID > 0 {
		return requestedThreadID, nil
	}
	var targetThreadID int64
	if spawnAct, spawnErr := s.stores.SpawnActions.FindSpawnActionForSession(ctx, sess.ID, sess.MachineID, sess.SessionKey); spawnErr == nil {
		if len(spawnAct.Parameters) > 0 {
			var p struct {
				ThreadID int64 `json:"thread_id"`
			}
			if json.Unmarshal(spawnAct.Parameters, &p) == nil && p.ThreadID > 0 {
				targetThreadID = p.ThreadID
			}
		}
		if targetThreadID <= 0 && spawnAct.OriginThreadID != nil && *spawnAct.OriginThreadID > 0 {
			targetThreadID = *spawnAct.OriginThreadID
		}
	}
	if targetThreadID <= 0 {
		if tid, ok := s.messaging.ResolveSoleOpenParticipantThread(ctx, actor); ok {
			targetThreadID = tid
		}
	}
	if targetThreadID <= 0 {
		return 0, domain.Conflict(
			domain.CodeDeliveryContractViolation,
			"No target thread could be resolved for this task delivery.",
			"Specify thread_id explicitly in POST /api/v3/sessions/me/deliver.",
		)
	}
	return targetThreadID, nil
}

func (s *Service) loadWritableDeliveryThread(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, targetThreadID int64) (domain.Thread, error) {
	th, err := s.messaging.LoadThread(ctx, targetThreadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Thread{}, domain.NotFound(
				apiv3.CodeNotFound,
				fmt.Sprintf("Thread %d was not found.", targetThreadID),
				"Verify the target thread identifier.",
			)
		}
		return domain.Thread{}, err
	}
	// Participation comes before the thread's state.
	if err := s.checkDeliveryParticipant(ctx, actor, sess, th); err != nil {
		return domain.Thread{}, err
	}
	if th.State == domain.ThreadStateArchived {
		return domain.Thread{}, domain.Conflict(
			apiv3.CodeThreadArchived,
			fmt.Sprintf("Thread %d is archived and read-only.", th.ID),
			"Deliver to an open thread.",
		)
	}
	if th.State == domain.ThreadStateClosed {
		return domain.Thread{}, domain.Conflict(
			apiv3.CodeThreadClosed,
			fmt.Sprintf("Thread %d is closed.", th.ID),
			"Reopen the thread or deliver to an open thread.",
		)
	}
	if th.OwnerUserID != nil && *th.OwnerUserID != actor.UserID {
		return domain.Thread{}, domain.Forbidden(
			apiv3.CodeAccessDenied,
			fmt.Sprintf("Session %d cannot deliver to thread %d.", sess.ID, th.ID),
			"Target a thread you participate in.",
		)
	}
	return th, nil
}

// checkDeliveryParticipant refuses a delivery to a thread the session is not in.
func (s *Service) checkDeliveryParticipant(ctx context.Context, actor domain.Actor, sess domain.SessionDetail, th domain.Thread) error {
	partsCheck, err := s.messaging.ListThreadParticipants(ctx, th.ID)
	if err != nil {
		return err
	}
	for _, p := range partsCheck {
		if p.AgentID == sess.AgentID && (p.SessionID == nil || *p.SessionID == sess.ID) {
			return nil
		}
	}
	ref, err := s.messaging.RefuseOutsideThread(ctx, actor, th, domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Thread %d was not found.", th.ID),
		"Verify the target thread identifier.",
	))
	if err != nil {
		return err
	}
	return ref
}

func (s *Service) postAndPublishTaskDelivery(
	ctx context.Context,
	th domain.Thread,
	sess domain.SessionDetail,
	content, summary string,
	eventData []byte,
	now time.Time,
) (domain.Message, error) {
	authorAgent := sess.AgentID
	authorSession := sess.ID
	var (
		created     domain.Message
		notifyMach  []int64
		notifyUsers []int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		msg, mach, users, txErr := s.messaging.PostTaskDeliveryMessageInTx(txCtx, th, domain.Message{
			ThreadID:      th.ID,
			OwnerUserID:   th.OwnerUserID,
			TeamID:        th.TeamID,
			Kind:          domain.MessageKindMessage,
			AuthorAgent:   &authorAgent,
			AuthorSession: &authorSession,
			Content:       content,
			Summary:       summary,
			EventData:     eventData,
			CreatedAt:     now,
		}, now)
		if txErr != nil {
			return txErr
		}
		notifyMach = mach
		notifyUsers = users
		created = msg
		return nil
	})
	if err != nil {
		return domain.Message{}, err
	}
	s.messaging.PublishThreadEvent(ctx, th, notifyMach, notifyUsers, domain.LiveMessageCreated{
		ThreadID: th.ID, MessageID: created.ID, Kind: string(created.Kind),
	}, now)
	return created, nil
}

func taskDeliveryTermReason(payload domain.TaskDeliveryPayload) string {
	if payload.Status != domain.TaskDeliveryStatusBlocked {
		return "task delivered"
	}
	if oneLine := domain.OneLine(strings.TrimSpace(payload.Blocked), 120); oneLine != "" {
		return "task blocked: " + oneLine
	}
	return "task blocked"
}
