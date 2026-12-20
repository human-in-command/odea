package main

import (
	"odea/server/internal/app"
	"odea/server/internal/ports"
)

func wireEphemeralStores(ephemeral ports.EphemeralStore, authSvc *app.AuthService, messagingSvc *app.MessagingService, orchestrationSvc *app.OrchestrationService, uiSvc *app.UIService) {
	authSvc.SetEphemeralStore(ephemeral)
	messagingSvc.SetEphemeralStore(ephemeral)
	orchestrationSvc.SetEphemeralStore(ephemeral)
	uiSvc.SetEphemeralStore(ephemeral)
}
