package postgres_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

func TestJournalHoldsOneEntryPerAdministrationAction(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	auth, ui, machines := postgres.NewAuthRepo(pool), postgres.NewUIRepo(pool), postgres.NewMachineRepo(pool)
	now := time.Now().UTC()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, err := auth.CreateUser(ctx, domain.User{Login: "journal-owner", DisplayName: "Owner", Email: "journal-owner@example.test"})
	must(err)
	other, err := auth.CreateUser(ctx, domain.User{Login: "journal-member", DisplayName: "Member", Email: "journal-member@example.test"})
	must(err)

	org, err := ui.CreateOrganizationTx(ctx, uiports.CreateOrganizationTxParams{
		ActorUserID: owner.ID, Name: "Acme", DefaultTeamName: domain.DefaultTeamName, Now: now,
	})
	must(err)
	must(auth.CreateMembership(ctx, org.OrgID, owner.ID, "owner"))
	must(ui.RenameOrganizationTx(ctx, uiports.RenameOrganizationTxParams{
		ActorUserID: owner.ID, OrgID: org.OrgID, OldName: "Acme", NewName: "Acme Labs", Now: now,
	}))
	must(auth.CreateMembership(ctx, org.OrgID, other.ID, "member"))
	teamID, err := ui.CreateTeamTx(ctx, uiports.CreateTeamTxParams{ActorUserID: owner.ID, OrgID: org.OrgID, Name: "Core", Now: now})
	must(err)
	must(ui.AddTeamMemberTx(ctx, owner.ID, teamID, other.ID, other.Login, now))
	_, err = ui.RemoveTeamMemberTx(ctx, uiports.RemoveTeamMemberTxParams{
		ActorUserID: owner.ID, TeamID: teamID, TargetUserID: other.ID, TargetLogin: other.Login, Now: now,
	})
	must(err)
	invitationID, err := ui.CreateInvitationTx(ctx, uiports.CreateInvitationTxParams{
		ActorUserID: owner.ID, OrgID: org.OrgID, Role: "member", CodeHash: strings.Repeat("d", 64),
		Now: now, ExpiresAt: now.Add(time.Hour),
	})
	must(err)
	must(ui.RevokeInvitationTx(ctx, org.OrgID, invitationID, owner.ID, now, func(uiports.RevokeInvitationRow) error { return nil }))
	_, err = ui.DeleteTeamTx(ctx, teamID, org.OrgID, owner.ID, "Core", now)
	must(err)

	machine, err := machines.CreateMachine(ctx, domain.Machine{OwnerUserID: owner.ID, Name: "journal-box", Kind: "machine"})
	must(err)
	_, err = machines.CreateMachineToken(ctx, domain.MachineToken{MachineID: machine.ID, TokenHash: "journal-token", IssuedAt: now})
	must(err)
	_, err = ui.WithdrawMachine(ctx, machine.ID, owner.ID, now, "test", "done")
	must(err)

	everything, err := domain.PlanJournalSelection(domain.JournalReader{PlatformAdmin: true}, "")
	must(err)
	entries, err := auth.ListJournalActions(ctx, everything, domain.JournalMaxLimit)
	must(err)
	want := []domain.JournalKind{
		domain.JournalKindOrganizationCreated, domain.JournalKindOrganizationRenamed, domain.JournalKindTeamCreated, domain.JournalKindMemberAdded,
		domain.JournalKindMemberRemoved, domain.JournalKindInvitationCreated, domain.JournalKindInvitationRevoked,
		domain.JournalKindTeamRemoved, domain.JournalKindMachineLinked, domain.JournalKindMachineRemoved,
	}
	for _, kind := range want {
		count := 0
		for _, entry := range entries {
			if entry.Kind == kind {
				count++
				if entry.ActorLogin != owner.Login {
					t.Errorf("%s actor = %q, want %q", kind, entry.ActorLogin, owner.Login)
				}
			}
		}
		if count != 1 {
			t.Errorf("%s entries = %d, want 1", kind, count)
		}
	}

	owned, err := auth.ListOwnedOrganizationIDs(ctx, owner.ID)
	must(err)
	if !slices.Equal(owned, []int64{org.OrgID}) {
		t.Fatalf("owned organizations = %v, want %d", owned, org.OrgID)
	}
	scoped, err := domain.PlanJournalSelection(domain.JournalReader{OwnedOrganizationIDs: owned}, "")
	must(err)
	ofOrganization, err := auth.ListJournalActions(ctx, scoped, domain.JournalMaxLimit)
	must(err)
	for _, entry := range ofOrganization {
		if entry.Kind == domain.JournalKindMachineLinked || entry.Kind == domain.JournalKindMachineRemoved || entry.Organization != "Acme Labs" {
			t.Errorf("an owner must not read %+v", entry)
		}
	}
	if len(ofOrganization) != len(want)-2 {
		t.Errorf("owner reads %d entries, want %d", len(ofOrganization), len(want)-2)
	}

	theirs, err := machines.CreateMachine(ctx, domain.Machine{OwnerUserID: other.ID, Name: "their-box", Kind: "machine"})
	must(err)
	_, err = ui.WithdrawMachine(ctx, theirs.ID, owner.ID, now, "test", "done")
	must(err)
	removals, err := domain.PlanJournalSelection(domain.JournalReader{PlatformAdmin: true}, domain.JournalKindMachineRemoved)
	must(err)
	removed, err := auth.ListJournalActions(ctx, removals, domain.JournalMaxLimit)
	must(err)
	if len(removed) != 2 || removed[0].Subject != "their-box" || removed[0].ActorLogin != owner.Login {
		t.Errorf("the journal must name who removed the machine of another account: %+v", removed)
	}
}
