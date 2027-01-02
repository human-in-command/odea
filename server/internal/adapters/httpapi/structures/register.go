package structures

import (
	"log/slog"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
)

type Handler struct {
	svc    *structuresapp.Service
	reads  *httpx.ReadModel
	logger *slog.Logger
}

func Register(mux *http.ServeMux, svc *structuresapp.Service, reads *httpx.ReadModel, logger *slog.Logger) *Handler {
	if mux == nil || svc == nil {
		return nil
	}
	handler := &Handler{svc: svc, reads: reads, logger: logger}
	mux.HandleFunc("GET /api/v3/structures", handler.handleAgentList)
	mux.HandleFunc("POST /api/v3/structures", handler.handleAgentCreate)
	mux.HandleFunc("GET /api/v3/structures/{structure_id}", handler.handleAgentRead)
	mux.HandleFunc("POST /api/v3/structures/{structure_id}/versions", handler.handleAgentSave)
	mux.HandleFunc("POST /api/v3/structures/{structure_id}/versions/{number}/validate", handler.handleAgentValidate)
	mux.HandleFunc("POST /api/v3/structures/{structure_id}/crews", handler.handleAgentInstall)
	mux.HandleFunc("POST /api/v3/structures/{structure_id}/archive", handler.handleAgentArchive)
	mux.HandleFunc("POST /api/v3/crews/{crew_id}/mode", handler.handleAgentSwitchMode)
	mux.HandleFunc("POST /api/v3/crews/{crew_id}/replace", handler.handleAgentReplace)
	mux.HandleFunc("POST /api/v3/crews/{crew_id}/remove", handler.handleAgentRemove)
	mux.HandleFunc("POST /api/v3/crews/{crew_id}/ready", handler.handleAgentReady)
	mux.HandleFunc("POST /api/v3/crews/{crew_id}/pause", handler.handleAgentPauseCrew)
	mux.HandleFunc("POST /api/v3/crews/{crew_id}/resume", handler.handleAgentResumeCrew)
	mux.HandleFunc("GET /api/v3/ui/structures", handler.handleList)
	mux.HandleFunc("POST /api/v3/ui/structures", handler.handleCreate)
	mux.HandleFunc("GET /api/v3/ui/structures/{structure_id}", handler.handleRead)
	mux.HandleFunc("PUT /api/v3/ui/structures/{structure_id}/layout", handler.handleSaveLayout)
	mux.HandleFunc("POST /api/v3/ui/structures/{structure_id}/duplicate", handler.handleDuplicate)
	mux.HandleFunc("GET /api/v3/ui/structures/{structure_id}/versions", handler.handleHistory)
	mux.HandleFunc("POST /api/v3/ui/structures/{structure_id}/versions", handler.handleSave)
	mux.HandleFunc("GET /api/v3/ui/structures/{structure_id}/versions/{number}", handler.handleReadVersion)
	mux.HandleFunc("POST /api/v3/ui/structures/{structure_id}/versions/{number}/validate", handler.handleValidate)
	mux.HandleFunc("GET /api/v3/ui/structures/{structure_id}/versions/{number}/comparison", handler.handleCompare)
	mux.HandleFunc("GET /api/v3/ui/structures/{structure_id}/changes", handler.handleChanges)
	mux.HandleFunc("GET /api/v3/ui/structures/{structure_id}/figures", handler.handleFigures)
	mux.HandleFunc("POST /api/v3/ui/structures/{structure_id}/crews", handler.handleInstall)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/replace", handler.handleReplace)
	mux.HandleFunc("GET /api/v3/ui/crews/{crew_id}/removal-preview", handler.handleRemovalPreview)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/remove", handler.handleRemove)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/apply", handler.handleApplyWaiting)
	mux.HandleFunc("DELETE /api/v3/ui/crews/{crew_id}/waiting", handler.handleCancelWaiting)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/mode", handler.handleSwitchMode)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/pause", handler.handlePauseCrew)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/resume", handler.handleResumeCrew)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/fill", handler.handleFillCrew)
	mux.HandleFunc("PUT /api/v3/ui/crews/{crew_id}/documents", handler.handleNameDocuments)
	mux.HandleFunc("POST /api/v3/ui/structure-requests/{request_id}/accept", handler.handleAccept)
	mux.HandleFunc("POST /api/v3/ui/structure-requests/{request_id}/refuse", handler.handleRefuse)
	mux.HandleFunc("POST /api/v3/ui/structure-requests/{request_id}/close", handler.handleClose)
	mux.HandleFunc("POST /api/v3/ui/structures/{structure_id}/archive", handler.handleArchive)
	mux.HandleFunc("POST /api/v3/ui/structures/{structure_id}/restore", handler.handleRestore)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/seats/{seat_key}/sessions", handler.handlePlaceSession)
	mux.HandleFunc("DELETE /api/v3/ui/crews/{crew_id}/seats/{seat_key}/sessions/{session_id}", handler.handleFreeSession)
	mux.HandleFunc("GET /api/v3/ui/crews/{crew_id}/threads/{thread_key}/link", handler.handleReadThreadLink)
	mux.HandleFunc("POST /api/v3/ui/crews/{crew_id}/threads/{thread_key}/link", handler.handleLinkThread)
	return handler
}

func (handler *Handler) answer(resp http.ResponseWriter, req *http.Request, status int, view structuresapp.StructureView, err error) {
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, status, structureToJSON(view, handler.seatedSessions(req.Context(), view.Occupants)))
}

func versionPath(req *http.Request) (int64, int, error) {
	structureID, err := httpx.ParsePositiveID(req.PathValue("structure_id"), "structure_id")
	if err != nil {
		return 0, 0, err
	}
	number, err := httpx.ParsePositiveInt(req.PathValue("number"), "number")
	return structureID, number, err
}
