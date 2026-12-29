package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
)

const openRequestResumeLimit = 200

func loadOpenRequestResumes(
	ctx context.Context, q Querier, crypto contentCrypto, viewerUserID, threadID int64, target string, args []any,
) ([]domain.OpenRequestResume, error) {
	rows, err := q.Query(ctx, `
		SELECT m.id, m.content, m.options, m.content_key_id, m.created_at,
		       COALESCE(m.author_agent, 0), COALESCE(a.agent_type, ''),
		       BOOL_OR(rs.started_at IS NOT NULL), BOOL_OR(rs.received_at IS NOT NULL)
		FROM messages m
		JOIN request_statuses rs ON rs.message_id = m.id
		LEFT JOIN agents a ON a.id = m.author_agent
		WHERE m.thread_id = $1 AND m.id >= $2 AND m.kind = 'request'
		  AND m.deleted_at IS NULL AND m.archived_at IS NULL AND m.withdrawn_at IS NULL
		  AND `+target+`
		  AND `+openRequestRowSQL("m", "rs")+`
		GROUP BY m.id, a.agent_type
		ORDER BY m.id DESC
		LIMIT `+fmt.Sprint(openRequestResumeLimit), args...)
	if err != nil {
		return nil, fmt.Errorf("list open requests of thread %d: %w", threadID, err)
	}
	var authorIDs []int64
	requests, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.OpenRequestResume, error) {
		var (
			r                 = domain.OpenRequestResume{ThreadID: threadID}
			options           []byte
			keyID             *string
			author            int64
			agentType         string
			started, received bool
		)
		if err := row.Scan(&r.ID, &r.Content, &options, &keyID, &r.At, &author, &agentType, &started, &received); err != nil {
			return r, err
		}
		var err error
		if r.Content, err = crypto.openMessageText(threadID, "content", keyID, r.Content); err != nil {
			return r, err
		}
		if options, err = crypto.openMessageJSON(threadID, "options", keyID, options); err != nil {
			return r, err
		}
		r.Options = domain.ParseRequestOptions(options)
		r.State = domain.OpenRequestState(started, received)
		r.Human = domain.IsHumanAgentType(agentType)
		authorIDs = append(authorIDs, author)
		return r, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read open requests of thread %d: %w", threadID, err)
	}
	names, err := recallAuthorNames(ctx, q, viewerUserID, authorIDs)
	if err != nil {
		return nil, err
	}
	for i := range requests {
		if requests[i].Author = names[authorIDs[i]]; requests[i].Author == "" {
			requests[i].Author = "Odea"
		}
	}
	return requests, nil
}
