package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var _ uiports.UIForYouThreadsRepository = (*UIRepo)(nil)

// ListForYouSessionCards loads open compactions and active context-measured sessions in one query.
func (r *UIRepo) ListForYouSessionCards(ctx context.Context, userID int64) (uiports.UIForYouSessionCardsData, error) {
	var out uiports.UIForYouSessionCardsData
	rows, err := r.q(ctx).Query(ctx, forYouSessionCardsQuery(), userID, domain.ActionTypeSessionCompact)
	if err != nil {
		return out, fmt.Errorf("list for-you session cards: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		if err := r.appendForYouSessionCardRow(rows, &out); err != nil {
			return out, fmt.Errorf("scan for-you session card: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate for-you session cards: %w", err)
	}
	out.DeclaredModelsRead = true
	return out, nil
}

func (r *UIRepo) appendForYouSessionCardRow(rows pgx.Rows, out *uiports.UIForYouSessionCardsData) error {
	var (
		section                            string
		ord, actionID, sessionID           int64
		actionType, actionState, reqHandle string
		paramsRaw                          []byte
		paramsKeyID                        *string
		actionOwnerID                      int64
		sessionCode                        string
		sessionRole                        *string
		handle, repo                       string
		requestedAt                        *time.Time
		capabilities                       []byte
		measure                            uiports.UIForYouSessionMeasure
	)
	if err := rows.Scan(
		&section, &ord, &actionID, &sessionID, &actionType, &actionState, &reqHandle, &paramsRaw, &paramsKeyID, &actionOwnerID,
		&sessionCode, &sessionRole, &handle, &repo, &measure.MachineID, &measure.AgentType,
		&measure.Model, &measure.LastSeenAt, &requestedAt, &measure.ContextUsed, &measure.ContextMax,
		&measure.Nature, &measure.MetricState, &measure.Reason, &measure.MeasuredAt, &measure.MeasuredFor, &capabilities,
	); err != nil {
		return err
	}
	switch section {
	case "models":
		if raw := installationDeclaredModelsRaw(paramsRaw, capabilities); len(raw) > 0 {
			out.DeclaredModels = append(out.DeclaredModels, uiports.UIOverviewDeclaredModelsRow{
				MachineID: measure.MachineID, Tool: measure.AgentType, ModelsRaw: raw,
			})
		}
	case "compaction":
		var err error
		if paramsRaw, err = r.crypto.openActionJSON(actionOwnerID, "parameters", paramsKeyID, paramsRaw); err != nil {
			return err
		}
		out.Compactions = append(out.Compactions, uiports.UIForYouCompactionRow{
			ActionID:        actionID,
			SessionID:       sessionID,
			ActionType:      actionType,
			ActionState:     domain.ActionState(actionState),
			SessionCode:     sessionCode,
			RequesterHandle: reqHandle,
			ParametersRaw:   paramsRaw,
			Handle:          handle,
			SessionRole:     sessionRole,
			RequestedAt:     derefTime(requestedAt),
			Measure:         measure,
		})
	case "context":
		if measure.ContextUsed == nil {
			return nil
		}
		out.ContextSessions = append(out.ContextSessions, uiports.UIForYouContextSessionRow{
			SessionID:   sessionID,
			SessionCode: sessionCode,
			Handle:      handle,
			Repo:        repo,
			SessionRole: sessionRole,
			ContextUsed: *measure.ContextUsed,
			Measure:     measure,
		})
	}
	return nil
}

// ListForYouOpenThreadCards loads open threads, wakeups, last visible messages, and excerpts in one query.
func (r *UIRepo) ListForYouOpenThreadCards(ctx context.Context, userID int64) (uiports.UIForYouOpenThreadCardsData, error) {
	out := uiports.UIForYouOpenThreadCardsData{
		NextWakeups: make(map[int64]uiports.UIForYouNextWakeupRow),
	}
	rows, err := r.q(ctx).Query(ctx, forYouOpenThreadCardsQuery(), userID)
	if err != nil {
		return out, fmt.Errorf("list for-you open thread cards: %w", err)
	}
	defer rows.Close()

	var replyFileMsgIDs []int64
	for rows.Next() {
		if err := r.appendForYouOpenThreadCardRow(rows, &out, &replyFileMsgIDs); err != nil {
			return out, fmt.Errorf("scan for-you open thread card: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate for-you open thread cards: %w", err)
	}
	rows.Close()

	if len(replyFileMsgIDs) > 0 {
		if err := r.setExcerptReplyFiles(ctx, out.Excerpts, replyFileMsgIDs); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (r *UIRepo) appendForYouOpenThreadCardRow(rows pgx.Rows, out *uiports.UIForYouOpenThreadCardsData, replyFileMsgIDs *[]int64) error {
	var (
		section            string
		ord, tid, msgID    int64
		id1, id2, id3, id4 int64
		b1                 bool
		ts1, ts2           *time.Time
		s1, s2, s3, s4, s5 *string
		s6, s7, s8, s9     *string
	)
	if err := rows.Scan(
		&section, &ord, &tid, &msgID, &id1, &id2, &id3, &id4,
		&b1, &ts1, &ts2, &s1, &s2, &s3, &s4, &s5, &s6, &s7, &s8, &s9,
	); err != nil {
		return err
	}
	switch section {
	case "thread":
		subject, err := r.crypto.readOptionalThreadText(tid, "subject", s7, s1)
		if err != nil {
			return fmt.Errorf("open thread %d subject: %w", tid, err)
		}
		goal, err := r.crypto.readOptionalThreadText(tid, "goal", s7, s3)
		if err != nil {
			return fmt.Errorf("open thread %d goal: %w", tid, err)
		}
		pinNote, err := r.crypto.readOptionalContentTextPtr(domain.ThreadContentScope("thread_pins", "note", tid), s8, s5)
		if err != nil {
			return fmt.Errorf("open thread %d pin note: %w", tid, err)
		}
		out.Threads = append(out.Threads, uiports.UIForYouOpenThreadRow{
			ID: tid, Subject: subject, State: domain.ThreadState(derefText(s2)),
			LastActivity: derefTime(ts1), Goal: goal, LastMessageID: msgID,
			PinKind: s4, PinNote: pinNote, PinnedAt: ts2, Scope: derefText(s6), MeParticipant: b1,
		})
	case "wakeup":
		body, err := r.crypto.readOptionalContentText(domain.ThreadContentScope("wakeups", "body", tid), s2, s1)
		if err != nil {
			return fmt.Errorf("open thread %d wakeup body: %w", tid, err)
		}
		out.NextWakeups[tid] = uiports.UIForYouNextWakeupRow{
			At: derefTime(ts1), Body: body, Recurring: b1,
		}
	case "last_vis":
		var author *string
		if id1 != 0 {
			handle := domain.FormatAgentHandle(derefText(s3), derefText(s2), derefText(s4) == domain.AgentTypeHuman)
			author = &handle
		}
		out.LastVisible = append(out.LastVisible, uiports.UIForYouLastVisibleRow{
			ThreadID: tid, MessageID: msgID, Kind: domain.MessageKind(derefText(s1)),
			Author: author, AgentID: id1, AgentName: derefText(s3), AgentType: derefText(s4), OwnerUserID: id2,
		})
	case "excerpt":
		excerpt, err := r.crypto.openMessageOptString(tid, "summary", s9, s7)
		if err != nil {
			return err
		}
		if excerpt == "" {
			plainContent, err := r.crypto.openMessageOptString(tid, "content", s9, s8)
			if err != nil {
				return err
			}
			excerpt = domain.TruncateRunes(plainContent, 160)
		}
		out.Excerpts = append(out.Excerpts, uiports.UIForYouExcerptRow{
			ThreadID: tid, MessageID: msgID, AutoRequestID: id3, ReplyTo: id4,
			AgentID: id1, OwnerUserID: id2,
			Author:    domain.FormatAgentHandle(derefText(s2), derefText(s1), derefText(s5) == domain.AgentTypeHuman),
			AgentName: derefText(s2),
			AgentType: derefText(s5), Repo: derefText(s6), Excerpt: excerpt,
			SessionCode: s3, SessionRole: s4, CreatedAt: derefTime(ts1),
		})
		if b1 {
			*replyFileMsgIDs = append(*replyFileMsgIDs, msgID)
		}
	}
	return nil
}

// setExcerptReplyFiles sets the file each excerpted attachment reply answers.
func (r *UIRepo) setExcerptReplyFiles(ctx context.Context, list []uiports.UIForYouExcerptRow, ids []int64) error {
	files, err := NewMessagingRepo(r.pool).ListSeenReplyFiles(ctx, ids, 0, 0)
	if err != nil {
		return err
	}
	for i := range list {
		if f, ok := files[list[i].MessageID]; ok {
			list[i].ReplyFile = &f
		}
	}
	return nil
}
