package ui

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// LaunchOfferEntry represents a single installation offer enriched with
// subscription-shared models and its linked account provider.
type LaunchOfferEntry struct {
	Installation    domain.Installation
	Version         *string
	AccountProvider string
	AccountLabel    string
}

// LaunchOffersSnapshot aggregates inventory choices and eligible
// installation offers for an operator.
type LaunchOffersSnapshot struct {
	Choices []uiports.LaunchInventoryChoice
	Offers  []LaunchOfferEntry
	// Machines: every active machine with its connector activity, so the
	// handler can name a connected machine that offers no launch (#1039).
	Machines []uiports.LaunchMachineRow
	// HasThread: the user already has a thread, open or closed (#1039).
	HasThread bool
}

// GetLaunchOffersSnapshot loads launch choices, filters suspended accounts,
// and shares subscription models across the operator's active installations.
func (s *Service) GetLaunchOffersSnapshot(ctx context.Context, userID int64) (LaunchOffersSnapshot, error) {
	choices, err := s.stores.Launch.ListLaunchInventoryChoices(ctx, userID)
	if err != nil {
		// Best-effort: match legacy queryLaunchOffers behavior if choices fail.
		choices = nil
	}

	accounts, err := s.stores.Launch.ListSuspensionMarks(ctx, userID)
	if err != nil {
		return LaunchOffersSnapshot{}, fmt.Errorf("list suspension marks: %w", err)
	}
	suspensions := domain.ReadSuspensions(accounts)

	rows, err := s.stores.Launch.ListLaunchInstallations(ctx, userID)
	if err != nil {
		return LaunchOffersSnapshot{}, fmt.Errorf("list launch installations: %w", err)
	}

	insts := make([]domain.Installation, len(rows))
	for i, row := range rows {
		insts[i] = row.Installation
	}
	shared := domain.ShareSubscriptionModels(insts)
	offers := make([]LaunchOfferEntry, 0, len(shared))
	for i, inst := range shared {
		if len(inst.Accounts) > 0 {
			active := make([]domain.InstallationAccount, 0, len(inst.Accounts))
			for _, ia := range inst.Accounts {
				if !suspensions.Account(ia.ToolAccountID) {
					active = append(active, ia)
				}
			}
			if len(active) == 0 {
				continue
			}
			inst.Accounts = active
		} else if suspensions.Installation(inst, accounts) {
			continue
		}
		offers = append(offers, LaunchOfferEntry{
			Installation:    inst,
			Version:         rows[i].Version,
			AccountProvider: rows[i].AccountProvider,
			AccountLabel:    rows[i].AccountLabel,
		})
	}

	machines, err := s.stores.Launch.ListLaunchMachines(ctx, userID)
	if err != nil {
		return LaunchOffersSnapshot{}, fmt.Errorf("list launch machines: %w", err)
	}
	hasThread, err := s.stores.Launch.UserHasAnyThread(ctx, userID)
	if err != nil {
		return LaunchOffersSnapshot{}, fmt.Errorf("check user threads: %w", err)
	}

	return LaunchOffersSnapshot{
		Choices:   choices,
		Offers:    offers,
		Machines:  machines,
		HasThread: hasThread,
	}, nil
}
