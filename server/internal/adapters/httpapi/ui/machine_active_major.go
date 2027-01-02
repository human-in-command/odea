package ui

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type activeMajorSetter interface {
	SetActiveMajor(
		ctx context.Context,
		actor domain.Actor,
		machineID int64,
		tool string,
		major string,
		confirmUntested bool,
		now time.Time,
	) (domain.ActiveMajorResult, error)
}

type uiSetActiveMajorRequest struct {
	_                      struct{} `api:"name=ActiveMajorIn"`
	Major                  string   `json:"major" api:"required,min=1,max=20"`
	ConfirmUntestedVersion bool     `json:"confirm_untested_version" api:"default=false"`
}

// MachineActiveMajorResponse reports the active major after switching on a machine.
type MachineActiveMajorResponse struct {
	ActiveMajor     string `json:"active_major"`
	SelectedMajorBy string `json:"selected_major_by"`
	SelectedMajorAt string `json:"selected_major_at"`
}

func (h *Handler) handleUISetActiveMajor(resp http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	machineID, err := httpx.ParsePositiveID(req.PathValue("machine_id"), "machine_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	var body uiSetActiveMajorRequest
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	if h.deps.ActiveMajors == nil {
		httpx.WriteError(resp, req, h.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	now := h.deps.Clock.Now().UTC()
	res, err := h.deps.ActiveMajors.SetActiveMajor(req.Context(), actor, machineID, req.PathValue("tool"), body.Major, body.ConfirmUntestedVersion, now)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, MachineActiveMajorResponse{
		ActiveMajor:     res.ActiveMajor,
		SelectedMajorBy: res.SelectedMajorBy,
		SelectedMajorAt: res.SelectedMajorAt.UTC().Format(time.RFC3339Nano),
	})
}
