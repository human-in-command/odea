package main

import (
	"odea/server/internal/adapters/httpapi"
	authapp "odea/server/internal/app/auth"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	uiapp "odea/server/internal/app/ui"
)

func wireEphemeralStores(ephemeral httpapi.EphemeralStore, authSvc *authapp.Service, messagingSvc *messagingapp.Service, orchestrationSvc *orchestrationapp.Service, uiSvc *uiapp.Service) {
	authSvc.SetEphemeralStore(ephemeral)
	messagingSvc.SetEphemeralStore(ephemeral)
	orchestrationSvc.SetEphemeralStore(ephemeral)
	uiSvc.SetEphemeralStore(ephemeral)
}
