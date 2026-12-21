package main

import (
	"odea/server/internal/app"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/ports"
)

func wireEphemeralStores(ephemeral ports.EphemeralStore, authSvc *authapp.Service, messagingSvc *app.MessagingService, orchestrationSvc *app.OrchestrationService, uiSvc *app.UIService) {
	authSvc.SetEphemeralStore(ephemeral)
	messagingSvc.SetEphemeralStore(ephemeral)
	orchestrationSvc.SetEphemeralStore(ephemeral)
	uiSvc.SetEphemeralStore(ephemeral)
}
