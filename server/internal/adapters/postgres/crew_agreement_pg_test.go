package postgres_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

func (bench *observingBench) keep(crew, thread, asker int64, approver domain.CrewMember) domain.CrewAgreement {
	bench.t.Helper()
	working, err := bench.crews.GetCrew(bench.ctx, bench.user, crew)
	if err != nil {
		bench.t.Fatalf("read crew %d: %v", crew, err)
	}
	agreement := domain.CrewAgreement{
		NeededAgreement: domain.NeededAgreement{
			OwnerUserID: bench.user, CrewID: crew, StructureID: working.StructureID, Version: working.Version,
			Gesture: domain.StructureGestureEnterThread, Ground: domain.StructureGround{Thread: domain.PlanThreadConstraintParticipants}, Thread: thread,
			Asker: domain.CrewMember{Party: domain.PlanPartySeat, Seat: "desk"}, Approver: approver, Why: "The plan does not foresee it.",
		},
		AskerSession: asker, Request: `{"call":"invite_participant","input":{}}`, State: domain.CrewAgreementPending, CreatedAt: bench.now,
	}
	if agreement.ID, err = bench.crews.KeepAgreement(bench.ctx, agreement); err != nil {
		bench.t.Fatalf("keep an agreement: %v", err)
	}
	return agreement
}

func (bench *observingBench) agree(agreement domain.CrewAgreement, session, person int64) {
	bench.t.Helper()
	agreement.State, agreement.AnsweredAt = domain.CrewAgreementAccepted, bench.now
	agreement.AnsweredBySession, agreement.AnsweredByUser = session, person
	if err := bench.crews.SettleAgreement(bench.ctx, agreement); err != nil {
		bench.t.Fatalf("settle agreement %d: %v", agreement.ID, err)
	}
}

func TestAnAgreementIsKeptSealedAndSettledPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	thread := bench.thread("One task", desk, desk)
	toLead := bench.keep(crew, thread, desk, domain.CrewMember{Party: domain.PlanPartySeat, Seat: "lead"})
	toOwner := bench.keep(crew, thread, desk, domain.CrewMember{Party: domain.PlanPartyOwner})

	var request, why string
	if err := bench.pool.QueryRow(ctx, `SELECT request, why FROM crew_agreements WHERE id = $1`, toLead.ID).Scan(&request, &why); err != nil {
		t.Fatalf("read the stored texts: %v", err)
	}
	if strings.Contains(request, "invite") || strings.Contains(why, "foresee") {
		t.Errorf("the stored texts are readable: %q, %q", request, why)
	}
	numbers := func(agreements []domain.CrewAgreement, err error) []int64 {
		t.Helper()
		if err != nil {
			t.Fatalf("list the agreements: %v", err)
		}
		found := []int64{}
		for _, agreement := range agreements {
			found = append(found, agreement.ID)
		}
		return found
	}
	if got := numbers(bench.crews.ListPendingAgreements(ctx, crew)); !slices.Equal(got, []int64{toLead.ID, toOwner.ID}) {
		t.Errorf("the crew waits for %v", got)
	}
	if got := numbers(bench.crews.ListPendingOwnerAgreements(ctx, bench.user)); !slices.Equal(got, []int64{toLead.ID, toOwner.ID}) {
		t.Errorf("in the crews of the owner, %v wait", got)
	}
	if got := numbers(bench.crews.ListPendingOwnerAgreements(ctx, bench.stranger)); len(got) != 0 {
		t.Errorf("another account is shown %v", got)
	}

	toLead.State, toLead.AnswerReason, toLead.AnsweredBySession, toLead.AnsweredAt = domain.CrewAgreementRefused, "Still in use.", lead, bench.now
	if err := bench.crews.SettleAgreement(ctx, toLead); err != nil {
		t.Fatalf("refuse: %v", err)
	}
	kept, err := bench.crews.FindAgreement(ctx, toLead.ID)
	if err != nil || kept.State != domain.CrewAgreementRefused || kept.AnswerReason != "Still in use." || kept.AnsweredBySession != lead ||
		kept.Request != toLead.Request || kept.Why != toLead.Why || kept.Approver != toLead.Approver || kept.Asker.Seat != "desk" || kept.Thread != thread {
		t.Errorf("kept = %+v, err = %v", kept, err)
	}
	if got := numbers(bench.crews.ListPendingAgreements(ctx, crew)); !slices.Equal(got, []int64{toOwner.ID}) {
		t.Errorf("after the answer, the crew waits for %v", got)
	}

	relief := bench.declare("ccccc")
	bench.handOver(desk, relief)
	actor, isPresent, err := bench.crews.ReadRelayActor(ctx, desk)
	if err != nil || !isPresent || actor.SessionID != relief || actor.UserID != bench.user {
		t.Errorf("after a handoff, the one who asked is %+v, %v, %v", actor, isPresent, err)
	}
}

func TestAnInvitationKeepsTheAgreementItWasMadeOnPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	thread := bench.thread("One task", desk, desk)
	invite := func(agreementID int64) (int64, bool) {
		t.Helper()
		invitation, err := bench.messages().CreateOfflineInvitation(ctx, messagingports.OfflineInvitationInput{
			ThreadID: thread, AgentID: bench.gemini, InvitedBy: &bench.claude, InvitedByKind: "agent", InvitedByLabel: "web-claude@laptop",
			CreatedAt: bench.now, ExpiresAt: bench.now.Add(time.Hour), AgreementID: agreementID,
		})
		if err != nil {
			t.Fatalf("invite: %v", err)
		}
		return invitation.ID, invitation.IsCreated
	}
	waiting := func() domain.WaitingInvitation {
		t.Helper()
		found, err := bench.sessionRepo().ListWaitingInvitations(ctx, bench.gemini, bench.now)
		if err != nil || len(found) != 1 {
			t.Fatalf("%d invitations wait, want one: %v", len(found), err)
		}
		return found[0]
	}
	hold := func(want bool) {
		t.Helper()
		if isFirst, err := bench.sessionRepo().HoldInvitation(ctx, waiting().ID, bench.now); err != nil || isFirst != want {
			t.Errorf("held for the first time: %v, %v, want %v", isFirst, err, want)
		}
	}

	invitation, _ := invite(0)
	line := bench.say(thread, "invited")
	pgExec(t, ctx, bench.pool, `UPDATE messages SET caused_by_session = $2 WHERE id = $1`, line, desk)
	if err := bench.messages().SetOfflineInvitationMessage(ctx, invitation, line); err != nil {
		t.Fatalf("link the invitation: %v", err)
	}
	if got := waiting(); got.ID != invitation || got.ThreadID != thread || got.InvitedBy != bench.claude || got.InviterSession != desk || len(got.Given) != 0 {
		t.Errorf("without an agreement, waiting = %+v", got)
	}
	hold(true)
	hold(false)

	bySeatAbove := domain.GivenAgreement{CrewID: crew, By: domain.CrewMember{Party: domain.PlanPartySeat, Seat: "lead"}}
	bySeat := bench.keep(crew, thread, desk, bySeatAbove.By)
	bench.agree(bySeat, lead, 0)
	if again, created := invite(bySeat.ID); again != invitation || created {
		t.Errorf("inviting again gives invitation %d, created %v", again, created)
	}
	if got := waiting().Given; !slices.Equal(got, []domain.GivenAgreement{bySeatAbove}) {
		t.Errorf("agreed by the seat above, given = %+v", got)
	}
	hold(true)

	if got, err := bench.crews.ListPendingAgreements(ctx, crew); err != nil || len(got) != 0 {
		t.Errorf("once given, %d agreements wait, %v", len(got), err)
	}
	answeredByOwner := bench.keep(crew, thread, desk, bySeatAbove.By)
	pgExec(t, ctx, bench.pool, `UPDATE crew_agreements SET follows_id = $2 WHERE id = $1`, answeredByOwner.ID, bySeat.ID)
	if got, err := bench.crews.ListPendingAgreements(ctx, crew); err != nil || len(got) != 2 || got[1].Follows != bySeat.ID {
		t.Errorf("an agreement that waits for another crew gives %+v, %v", got, err)
	}
	bench.agree(answeredByOwner, 0, bench.user)
	invite(answeredByOwner.ID)
	invite(0)
	if got := waiting().Given; !slices.Equal(got, []domain.GivenAgreement{bySeatAbove, {CrewID: crew, By: domain.CrewMember{Party: domain.PlanPartyOwner}}}) {
		t.Errorf("agreed by the owner, given = %+v", got)
	}

	if err := bench.sessionRepo().TellInviter(ctx, desk, "kept out", bench.now); err != nil {
		t.Fatalf("tell the one who invited: %v", err)
	}
	bench.told(desk, 1)
}

func TestAnOriginSaysWhoAskedAndWhoAcceptedPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	lead, desk := bench.declare("aaaaa"), bench.declare("bbbbb")
	crew := bench.team()
	bench.hold(crew, lead, "lead")
	bench.hold(crew, desk, "desk")
	thread := bench.thread("One task", desk, desk)
	byLead := bench.keep(crew, thread, desk, domain.CrewMember{Party: domain.PlanPartySeat, Seat: "lead"})
	byOwner := bench.keep(crew, thread, desk, domain.CrewMember{Party: domain.PlanPartyOwner})
	refused := bench.keep(crew, thread, desk, domain.CrewMember{Party: domain.PlanPartyOwner})
	byLead.AnsweredBySession, byOwner.AnsweredByUser, refused.AnsweredByUser = lead, bench.user, bench.user
	for _, agreement := range []domain.CrewAgreement{byLead, byOwner, refused} {
		agreement.State, agreement.AnsweredAt, agreement.Made.ThreadID = domain.CrewAgreementMade, bench.now, thread
		if agreement.ID == refused.ID {
			agreement.State, agreement.Made.ThreadID = domain.CrewAgreementRefused, 0
		}
		if err := bench.crews.SettleAgreement(ctx, agreement); err != nil {
			t.Fatalf("settle agreement %d: %v", agreement.ID, err)
		}
	}
	shown, err := postgres.NewMessagingRepo(bench.pool).ListOriginAgreements(ctx, thread, desk)
	if err != nil || len(shown) != 2 {
		t.Fatalf("the thread shows %+v, %v, want its two agreements", shown, err)
	}
	if first := shown[0]; !strings.HasSuffix(first.AskedBy, "#bbbbb") || first.AskerSeat != "desk" ||
		!strings.HasSuffix(first.AcceptedBy, "#aaaaa") || first.AcceptedAs != domain.PlanPartySeat || first.AcceptedSeat != "lead" || !first.Audience.HoldsSeat {
		t.Errorf("the lead accepted: %+v", first)
	}
	if second := shown[1]; second.AcceptedAs != domain.PlanPartyOwner || !strings.HasSuffix(second.AcceptedBy, "@"+domain.HumanAddressSuffix) || second.AcceptedSeat != "" {
		t.Errorf("the owner accepted: %+v", second)
	}
}

func TestReadSessionRolesByAddressPG(t *testing.T) {
	ctx, bench := newObservingBench(t)
	lead, desk, relief, bare := bench.declare("aaaaa"), bench.declare("bbbbb"), bench.declare("ccccc"), bench.declare("ddddd")
	setRole := func(sessionID int64, role string) {
		t.Helper()
		if _, err := bench.pool.Exec(ctx, `UPDATE sessions SET role = $2 WHERE id = $1`, sessionID, role); err != nil {
			t.Fatalf("set role on session %d: %v", sessionID, err)
		}
	}
	setRole(lead, "Lead")
	setRole(desk, "Desk")
	setRole(relief, "Relief Desk")
	bench.handOver(desk, relief)

	addressOf := func(sessionID int64) string {
		t.Helper()
		var addr string
		if err := bench.pool.QueryRow(ctx, `
			SELECT a.name || '@' || m.name || '#' || s.code
			FROM sessions s
			JOIN agents a ON a.id = s.agent_id
			JOIN machines m ON m.id = a.machine_id
			WHERE s.id = $1
		`, sessionID).Scan(&addr); err != nil {
			t.Fatalf("address of session %d: %v", sessionID, err)
		}
		return addr
	}
	leadAddr, deskAddr, bareAddr := addressOf(lead), addressOf(desk), addressOf(bare)

	actor, isPresent, err := bench.crews.ReadRelayActor(ctx, desk)
	if err != nil || !isPresent || actor.SessionRole != "Relief Desk" {
		t.Fatalf("ReadRelayActor(desk) = (%+v, %v, %v), want SessionRole Relief Desk", actor, isPresent, err)
	}

	roles, err := bench.crews.ReadSessionRolesByAddress(ctx, bench.user, []string{leadAddr, deskAddr, bareAddr, `seat "lead"`})
	if err != nil {
		t.Fatalf("ReadSessionRolesByAddress: %v", err)
	}
	if roles[leadAddr] != "Lead" || roles[deskAddr] != "Relief Desk" || len(roles) != 2 {
		t.Fatalf("roles = %+v, want Lead and Relief Desk only", roles)
	}
	if _, hasBare := roles[bareAddr]; hasBare {
		t.Fatalf("bare session %q should not have a role: %+v", bareAddr, roles)
	}

	strangerRoles, err := bench.crews.ReadSessionRolesByAddress(ctx, bench.stranger, []string{leadAddr, deskAddr})
	if err != nil {
		t.Fatalf("ReadSessionRolesByAddress(stranger): %v", err)
	}
	if len(strangerRoles) != 0 {
		t.Fatalf("stranger roles = %+v, want empty", strangerRoles)
	}
}
