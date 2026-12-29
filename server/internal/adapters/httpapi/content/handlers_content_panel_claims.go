package content

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func (h *Handler) handleTakePanel(resp http.ResponseWriter, req *http.Request) {
	h.claimPanel(resp, req, h.deps.Content.TakePanel)
}

func (h *Handler) handleReleasePanel(resp http.ResponseWriter, req *http.Request) {
	h.claimPanel(resp, req, h.deps.Content.ReleasePanel)
}

func (h *Handler) claimPanel(resp http.ResponseWriter, req *http.Request, claim func(context.Context, domain.Actor, contentapp.PanelClaimInput) error) {
	actor, _ := httpx.ActorFromContext(req.Context())
	if err := h.requireDB(); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(req.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(req.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	var body panelClaimBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	err = claim(req.Context(), actor, contentapp.PanelClaimInput{
		ThreadID: threadID,
		BlockID:  blockID,
		Confirm:  body.Confirm,
		Name:     func(writer domain.ActorIdentity) string { return h.writerName(req.Context(), actor, writer) },
	})
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	blk, err := h.loadBlockJSON(req.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, blk)
}

func (h *Handler) writerName(ctx context.Context, actor domain.Actor, writer domain.ActorIdentity) string {
	httpx.MaskActorIdentitiesForViewer(ctx, h.deps.Reads, actor.UserID, &writer)
	switch {
	case writer.External:
		return writer.Name
	case writer.SessionCode != "":
		return writer.Handle() + "#" + writer.SessionCode
	default:
		return writer.Handle()
	}
}

func (h *Handler) collectWriterWarning(ctx context.Context, actor domain.Actor, warnings *[]domain.DeckWarning) func(domain.Block) {
	return func(panel domain.Block) {
		*warnings = append(*warnings, domain.PanelWriterWarning(h.writerName(ctx, actor, panel.Claim.Writer), panel.Position, panel.Type))
	}
}
