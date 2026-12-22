package httpapi

import (
	"context"

	orchestrationhttp "odea/server/internal/adapters/httpapi/orchestration"
	"odea/server/internal/domain"
)

func (rt *Router) registerTestOrchestrationRoutes() *orchestrationhttp.Handler {
	rt.orchestrationHandler = orchestrationhttp.Register(rt.mux, orchestrationhttp.Deps{
		Clock:   rt.deps.Clock,
		Logger:  rt.deps.Logger,
		DBReady: rt.deps.DBReady,

		Orchestration: rt.deps.Orchestration,
		Reads:         rt.reads(),

		VerifyThreadLaunchAccess:       rt.verifyThreadLaunchAccess,
		RecordRepoApprovalRefusal:      rt.recordRepoApprovalRefusal,
		IsNewcomerGuideActive:          rt.isNewcomerGuideActive,
		LoadSessionSpaces:              rt.loadSessionSpaces,
		PublishSessionTeamUIEventAsync: rt.publishSessionTeamUIEventAsync,
		PublishedPublicKey:             rt.publishedPublicKey,
		ServedVersionForMachine:        rt.servedVersionForMachine,
		LaunchMachineFacts:             rt.machinesHandler.LaunchMachineFacts,
	})
	return rt.orchestrationHandler
}

var _ = func(ctx context.Context, actor domain.Actor) {}
