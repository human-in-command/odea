package launch

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	launchapp "odea/server/internal/app/launch"
)

type uiSeatLaunchBody struct {
	_                      struct{}         `api:"name=UiSeatLaunchIn"`
	Machine                string           `json:"machine" api:"required,max=63,min=1"`
	Tool                   string           `json:"tool" api:"null,max=40"`
	Model                  string           `json:"model" api:"null,max=100"`
	Level                  string           `json:"level" api:"null,max=30"`
	Role                   string           `json:"role" api:"null,max=60"`
	Brief                  string           `json:"brief" api:"null"`
	Repository             string           `json:"repository" api:"null,max=100"`
	Folder                 string           `json:"folder" api:"null,max=1024"`
	Reasoning              string           `json:"reasoning" api:"null,max=40"`
	ThreadID               int64            `json:"thread_id"`
	NewThread              *uiNewThreadBody `json:"new_thread" api:"null"`
	Confirm                bool             `json:"confirm" api:"default=false"`
	ConfirmExhausted       bool             `json:"confirm_exhausted" api:"default=false"`
	ConfirmUntestedVersion bool             `json:"confirm_untested_version" api:"default=false"`
	ConfirmRunning         bool             `json:"confirm_running" api:"default=false"`
}

func (h *Handler) handleUILaunchIntoSeat(writer http.ResponseWriter, request *http.Request) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	crewID, err := httpx.ParsePositiveID(request.PathValue("crew_id"), "crew_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body uiSeatLaunchBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if body.ThreadID > 0 {
		if err := h.deps.VerifyThreadLaunchAccess(request.Context(), actor, body.ThreadID); err != nil {
			httpx.WriteError(writer, request, h.deps.Logger, err)
			return
		}
	}
	input := launchapp.LaunchSessionInput{
		CrewID:                 crewID,
		Seat:                   request.PathValue("seat_key"),
		ThreadID:               body.ThreadID,
		Machine:                body.Machine,
		Tool:                   body.Tool,
		Model:                  body.Model,
		Level:                  body.Level,
		Role:                   body.Role,
		Brief:                  body.Brief,
		Repo:                   body.Repository,
		CWD:                    body.Folder,
		Reasoning:              body.Reasoning,
		Confirm:                body.Confirm,
		ConfirmExhausted:       body.ConfirmExhausted,
		ConfirmUntestedVersion: body.ConfirmUntestedVersion,
		ConfirmRunning:         body.ConfirmRunning,
	}
	if body.NewThread != nil {
		input.NewThread = &launchapp.NewThreadSpec{Subject: body.NewThread.Subject}
	}
	res, err := h.deps.Launches.LaunchIntoSeat(request.Context(), actor, input, h.deps.RecordRepoApprovalRefusal)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusCreated, LaunchResultToJSON(res))
}
