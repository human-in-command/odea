package main

import (
	"odea/server/internal/adapters/httpapi"
	authapp "odea/server/internal/app/auth"
	messagingapp "odea/server/internal/app/messaging"
	orchestrationapp "odea/server/internal/app/orchestration"
	runtimeapp "odea/server/internal/app/runtime"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/ports"
)

func wireEphemeralStores(ephemeral httpapi.EphemeralStore, authSvc *authapp.Service, messagingSvc *messagingapp.Service, orchestrationSvc *orchestrationapp.Service, runtimeSvc *runtimeapp.Service, uiSvc *uiapp.Service) {
	authSvc.SetEphemeralStore(ephemeral)
	messagingSvc.SetEphemeralStore(ephemeral)
	orchestrationSvc.SetEphemeralStore(ephemeral)
	runtimeSvc.SetEphemeralStore(ephemeral)
	if locks, ok := ephemeral.(ports.LockStore); ok {
		orchestrationSvc.SetLockStore(locks)
	}
	uiSvc.SetEphemeralStore(ephemeral)
}
