// Package runtime serves the HTTP routes of running sessions.
package runtime

import (
	"context"
	"log/slog"
	"net/http"

	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type handoffSide interface {
	FinishHandoffIfIdle(ctx context.Context, sessionID int64) (bool, error)
	MaybeSendHandoffNoteReminder(ctx context.Context, sessionID int64) (bool, error)
}

type Deps struct {
	Logger   *slog.Logger
	Runtime  *runtimeapp.Service
	Handoffs handoffSide

	PublishSessionTeamUIEventAsync func(ctx context.Context, sessionIDs []int64, live domain.LiveEvent)
	ServedVersionForMachine        func(machineName string) string
	BuildConnectorAction           func(ctx context.Context, act domain.Action) apiv3.Action
}

type handler struct {
	deps Deps
}

func Register(mux *http.ServeMux, deps Deps) {
	if deps.Runtime == nil {
		return
	}
	requireDeps(deps)
	h := &handler{deps: deps}

	mux.HandleFunc("POST /api/v3/connector/wait", h.handleConnectorWait)
	mux.HandleFunc("PUT /api/v3/connector/sessions/metrics", h.handleConnectorSessionsMetrics)
	mux.HandleFunc("PUT /api/v3/connector/activity", h.handleConnectorActivity)
	mux.HandleFunc("PUT /api/v3/connector/permissions", h.handleConnectorPutPermissions)
	mux.HandleFunc("GET /api/v3/connector/permissions/{id}/answer", h.handleConnectorPermissionAnswer)
	mux.HandleFunc("DELETE /api/v3/connector/permissions/{id}", h.handleConnectorDeletePermission)
	mux.HandleFunc("GET /api/v3/connector/reconnect", h.handleConnectorReconnect)
	mux.HandleFunc("POST /api/v3/connector/reconnect/{id}", h.handleConnectorReconnectStep)
	mux.HandleFunc("POST /api/v3/connector/acks", h.handleConnectorAcks)
	mux.HandleFunc("POST /api/v3/connector/sessions/{session_id}/delivery", h.handleConnectorClaimDelivery)
	mux.HandleFunc("DELETE /api/v3/connector/sessions/{session_id}/delivery", h.handleConnectorReleaseDelivery)
	mux.HandleFunc("POST /api/v3/connector/sessions/{session_id}/pending", h.handleConnectorPending)
	mux.HandleFunc("POST /api/v3/connector/sessions/{session_id}/pending/{line_id}/delivered", h.handleConnectorPendingDelivered)
	mux.HandleFunc("PUT /api/v3/connector/sessions/{session_id}/welcome", h.handlePutServedWelcome)
	mux.HandleFunc("POST /api/v3/ui/permissions/{id}/answer", h.handleDecidePermission)
	mux.HandleFunc("POST /api/v3/ui/reconnect", h.handleStartReconnect)
	mux.HandleFunc("POST /api/v3/sessions/me/deliver", h.handleDeliverTask)
}

func requireDeps(deps Deps) {
	for _, dep := range []struct {
		name    string
		missing bool
	}{
		{"Handoffs", deps.Handoffs == nil},
		{"PublishSessionTeamUIEventAsync", deps.PublishSessionTeamUIEventAsync == nil},
		{"ServedVersionForMachine", deps.ServedVersionForMachine == nil},
		{"BuildConnectorAction", deps.BuildConnectorAction == nil},
	} {
		if dep.missing {
			panic("runtimehttp.Register: " + dep.name + " is required")
		}
	}
}
