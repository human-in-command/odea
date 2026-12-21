package httpapi

import (
	"testing"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/ports"
)

func TestRouterReadsSharesSingleOrchestrationInstance(t *testing.T) {
	t.Parallel()

	clk := ports.NewFakeClock(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	orchSvc := orchestrationapp.NewService(nil, orchestrationapp.Stores{}, nil, nil, nil, nil, clk)

	rt := &Router{
		deps: Dependencies{
			Clock:         clk,
			Orchestration: orchSvc,
		},
	}
	rd := rt.reads()
	if rd.Orchestration != orchSvc {
		t.Fatalf("httpx.ReadModel.Orchestration = %#v, want %p", rd.Orchestration, orchSvc)
	}
}
