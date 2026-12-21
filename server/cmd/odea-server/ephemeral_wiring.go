package main

import (
	"odea/server/internal/app"
	authapp "odea/server/internal/app/auth"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/ports"
)

func wireEphemeralStores(ephemeral ports.EphemeralStore, authSvc *authapp.Service, messagingSvc *messagingapp.Service, orchestrationSvc *app.OrchestrationService, uiSvc *app.UIService) {
	authSvc.SetEphemeralStore(ephemeral)
	messagingSvc.SetEphemeralStore(ephemeral)
	orchestrationSvc.SetEphemeralStore(ephemeral)
	uiSvc.SetEphemeralStore(ephemeral)
}
