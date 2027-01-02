package content

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

var threadItemSegments = map[string]domain.ThreadItemKind{
	"decks":       domain.ThreadItemDeck,
	"documents":   domain.ThreadItemDocument,
	"blocks":      domain.ThreadItemPanel,
	"attachments": domain.ThreadItemFile,
	"remarks":     domain.ThreadItemRemark,
	"proposals":   domain.ThreadItemProposal,
}

func threadItemOf(path string) (domain.ThreadItemRef, bool) {
	_, inThread, isFound := strings.Cut(path, "/threads/")
	segments := strings.Split(inThread, "/")
	if !isFound || len(segments) < 3 {
		return domain.ThreadItemRef{}, false
	}
	kind, isItem := threadItemSegments[segments[1]]
	threadID, threadErr := httpx.ParsePositiveID(segments[0], "thread_id")
	itemID, itemErr := httpx.ParsePositiveID(segments[2], "document_id")
	return domain.ThreadItemRef{ThreadID: threadID, Kind: kind, ID: itemID}, isItem && threadErr == nil && itemErr == nil
}

func (h *Handler) ServeThreadItem(next http.Handler, writer http.ResponseWriter, request *http.Request) {
	ref, isItem := threadItemOf(request.URL.Path)
	if !isItem || h == nil || h.deps.Content == nil {
		next.ServeHTTP(writer, request)
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	isReading := request.Method == http.MethodGet || request.Method == http.MethodHead
	if err := h.deps.Content.CheckThreadItem(request.Context(), actor, ref, isReading); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	next.ServeHTTP(writer, request)
}
