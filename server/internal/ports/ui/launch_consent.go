package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// ConsentInstallationRow is an installation that declares it waits for the
// consent of its machine's owner, with its machine's connector activity.
type ConsentInstallationRow struct {
	Installation   domain.Installation
	LastActivityAt *time.Time
}

// ConsentActionRow is the last consent action of an installation.
type ConsentActionRow struct {
	InstallationID int64
	ActionID       int64
	State          string
	FinishedAt     *time.Time
	Result         []byte
}

// LaunchConsentRepository reads what waits for the owner's consent and records
// the consent they give.
type LaunchConsentRepository interface {
	ListConsentAwaitingInstallations(ctx context.Context, ownerUserID int64) ([]ConsentInstallationRow, error)
	ListLastConsentActions(ctx context.Context, installationIDs []int64) ([]ConsentActionRow, error)
	// CreateConsentAction is the only writer of the consent action type.
	CreateConsentAction(ctx context.Context, installationID int64, requesterHandle string, parameters []byte, now time.Time) (int64, error)
}
