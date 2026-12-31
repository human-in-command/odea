package main

import (
	"odea/server/internal/adapters/httpapi"
	authapp "odea/server/internal/app/auth"
	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	messagingapp "odea/server/internal/app/messaging"
	runtimeapp "odea/server/internal/app/runtime"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/ports"
)

func wireEphemeralStores(ephemeral httpapi.EphemeralStore, authSvc *authapp.Service, messagingSvc *messagingapp.Service, launchSvc *launchapp.Service, toolAccountsSvc *toolaccountsapp.Service, handoffSvc *handoffapp.Service, runtimeSvc *runtimeapp.Service, uiSvc *uiapp.Service) {
	authSvc.SetEphemeralStore(ephemeral)
	messagingSvc.SetEphemeralStore(ephemeral)
	launchSvc.SetEphemeralStore(ephemeral)
	toolAccountsSvc.SetEphemeralStore(ephemeral)
	handoffSvc.SetEphemeralStore(ephemeral)
	runtimeSvc.SetEphemeralStore(ephemeral)
	if locks, ok := ephemeral.(ports.LockStore); ok {
		handoffSvc.SetLockStore(locks)
	}
	uiSvc.SetEphemeralStore(ephemeral)
}
