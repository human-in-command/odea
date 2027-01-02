package postgres_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestCrewAndIndividualWakeupPauseMissedAndSelfWakeupPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crewID := bench.install(ledPlan(true), nil)
	lead, dev := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crewID, "lead", lead)
	bench.hold(crewID, "desk", dev)
	pgExec(t, ctx, bench.pool, `UPDATE crews SET mode = $2 WHERE id = $1`, crewID, string(domain.CrewBlocks))

	sharedThread := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4), ($1, $2, $5, 'member', $4)`,
		sharedThread, bench.claude, lead, bench.now, dev)
	selfThread := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		selfThread, bench.claude, dev, bench.now)

	msgs := bench.messages()
	worker := postgres.NewWorkerRepo(bench.pool).WithContentEncryption(domain.ContentEncryptionOn, bench.ring)
	due := bench.now.Add(10 * time.Minute)
	interval := 600
	ends := bench.now.Add(2 * time.Hour)

	singleWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: sharedThread, Body: "Single check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create single wakeup: %v", err)
	}
	recWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: sharedThread, Body: "Recurring check", FirstFireAt: due, IntervalSeconds: &interval, EndsAt: &ends, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create recurring wakeup: %v", err)
	}
	selfWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: selfThread, Body: "My own reminder", FirstFireAt: due, EndsAt: &due, NextFireAt: &due,
		SetByAgent: bench.claude, SetBySession: &dev, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create self wakeup: %v", err)
	}
	unclaimedSelfDue := due.Add(2 * time.Minute)
	unclaimedSelfWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: selfThread, Body: "Unclaimed self reminder", FirstFireAt: unclaimedSelfDue, EndsAt: &unclaimedSelfDue, NextFireAt: &unclaimedSelfDue,
		SetByAgent: bench.claude, SetBySession: &dev, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create unclaimed self wakeup: %v", err)
	}

	pauseAt := bench.now.Add(time.Minute)
	if err := bench.crews.SetCrewManualPause(ctx, crewID, &pauseAt, "lead"); err != nil {
		t.Fatalf("pause crew: %v", err)
	}

	afterDue := due.Add(15 * time.Minute)
	claimed, err := worker.ClaimDueWakeups(ctx, due.Add(time.Minute), 10)
	if err != nil {
		t.Fatalf("ClaimDueWakeups while paused: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ID != selfWk.ID {
		t.Fatalf("claimed while crew paused = %+v, want only self wakeup %d", claimed, selfWk.ID)
	}

	if err := bench.crews.SetCrewManualPause(ctx, crewID, nil, ""); err != nil {
		t.Fatalf("resume crew: %v", err)
	}
	notices, err := bench.crews.ResumeCrewOverdueWakeups(ctx, crewID, afterDue, time.UTC)
	if err != nil {
		t.Fatalf("ResumeCrewOverdueWakeups: %v", err)
	}
	if len(notices) != 1 || notices[0].WakeupID != singleWk.ID || !notices[0].DueAt.Equal(due) {
		t.Fatalf("missed notices = %+v, want single wakeup %d due %v", notices, singleWk.ID, due)
	}
	selfAfterResume, err := msgs.ListWakeups(ctx, selfThread, true)
	if err != nil {
		t.Fatalf("ListWakeups selfThread: %v", err)
	}
	foundUnclaimedSelf := false
	for _, item := range selfAfterResume {
		if item.ID == unclaimedSelfWk.ID {
			foundUnclaimedSelf = true
			if item.State != string(domain.WakeupStateActive) || item.EndReason != "" {
				t.Fatalf("overdue self-wakeup must not be touched by crew resume: %+v", item)
			}
		}
	}
	if !foundUnclaimedSelf {
		t.Fatalf("unclaimed self-wakeup %d missing after crew resume", unclaimedSelfWk.ID)
	}
	noticesAgain, err := bench.crews.ResumeCrewOverdueWakeups(ctx, crewID, afterDue.Add(time.Minute), time.UTC)
	if err != nil || len(noticesAgain) != 0 {
		t.Fatalf("second ResumeCrewOverdueWakeups = (%+v, %v), want empty", noticesAgain, err)
	}

	listed, err := msgs.ListWakeups(ctx, sharedThread, true)
	if err != nil || len(listed) != 2 {
		t.Fatalf("ListWakeups = (%+v, %v)", listed, err)
	}
	if listed[0].ID != singleWk.ID || listed[0].State != string(domain.WakeupStateStopped) || listed[0].EndReason != domain.WakeupEndReasonMissedDuringPause ||
		listed[0].MissedDueAt == nil || !listed[0].MissedDueAt.Equal(due) {
		t.Fatalf("single wakeup after resume = %+v", listed[0])
	}
	if listed[1].ID != recWk.ID || listed[1].State != string(domain.WakeupStateActive) || listed[1].NextFireAt == nil || !listed[1].NextFireAt.After(afterDue) {
		t.Fatalf("recurring wakeup after resume = %+v", listed[1])
	}

	missedLines := bench.id(`SELECT count(*) FROM messages WHERE thread_id = $1 AND event = 'wake' AND event_data->>'reason' = $2`,
		sharedThread, domain.WakeupEndReasonMissedDuringPause)
	if missedLines != 1 {
		t.Fatalf("missed wakeup system lines = %d, want 1", missedLines)
	}

	indivDue := afterDue.Add(10 * time.Minute)
	indivWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: sharedThread, Body: "Individual check", FirstFireAt: indivDue, EndsAt: &indivDue, NextFireAt: &indivDue, SetAt: afterDue,
	})
	if err != nil {
		t.Fatalf("create individual wakeup: %v", err)
	}
	pausedWk, err := msgs.PauseWakeup(ctx, sharedThread, indivWk.Number, "lead", afterDue.Add(time.Minute))
	if err != nil || !pausedWk.IsPaused() {
		t.Fatalf("PauseWakeup = (%+v, %v)", pausedWk, err)
	}
	claimedIndiv, err := worker.ClaimDueWakeups(ctx, indivDue.Add(5*time.Minute), 10)
	if err != nil {
		t.Fatalf("claim beside a paused wakeup: %v", err)
	}
	for _, c := range claimedIndiv {
		if c.ID == indivWk.ID {
			t.Fatalf("individually paused wakeup %d must not be claimed", indivWk.ID)
		}
	}
	resumedWk, indivNotice, err := msgs.ResumeWakeup(ctx, sharedThread, indivWk.Number, indivDue.Add(5*time.Minute), time.UTC)
	if err != nil || indivNotice == nil || indivNotice.WakeupID != indivWk.ID || resumedWk.EndReason != domain.WakeupEndReasonMissedDuringPause {
		t.Fatalf("ResumeWakeup = (%+v, %+v, %v)", resumedWk, indivNotice, err)
	}

	// Idempotent ResumeWakeup on an ALREADY ACTIVE overdue wakeup must never stop or miss-report it.
	activeOverdueDue := afterDue.Add(15 * time.Minute)
	activeWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: sharedThread, Body: "Active overdue", FirstFireAt: activeOverdueDue, EndsAt: &activeOverdueDue, NextFireAt: &activeOverdueDue, SetAt: afterDue,
	})
	if err != nil {
		t.Fatalf("create active overdue wakeup: %v", err)
	}
	untouchedWk, nilNotice, err := msgs.ResumeWakeup(ctx, sharedThread, activeWk.Number, activeOverdueDue.Add(5*time.Minute), time.UTC)
	if err != nil || nilNotice != nil || untouchedWk.State != string(domain.WakeupStateActive) || untouchedWk.EndReason != "" {
		t.Fatalf("idempotent ResumeWakeup on active wakeup = (%+v, %+v, %v), want untouched active", untouchedWk, nilNotice, err)
	}

	// Agent pause can be taken over by owner pause (clearing paused_by_seat), whereas agent pause must not overwrite owner pause.
	agentPaused, err := msgs.PauseWakeup(ctx, sharedThread, activeWk.Number, "lead", activeOverdueDue)
	if err != nil || !agentPaused.IsPaused() || agentPaused.PausedBySeat != "lead" {
		t.Fatalf("agent PauseWakeup = (%+v, %v)", agentPaused, err)
	}
	ownerPaused, err := msgs.PauseWakeup(ctx, sharedThread, activeWk.Number, "", activeOverdueDue.Add(30*time.Second))
	if err != nil || !ownerPaused.IsPaused() || ownerPaused.PausedBySeat != "" {
		t.Fatalf("owner takeover PauseWakeup = (%+v, %v)", ownerPaused, err)
	}
	afterAgentPause, err := msgs.PauseWakeup(ctx, sharedThread, activeWk.Number, "lead", activeOverdueDue.Add(time.Minute))
	if err != nil || afterAgentPause.PausedBySeat != "" {
		t.Fatalf("agent PauseWakeup overwrote owner pause: %+v, %v", afterAgentPause, err)
	}
}

func TestMessagingServiceWakeupPauseEndToEndPG(t *testing.T) {
	ctx, bench := newStructureBench(t, pgRing(t, "v1", "a1", ""))
	crewID := bench.install(ledPlan(true), nil)
	lead, dev := bench.declare("aaaaa"), bench.declare("bbbbb")
	bench.hold(crewID, "lead", lead)
	bench.hold(crewID, "desk", dev)

	devThread := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		devThread, bench.claude, dev, bench.now)
	sharedThread := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4), ($1, $2, $5, 'member', $4)`,
		sharedThread, bench.claude, lead, bench.now, dev)
	leadThread := bench.personal()
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		leadThread, bench.claude, lead, bench.now)

	msgs := bench.messages()
	svc := bench.messaging()
	svc.SetWakeupPauses(msgs)
	due := bench.now.Add(2 * time.Hour)

	devWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: devThread, Body: "Subordinate check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create dev wakeup: %v", err)
	}
	sharedWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: sharedThread, Body: "Shared check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create shared wakeup: %v", err)
	}
	leadWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: leadThread, Body: "Lead own check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create lead wakeup: %v", err)
	}

	leadActor := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, AgentID: bench.claude, SessionID: lead}
	devActor := domain.Actor{Kind: domain.ActorSession, UserID: bench.user, AgentID: bench.claude, SessionID: dev}

	if paused, err := svc.PauseWakeup(ctx, leadActor, devThread, devWk.Number); err != nil || !paused.IsPaused() {
		t.Fatalf("superior outside thread PauseWakeup = (%+v, %v)", paused, err)
	}
	if resumed, err := svc.ResumeWakeup(ctx, leadActor, devThread, devWk.Number); err != nil || resumed.Wakeup.IsPaused() {
		t.Fatalf("superior outside thread ResumeWakeup = (%+v, %v)", resumed, err)
	}

	if paused, err := svc.PauseWakeup(ctx, leadActor, sharedThread, sharedWk.Number); err != nil || !paused.IsPaused() {
		t.Fatalf("superior inside shared thread PauseWakeup = (%+v, %v)", paused, err)
	}
	if resumed, err := svc.ResumeWakeup(ctx, leadActor, sharedThread, sharedWk.Number); err != nil || resumed.Wakeup.IsPaused() {
		t.Fatalf("superior inside shared thread ResumeWakeup = (%+v, %v)", resumed, err)
	}

	if _, err := svc.PauseWakeup(ctx, devActor, devThread, devWk.Number); err == nil {
		t.Fatal("seat alone in its own thread must not pause its own wakeup")
	}
	if _, err := svc.PauseWakeup(ctx, leadActor, leadThread, leadWk.Number); err == nil {
		t.Fatal("top seat alone in its own thread must not pause its own wakeup")
	}

	orgID := bench.id(`INSERT INTO organizations (name) VALUES ('Team Org') RETURNING id`)
	teamID := bench.id(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Ops') RETURNING id`, orgID)
	pgExec(t, ctx, bench.pool, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2), ($1, $3)`, teamID, bench.user, bench.stranger)
	outsider := bench.id(`INSERT INTO users (login, display_name, email) VALUES ('carol', 'Carol', 'carol@example.test') RETURNING id`)

	unstructuredTeamThread := bench.id(`INSERT INTO threads (subject, created_by, created_at, last_activity_at, scope, team_id)
		VALUES ('Ops sync', $1, $2, $2, 'team', $3) RETURNING id`, bench.claude, bench.now, teamID)
	teamWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: unstructuredTeamThread, Body: "Ops check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create team wakeup: %v", err)
	}

	memberOp := domain.Actor{Kind: domain.ActorOperator, UserID: bench.stranger}
	foreignOp := domain.Actor{Kind: domain.ActorOperator, UserID: outsider}
	if paused, err := svc.PauseWakeup(ctx, memberOp, unstructuredTeamThread, teamWk.Number); err != nil || !paused.IsPaused() {
		t.Fatalf("team member operator on unstructured team thread PauseWakeup = (%+v, %v)", paused, err)
	}
	if resumed, err := svc.ResumeWakeup(ctx, memberOp, unstructuredTeamThread, teamWk.Number); err != nil || resumed.Wakeup.IsPaused() {
		t.Fatalf("team member operator on unstructured team thread ResumeWakeup = (%+v, %v)", resumed, err)
	}
	if _, err := svc.PauseWakeup(ctx, foreignOp, unstructuredTeamThread, teamWk.Number); err == nil {
		t.Fatal("foreign operator on team thread must be refused with 404")
	} else {
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Status != http.StatusNotFound {
			t.Fatalf("foreign operator err = %v, want 404", err)
		}
	}

	structuredTeamThread := bench.id(`INSERT INTO threads (subject, created_by, created_at, last_activity_at, scope, team_id)
		VALUES ('Crew ops', $1, $2, $2, 'team', $3) RETURNING id`, bench.claude, bench.now, teamID)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		structuredTeamThread, bench.claude, dev, bench.now)
	structuredWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: structuredTeamThread, Body: "Crew ops check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create structured team wakeup: %v", err)
	}
	if _, err := svc.PauseWakeup(ctx, memberOp, structuredTeamThread, structuredWk.Number); err == nil {
		t.Fatal("non-owner team operator must be refused on another owner's crew team thread")
	} else {
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || refusal.Status != http.StatusForbidden ||
			strings.Contains(strings.ToLower(refusal.Why+refusal.WhatToDo), "seat") ||
			strings.Contains(strings.ToLower(refusal.Why+refusal.WhatToDo), "crew") {
			t.Fatalf("non-owner team operator err = %v, want neutral 403", err)
		}
	}

	strangerMachine := bench.id(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('peer-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, bench.stranger, bench.now)
	strangerAgent := bench.id(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'peer-claude', 'claude-code', 'web', $2, $2) RETURNING id`, strangerMachine, bench.now)
	unadmittedSess := bench.session(strangerAgent, "", nil)
	liaisonSess := bench.session(strangerAgent, "", nil)
	pgExec(t, ctx, bench.pool, `INSERT INTO availabilities (agent_id, team_id, direction, granted_by, granted_at, liaison_session_id) VALUES ($1, $2, 'both', $3, $4, $5)`,
		strangerAgent, teamID, bench.stranger, bench.now, liaisonSess)

	unadmittedActor := domain.Actor{Kind: domain.ActorSession, UserID: bench.stranger, AgentID: strangerAgent, SessionID: unadmittedSess}
	liaisonActor := domain.Actor{Kind: domain.ActorSession, UserID: bench.stranger, AgentID: strangerAgent, SessionID: liaisonSess}
	assertWakeupNotFound := func(label string, actor domain.Actor, threadID int64, wakeupNum int) {
		t.Helper()
		for _, action := range []struct {
			name string
			run  func() error
		}{
			{"pause", func() error { _, err := svc.PauseWakeup(ctx, actor, threadID, wakeupNum); return err }},
			{"resume", func() error { _, err := svc.ResumeWakeup(ctx, actor, threadID, wakeupNum); return err }},
		} {
			gotErr := action.run()
			var refusal *domain.Refusal
			if !errors.As(gotErr, &refusal) || refusal.Status != http.StatusNotFound {
				t.Fatalf("%s (%s) err = %v, want 404", label, action.name, gotErr)
			}
		}
	}

	assertWakeupNotFound("unadmitted session outside crew on open team thread", unadmittedActor, structuredTeamThread, structuredWk.Number)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET state = 'archived', archived_at = $2 WHERE id = $1`, structuredTeamThread, bench.now)
	assertWakeupNotFound("unadmitted session outside crew on archived team thread", unadmittedActor, structuredTeamThread, structuredWk.Number)

	privateTeamThread := bench.id(`INSERT INTO threads (subject, created_by, created_at, last_activity_at, scope, team_id, team_visibility)
		VALUES ('Private ops', $1, $2, $2, 'team', $3, 'participants') RETURNING id`, bench.claude, bench.now, teamID)
	pgExec(t, ctx, bench.pool, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, $3, 'member', $4)`,
		privateTeamThread, bench.claude, dev, bench.now)
	privateWk, err := msgs.CreateWakeup(ctx, domain.Wakeup{
		ThreadID: privateTeamThread, Body: "Private ops check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: bench.now,
	})
	if err != nil {
		t.Fatalf("create private team wakeup: %v", err)
	}
	assertWakeupNotFound("non-participant liaison on open participants-only team thread", liaisonActor, privateTeamThread, privateWk.Number)
	pgExec(t, ctx, bench.pool, `UPDATE threads SET state = 'archived', archived_at = $2 WHERE id = $1`, privateTeamThread, bench.now)
	assertWakeupNotFound("non-participant liaison on archived participants-only team thread", liaisonActor, privateTeamThread, privateWk.Number)
}
