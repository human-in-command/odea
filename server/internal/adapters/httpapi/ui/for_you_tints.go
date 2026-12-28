package ui

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type tintedAuthor struct {
	session, repo *string
}

func questionAuthors(questions []ForYouQuestionJSON) []tintedAuthor {
	authors := make([]tintedAuthor, 0, len(questions))
	for _, q := range questions {
		authors = append(authors, tintedAuthor{session: q.AuthorSessionCode, repo: q.AuthorRepo})
	}
	return authors
}

func (h *Handler) cardTints(ctx context.Context, userID int64, authors []tintedAuthor) *apiv3.ThreadTints {
	var codes, repos []string
	for _, a := range authors {
		if a.session != nil {
			codes = append(codes, *a.session)
		}
		if a.repo != nil && domain.HasProjectName(*a.repo) {
			repos = append(repos, *a.repo)
		}
	}
	if len(codes) == 0 && len(repos) == 0 {
		return nil
	}
	var takeovers []domain.SessionTakeover
	if h.deps.ListSessionTakeovers != nil && len(codes) > 0 {
		var err error
		if takeovers, err = h.deps.ListSessionTakeovers(ctx, userID, codes); err != nil {
			h.warnTints(ctx, "for you takeovers unread", err)
		}
	}
	var shades map[string]int
	if h.deps.ListSessionShades != nil && len(codes) > 0 {
		var err error
		if shades, err = h.deps.ListSessionShades(ctx, userID, codes); err != nil {
			h.warnTints(ctx, "for you shades unread", err)
		}
	}
	for _, t := range takeovers {
		repos = append(repos, t.PreviousRepo)
	}
	slots, colors, err := h.loadRepoColorSlots(ctx, userID)
	if err != nil {
		h.warnTints(ctx, "for you repo colors unread", err)
	}
	domain.FillProjectColors(slots, colors, repos...)
	return &apiv3.ThreadTints{
		Colors: colors, Slots: slots,
		Takeovers: httpx.TakeoversByCode(takeovers),
		Shades:    shades,
	}
}

func (h *Handler) warnTints(ctx context.Context, message string, err error) {
	if h.deps.Logger != nil {
		h.deps.Logger.WarnContext(ctx, message, "error", err)
	}
}

func applyProjectColors(tints *apiv3.ThreadTints, repo *string, slot **int, hex *string) {
	if tints == nil || repo == nil || !domain.HasProjectName(*repo) {
		return
	}
	s, h := domain.ProjectColor(*repo, tints.Slots, tints.Colors)
	*slot, *hex = &s, h
}

func applyQuestionColors(tints *apiv3.ThreadTints, questions []ForYouQuestionJSON) {
	for i := range questions {
		q := &questions[i]
		applyProjectColors(tints, q.AuthorRepo, &q.ColorSlot, &q.ColorHex)
	}
}
