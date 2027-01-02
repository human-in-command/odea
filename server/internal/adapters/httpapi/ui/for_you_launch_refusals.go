package ui

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type ForYouLaunchRefusalJSON struct {
	httpx.ForYouSpaces
	httpx.ForYouItemContext
	HandoffID  *int64                   `json:"handoff_id,omitempty"`
	ID         int64                    `json:"id"`
	Kind       domain.LaunchRefusalKind `json:"kind"`
	Machine    string                   `json:"machine"`
	MachineID  *int64                   `json:"machine_id"`
	OccurredAt string                   `json:"occurred_at"`
	Reason     string                   `json:"reason"`
	ReasonCode string                   `json:"reason_code,omitempty"`
	Repo       string                   `json:"repo,omitempty"`
	Session    *forYouSessionRef        `json:"session"`
	TriedTools []string                 `json:"tried_tools,omitempty"`

	actionID      int64
	sessionID     int64
	threadID      int64
	threadSubject string
}

type LaunchRefusalSeenResponseJSON struct {
	ID     int64  `json:"id"`
	OK     bool   `json:"ok"`
	SeenAt string `json:"seen_at"`
}

func forYouLaunchRefusals(rows []domain.LaunchRefusal) []ForYouLaunchRefusalJSON {
	out := make([]ForYouLaunchRefusalJSON, 0, len(rows))
	for _, r := range rows {
		var machineID *int64
		if r.MachineID > 0 {
			mid := r.MachineID
			machineID = &mid
		}
		var sess *forYouSessionRef
		var sessionID int64
		if r.SessionID != nil && *r.SessionID > 0 {
			sessionID = *r.SessionID
			name := r.SessionName
			if name == "" {
				name = r.SessionCode
			}
			sess = &forYouSessionRef{
				ID:   sessionID,
				Code: r.SessionCode,
				Name: name,
			}
		}
		var actionID int64
		if r.ActionID != nil && *r.ActionID > 0 {
			actionID = *r.ActionID
		}
		var threadID int64
		if r.ThreadID != nil && *r.ThreadID > 0 {
			threadID = *r.ThreadID
		}
		var triedTools []string
		if len(r.TriedTools) > 0 {
			triedTools = append([]string(nil), r.TriedTools...)
		}
		out = append(out, ForYouLaunchRefusalJSON{
			HandoffID:     r.HandoffID,
			ID:            r.ID,
			Kind:          r.Kind,
			Machine:       r.MachineName,
			MachineID:     machineID,
			OccurredAt:    r.OccurredAt.UTC().Format(time.RFC3339Nano),
			Reason:        r.Reason,
			ReasonCode:    r.ReasonCode,
			Repo:          r.Repo,
			Session:       sess,
			TriedTools:    triedTools,
			actionID:      actionID,
			sessionID:     sessionID,
			threadID:      threadID,
			threadSubject: r.ThreadSubject,
		})
	}
	return out
}

func (h *Handler) handleUILaunchRefusalSeen(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	refusalID, err := httpx.ParsePositiveID(r.PathValue("refusal_id"), "refusal_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	seen, err := h.deps.UI.MarkLaunchRefusalSeen(r.Context(), actor, refusalID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	seenAt := h.deps.Clock.Now().UTC()
	if seen.SeenAt != nil {
		seenAt = seen.SeenAt.UTC()
	}
	httpx.WriteJSON(w, http.StatusOK, LaunchRefusalSeenResponseJSON{
		ID:     seen.ID,
		OK:     true,
		SeenAt: seenAt.Format(time.RFC3339Nano),
	})
}
