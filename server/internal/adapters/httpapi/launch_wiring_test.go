package httpapi

import (
	"testing"
	"time"

	launchapp "odea/server/internal/app/launch"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/ports"
)

func TestRouterReadsSharesSingleOrchestrationInstance(t *testing.T) {
	t.Parallel()

	clk := ports.NewFakeClock(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	accounts := toolaccountsapp.NewService(nil, toolaccountsapp.Stores{}, nil, nil, nil, clk)
	orchSvc := launchapp.NewService(nil, launchapp.Stores{}, accounts, nil, nil, nil, nil, clk)

	rt := &Router{
		deps: Dependencies{
			Clock:    clk,
			Launches: orchSvc,
		},
	}
	rd := rt.reads()
	if rd.ToolAccounts != accounts {
		t.Fatalf("httpx.ReadModel.ToolAccounts = %#v, want %p", rd.ToolAccounts, accounts)
	}
}
