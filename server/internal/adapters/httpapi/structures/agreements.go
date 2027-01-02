package structures

import (
	"log/slog"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type agreementHandler struct {
	desk   *structuresapp.AgreementDesk
	logger *slog.Logger
}

func RegisterAgreements(mux *http.ServeMux, desk *structuresapp.AgreementDesk, logger *slog.Logger) {
	if mux == nil || desk == nil {
		return
	}
	handler := agreementHandler{desk: desk, logger: logger}
	mux.HandleFunc("GET /api/v3/agreements", handler.handleList)
	mux.HandleFunc("POST /api/v3/agreements/{agreement_id}/answer", handler.handleAnswer)
}

func (handler agreementHandler) handleList(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	waiting, err := handler.desk.ListWaitingAgreements(req.Context(), actor)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, apiv3.AgreementsResponse{Agreements: domain.ShownAgreements(waiting)})
}

func (handler agreementHandler) handleAnswer(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	agreementID, err := httpx.ParsePositiveID(req.PathValue("agreement_id"), "agreement_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body answerAgreementBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	answer, refusal := domain.ReadAgreementAnswer(actor, body.Answer, body.Reason)
	if refusal != nil {
		httpx.WriteError(resp, req, handler.logger, refusal)
		return
	}
	settled, err := handler.desk.AnswerAgreement(req.Context(), actor, agreementID, answer)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, domain.WaitingAgreement{CrewAgreement: settled}.Shown())
}
