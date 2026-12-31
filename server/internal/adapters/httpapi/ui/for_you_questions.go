package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// ForYouQuestionJSON is a question waiting for the human in For You. Fields
// follow the sorted JSON names, the order the former map encoder used. A
// foreign author shows only what the viewer may know.
type ForYouQuestionJSON struct {
	AnswerMode  apiv3.QuestionAnswerMode   `json:"answer_mode,omitempty"`
	AnswerState *apiv3.QuestionAnswerState `json:"answer_state,omitempty"`
	// AutoDepartsAt is when the automatic answer leaves; absent when the card
	// stays with the person.
	AutoDepartsAt *string `json:"auto_departs_at,omitempty"`
	httpx.ForYouSpaces
	AuthorAgentType        string                `json:"author_agent_type,omitempty"`
	AuthorExternal         bool                  `json:"author_external,omitempty"`
	AuthorHandle           string                `json:"author_handle"`
	AuthorOwnerDisplayName string                `json:"author_owner_display_name,omitempty"`
	AuthorPublicNameSource string                `json:"author_public_name_source,omitempty"`
	AuthorRef              string                `json:"author_ref,omitempty"`
	AuthorRepo             *string               `json:"author_repo"`
	AuthorSessionCode      *string               `json:"author_session_code"`
	AuthorSessionRole      *string               `json:"author_session_role"`
	ColorHex               string                `json:"color_hex,omitempty"`
	ColorSlot              *int                  `json:"color_slot,omitempty"`
	Confidences            []int                 `json:"confidences,omitempty"`
	Content                string                `json:"content"`
	CreatedAt              string                `json:"created_at"`
	ExpiredAt              *string               `json:"expired_at,omitempty"`
	ExpiresAt              *string               `json:"expires_at,omitempty"`
	Late                   *string               `json:"late"`
	MessageID              int64                 `json:"message_id"`
	Options                json.RawMessage       `json:"options"`
	ProjectName            string                `json:"project_name,omitempty"`
	Recommended            *int                  `json:"recommended"`
	RemindBack             bool                  `json:"remind_back,omitempty"`
	RequestID              int64                 `json:"request_id"`
	Stakes                 apiv3.CardStakes      `json:"stakes,omitempty"`
	Summary                string                `json:"summary"`
	ThreadID               int64                 `json:"thread_id"`
	ThreadSubject          string                `json:"thread_subject"`
	Tier                   apiv3.QuestionTier    `json:"tier"`
	Urgency                apiv3.QuestionUrgency `json:"urgency"`
}

func (q *ForYouQuestionJSON) SpacedThreadID() int64 { return q.ThreadID }

// forYouQuestions lists the pending requests as For You questions.
func forYouQuestions(pending []uiports.UIPendingRequest, now time.Time) []ForYouQuestionJSON {
	out := make([]ForYouQuestionJSON, 0, len(pending))
	ordered := slices.Clone(pending)
	slices.SortStableFunc(ordered, func(left, right uiports.UIPendingRequest) int {
		return domain.CompareForYouQuestions(forYouRankOf(left, now), forYouRankOf(right, now))
	})
	for _, q := range ordered {
		out = append(out, ForYouQuestionOf(q, now))
	}
	return out
}

func forYouRankOf(q uiports.UIPendingRequest, now time.Time) domain.ForYouRank {
	return domain.ForYouRank{
		Urgency:    q.Urgency,
		ExpiresAt:  q.ExpiresAt,
		RemindBack: domain.ReminderRankAt(q.RemindAt, now) == domain.ReminderRankTop,
	}
}

func ForYouQuestionOf(q uiports.UIPendingRequest, now time.Time) ForYouQuestionJSON {
	opts := httpx.CanonicalRawJSON(q.Options)
	content := strings.TrimSpace(q.Content)
	if content == "" {
		content = strings.TrimSpace(q.Summary)
	}
	out := ForYouQuestionJSON{
		AnswerMode:        q.AnswerMode,
		AnswerState:       q.AnswerState,
		AuthorHandle:      q.AuthorHandle,
		AuthorRepo:        q.AuthorRepo,
		AuthorSessionCode: q.AuthorSessionCode,
		AuthorSessionRole: q.AuthorSessionRole,
		Content:           content,
		CreatedAt:         q.CreatedAt.UTC().Format(time.RFC3339Nano),
		Late:              computeRequestLate(q, now, 15),
		MessageID:         q.MessageID,
		Options:           opts,
		Recommended:       q.Recommended,
		RemindBack:        forYouRankOf(q, now).RemindBack,
		RequestID:         q.MessageID,
		Summary:           q.Summary,
		ThreadID:          q.ThreadID,
		ThreadSubject:     q.ThreadSubject,
	}
	if repo := q.AuthorRepo; repo != nil && domain.HasProjectName(*repo) {
		slot, _ := domain.ProjectColor(*repo, nil, nil)
		if q.ColorSlot != nil {
			slot = *q.ColorSlot
		}
		out.ColorSlot, out.ColorHex = &slot, q.ColorHex
	}
	out.Urgency, out.Tier = q.Urgency, forYouRankOf(q, now).Tier()
	out.ExpiresAt, out.ExpiredAt = httpx.OptionalTimeJSON(q.ExpiresAt), httpx.OptionalTimeJSON(q.ExpiredAt)
	out.Confidences = q.Confidences
	out.ProjectName = q.ProjectName
	if s := apiv3.CardStakes(q.Stakes); s.Valid() {
		out.Stakes = s
	}
	if q.AuthorExternal {
		out.AuthorExternal = true
		if q.AuthorAgentType != "" {
			out.AuthorAgentType = httpx.FormatAgentTypeV3(q.AuthorAgentType)
		}
		out.AuthorPublicNameSource = q.AuthorPublicNameSource
		out.AuthorOwnerDisplayName = q.AuthorOwnerName
		out.AuthorRef = q.AuthorRef
	}
	return out
}

// ForYouQuestionRefTexts collects the texts of the questions in which
// references are resolved: bodies, summaries and option labels.
func ForYouQuestionRefTexts(questions []ForYouQuestionJSON) []string {
	refTexts := make([]string, 0, len(questions)*2)
	for _, q := range questions {
		if q.Content != "" {
			refTexts = append(refTexts, q.Content)
		}
		if q.Summary != "" {
			refTexts = append(refTexts, q.Summary)
		}
		refTexts = httpx.AppendOptionRefTexts(refTexts, q.Options)
	}
	return refTexts
}
