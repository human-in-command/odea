// Package handoff serves the HTTP routes of session handoffs.
package handoff

import (
	"context"
	"log/slog"
	"net/http"

	handoffapp "odea/server/internal/app/handoff"
	"odea/server/internal/domain"
)

type Deps struct {
	Logger   *slog.Logger
	Handoffs *handoffapp.Service

	FindSessionPathID func(ctx context.Context, actor domain.Actor, raw string) (int64, error)
}

type handler struct {
	deps Deps
}

func Register(mux *http.ServeMux, deps Deps) {
	if deps.Handoffs == nil {
		return
	}
	if deps.FindSessionPathID == nil {
		panic("handoffhttp.Register: FindSessionPathID is required")
	}
	routes := &handler{deps: deps}

	mux.HandleFunc("POST /api/v3/sessions/{session_id}/handoff-note", routes.handleDepositHandoffNote)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/handoff", routes.handleRequestHandoff)
	mux.HandleFunc("POST /api/v3/sessions/{session_id}/handoffs", routes.handleRequestHandoff)
	mux.HandleFunc("POST /api/v3/ui/sessions/{session_id}/handoffs", routes.handleUIRequestHandoff)
	mux.HandleFunc("GET /api/v3/ui/handoffs", routes.handleListUIHandoffs)
	mux.HandleFunc("GET /api/v3/ui/sessions/handoffs", routes.handleListUIHandoffs)
	mux.HandleFunc("POST /api/v3/ui/handoffs/{handoff_id}/seen", routes.handleMarkHandoffSeen)
}
