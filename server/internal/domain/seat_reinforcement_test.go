package domain

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func reinforcementWork(threshold int, heldBy PlanCount, underLimit *int, sessions []CrewSession) CrewWork {
	return CrewWork{
		CrewID:      7,
		StructureID: 3,
		Version:     2,
		Mode:        CrewBlocks,
		IsValidated: true,
		Situation: CrewSituation{
			Owner: 1,
			Plan: StructurePlan{
				Seats: []Seat{
					{Key: "lead", Name: "Lead", HeldBy: PlanCount{AtMost: 1}, SessionsUnder: underLimit, Levels: SeatLevels{Highest: CognitiveLevelAdvanced}},
					{
						Key:          "desk",
						Name:         "Technical",
						Above:        "lead",
						HeldBy:       heldBy,
						ReinforceAt:  &threshold,
						Levels:       SeatLevels{Lowest: CognitiveLevelStandard, Highest: CognitiveLevelAdvanced},
						AnswerWithin: PlanDuration(time.Hour),
					},
				},
			},
			Sessions: sessions,
		},
	}
}

func deskAwaited(crewID, lineage, messageID, threadID int64, postedAt time.Time) AwaitedRequest {
	return AwaitedRequest{
		StatusID: messageID + 100,
		Request:  RequestFollowupRequest{MessageID: messageID, ThreadID: threadID, PostedAt: postedAt},
		Holder: GestureActor{
			Account: 1,
			Lineage: lineage,
			Session: lineage,
			Hold:    SeatHold{CrewID: crewID, Seat: "desk"},
		},
		Wait: SeatWait{Seat: "desk", AskedAt: postedAt},
	}
}

func TestSeatReinforcementsThresholdAndStartingSessions(t *testing.T) {
	base := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	work := reinforcementWork(3, PlanCount{AtMost: 3}, nil, []CrewSession{
		{Lineage: 10, Seat: "lead", CanAnswer: true},
		{Lineage: 20, Seat: "desk", CanAnswer: true},
	})
	requests := []AwaitedRequest{
		deskAwaited(7, 20, 101, 5, base),
		deskAwaited(7, 20, 102, 5, base.Add(time.Minute)),
		deskAwaited(7, 20, 103, 5, base.Add(2*time.Minute)),
	}
	decisions := work.SeatReinforcements(requests, nil)
	if len(decisions) != 1 || decisions[0].Step != ReinforcementStepNothing {
		t.Fatalf("at threshold 3/3: got %+v, want nothing", decisions)
	}

	requests = append(requests, deskAwaited(7, 20, 104, 6, base.Add(3*time.Minute)))
	waitingOnOwner := deskAwaited(7, 20, 108, 6, base.Add(4*time.Minute))
	waitingOnOwner.HolderPause = OwnerPause{IsWaiting: true}
	decisions = work.SeatReinforcements(append(slices.Clone(requests[:3]), waitingOnOwner), nil)
	if len(decisions) != 1 || decisions[0].Step != ReinforcementStepNothing || decisions[0].OpenCount != 3 {
		t.Fatalf("request waiting on owner must not count toward overload: got %+v", decisions)
	}

	decisions = work.SeatReinforcements(requests, nil)
	if len(decisions) != 1 || decisions[0].Step != ReinforcementStepLaunch || decisions[0].CallingRequest.Request.MessageID != 104 || decisions[0].PeakRequestID != 104 {
		t.Fatalf("at 4/3: got %+v, want launch for request 104", decisions)
	}
	origin := decisions[0].Origin(work)
	if origin != (StructureOrigin{CrewID: 7, StructureID: 3, Version: 2, Kind: StructureObjectSeat, Key: "desk", Constraint: string(SeatConstraintReinforcement)}) {
		t.Fatalf("origin = %+v", origin)
	}

	withStarting := work
	withStarting.Situation.Sessions = append(slices.Clone(work.Situation.Sessions), CrewSession{Seat: "desk"})
	decisions = withStarting.SeatReinforcements(requests, nil)
	if len(decisions) != 1 || decisions[0].Step != ReinforcementStepNothing {
		t.Fatalf("with starting session counted (4 <= 3*2): got %+v, want nothing", decisions)
	}

	requests = append(requests,
		deskAwaited(7, 20, 105, 6, base.Add(4*time.Minute)),
		deskAwaited(7, 20, 106, 6, base.Add(5*time.Minute)),
		deskAwaited(7, 20, 107, 7, base.Add(6*time.Minute)),
	)
	decisions = withStarting.SeatReinforcements(requests, map[int64]bool{104: true})
	if len(decisions) != 1 || decisions[0].Step != ReinforcementStepLaunch || decisions[0].CallingRequest.Request.MessageID != 107 {
		t.Fatalf("at 7 > 3*2: got %+v, want launch for request 107", decisions)
	}

	decisions = work.SeatReinforcements(requests[:4], map[int64]bool{104: true})
	if len(decisions) != 1 || decisions[0].Step != ReinforcementStepLaunch || decisions[0].CallingRequest.Request.MessageID != 101 {
		t.Fatalf("claimed 104 falls back to unclaimed open request: got %+v", decisions)
	}
	decisions = work.SeatReinforcements(requests[:4], map[int64]bool{101: true, 102: true, 103: true, 104: true})
	if len(decisions) != 1 || decisions[0].Step != ReinforcementStepNothing {
		t.Fatalf("all requests already claimed: got %+v, want nothing", decisions)
	}
}

func TestSeatReinforcementsBlockedStatesAndLimits(t *testing.T) {
	base := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	sessions := []CrewSession{
		{Lineage: 10, Seat: "lead", CanAnswer: true},
		{Lineage: 20, Seat: "desk", CanAnswer: true},
	}
	requests := []AwaitedRequest{
		deskAwaited(7, 20, 101, 5, base),
		deskAwaited(7, 20, 102, 5, base.Add(time.Minute)),
	}

	observe := reinforcementWork(1, PlanCount{AtMost: 2}, nil, sessions)
	observe.Mode = CrewObserves
	gotObserve := observe.SeatReinforcements(requests, nil)
	if len(gotObserve) != 1 || gotObserve[0].Step != ReinforcementStepObserve || gotObserve[0].CallingRequest.Request.MessageID != 102 {
		t.Errorf("observe mode under validated structure: got %+v, want observe for 102", gotObserve)
	} else {
		obs := gotObserve[0].Observation(observe, base)
		if obs.Gesture != StructureGestureLaunchSession || obs.Verdict != StructureVerdictYes || obs.Reason != StructureReasonForeseen ||
			obs.Ground.Seat != SeatConstraintReinforcement || obs.AuthorParty != PlanPartySeat || obs.AuthorSeat != "desk" || obs.ThreadID != 5 {
			t.Errorf("observe observation = %+v", obs)
		}
	}

	maxOnly := reinforcementWork(1, PlanCount{AtMost: 2}, nil, sessions)
	maxOnly.Situation.Plan.Seats[1].Levels = SeatLevels{Lowest: CognitiveLevelMax, Highest: CognitiveLevelMax}
	if got := maxOnly.SeatReinforcements(requests, nil); len(got) != 1 || got[0].Step != ReinforcementStepTellAbove || got[0].Reason != ReinforcementNoAgent {
		t.Errorf("max-only seat: got %+v, want tell_above no_agent", got)
	}

	unvalidated := reinforcementWork(1, PlanCount{AtMost: 2}, nil, sessions)
	unvalidated.IsValidated = false
	if got := unvalidated.SeatReinforcements(requests, nil); len(got) != 0 {
		t.Errorf("unvalidated structure: got %+v, want empty", got)
	}

	paused := reinforcementWork(1, PlanCount{AtMost: 2}, nil, sessions)
	paused.Situation.Absences = []CrewAbsence{{Seat: "lead", PauseLifted: false}}
	if got := paused.SeatReinforcements(requests, nil); len(got) != 0 {
		t.Errorf("paused crew: got %+v, want empty", got)
	}
	paused.Situation.Absences = []CrewAbsence{{Seat: "lead", PauseLifted: true}}
	if got := paused.SeatReinforcements(requests, nil); len(got) != 1 || got[0].Step != ReinforcementStepLaunch {
		t.Errorf("lifted pause: got %+v, want launch", got)
	}
	paused.Situation.PausedManually = true
	if got := paused.SeatReinforcements(requests, nil); len(got) != 0 {
		t.Errorf("manually paused crew: got %+v, want empty", got)
	}

	waitingRemoval := reinforcementWork(1, PlanCount{AtMost: 2}, nil, sessions)
	waitingRemoval.WaitingRemoval = true
	if got := waitingRemoval.SeatReinforcements(requests, nil); len(got) != 0 {
		t.Errorf("waiting removal crew: got %+v, want empty", got)
	}

	emptySeat := reinforcementWork(1, PlanCount{AtMost: 2}, nil, []CrewSession{{Lineage: 10, Seat: "lead"}, {Seat: "desk"}})
	if got := emptySeat.SeatReinforcements(requests, nil); len(got) != 1 || got[0].Step != ReinforcementStepNothing {
		t.Errorf("empty seat (starting only): got %+v, want nothing", got)
	}

	fullHeldBy := reinforcementWork(1, PlanCount{AtMost: 2}, nil, append(slices.Clone(sessions), CrewSession{Lineage: 21, Seat: "desk", CanAnswer: true}))
	moreRequests := append(slices.Clone(requests), deskAwaited(7, 21, 103, 5, base.Add(2*time.Minute)))
	if got := fullHeldBy.SeatReinforcements(moreRequests, nil); len(got) != 1 || got[0].Step != ReinforcementStepTellAbove || got[0].Reason != ReinforcementNoPlace {
		t.Errorf("held_by full: got %+v, want tell_above no_place", got)
	}

	oneUnder := 1
	fullUnder := reinforcementWork(1, PlanCount{AtMost: 3}, &oneUnder, sessions)
	if got := fullUnder.SeatReinforcements(requests, nil); len(got) != 1 || got[0].Step != ReinforcementStepTellAbove || got[0].Reason != ReinforcementNoPlace {
		t.Errorf("sessions_under full: got %+v, want tell_above no_place", got)
	}
}

func TestReinforcementIdleStep(t *testing.T) {
	base := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	seat := Seat{Key: "desk", AnswerWithin: PlanDuration(time.Hour)}
	since := base
	spokeLater := base.Add(30 * time.Minute)

	for name, tc := range map[string]struct {
		candidate ReinforcementIdleCandidate
		now       time.Time
		want      ReinforcementIdleStep
		wantAt    time.Time
	}{
		"busy with request, idle clear":      {ReinforcementIdleCandidate{HasOpenRequest: true, IdleSince: &since}, base.Add(2 * time.Hour), ReinforcementIdleClear, time.Time{}},
		"busy with request, no idle":         {ReinforcementIdleCandidate{HasOpenRequest: true}, base.Add(2 * time.Hour), ReinforcementIdleNothing, time.Time{}},
		"busy with non-standing thread":      {ReinforcementIdleCandidate{HasActiveThread: true, IdleSince: &since}, base.Add(2 * time.Hour), ReinforcementIdleClear, time.Time{}},
		"busy with active handoff":           {ReinforcementIdleCandidate{HasActiveHandoff: true, IdleSince: &since}, base.Add(2 * time.Hour), ReinforcementIdleClear, time.Time{}},
		"first idle tick marks now":          {ReinforcementIdleCandidate{}, base, ReinforcementIdleMark, base},
		"before response delay waits":        {ReinforcementIdleCandidate{IdleSince: &since}, base.Add(59 * time.Minute), ReinforcementIdleNothing, base},
		"spoke after idle resets mark":       {ReinforcementIdleCandidate{IdleSince: &since, LastSpokeAt: &spokeLater}, base.Add(time.Hour), ReinforcementIdleMark, spokeLater},
		"at response delay stops":            {ReinforcementIdleCandidate{IdleSince: &since}, base.Add(time.Hour), ReinforcementIdleStop, base},
		"default 2h when answer_within is 0": {ReinforcementIdleCandidate{IdleSince: &since}, base.Add(90 * time.Minute), ReinforcementIdleNothing, base},
	} {
		targetSeat := seat
		if name == "default 2h when answer_within is 0" {
			targetSeat.AnswerWithin = 0
		}
		gotStep, gotAt := tc.candidate.IdleStep(targetSeat, tc.now)
		if gotStep != tc.want || !gotAt.Equal(tc.wantAt) {
			t.Errorf("%s: got (%s, %v), want (%s, %v)", name, gotStep, gotAt, tc.want, tc.wantAt)
		}
	}
}

func TestOrderReinforcementTargetsAndLevels(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	recent := now.Add(-30 * time.Second)
	stale := now.Add(-10 * time.Minute)
	targets := OrderReinforcementTargets("shop-repo",
		[]ReinforcementHolder{
			{MachineID: 1, MachineName: "offline-box", Repo: "holder-repo", CWD: "/work/offline"},
			{MachineID: 2, MachineName: "holder-box", Repo: "holder-repo", CWD: "/work/holder"},
		},
		[]ReinforcementMachine{
			{MachineID: 1, MachineName: "offline-box", ConnectorSeenAt: &stale, DeclaredRepos: []string{"shop-repo"}},
			{MachineID: 2, MachineName: "holder-box", ConnectorSeenAt: &recent, DeclaredRepos: []string{"holder-repo"}},
			{MachineID: 3, MachineName: "other-box", SessionSeenAt: &recent, DeclaredRepos: []string{"/srv/shop-repo"}},
			{MachineID: 4, MachineName: "unrelated-box", ConnectorSeenAt: &recent, DeclaredRepos: []string{"other-repo"}},
		},
		now,
	)
	if len(targets) != 2 || targets[0].MachineName != "holder-box" || targets[0].CWD != "/work/holder" || targets[1].MachineName != "other-box" || targets[1].Repo != "shop-repo" {
		t.Fatalf("targets = %+v", targets)
	}

	cwdOnly := OrderReinforcementTargets("",
		[]ReinforcementHolder{{MachineID: 2, MachineName: "holder-box", CWD: "/srv/client-secret"}},
		[]ReinforcementMachine{
			{MachineID: 2, MachineName: "holder-box", ConnectorSeenAt: &recent},
			{MachineID: 3, MachineName: "other-box", ConnectorSeenAt: &recent},
		},
		now,
	)
	if len(cwdOnly) != 1 || cwdOnly[0].MachineName != "holder-box" || cwdOnly[0].CWD != "/srv/client-secret" {
		t.Fatalf("CWD-only holder must not fall back to other online machines: %+v", cwdOnly)
	}
	cwdOffline := OrderReinforcementTargets("",
		[]ReinforcementHolder{{MachineID: 1, MachineName: "offline-box", CWD: "/srv/client-secret"}},
		[]ReinforcementMachine{
			{MachineID: 1, MachineName: "offline-box", ConnectorSeenAt: &stale},
			{MachineID: 3, MachineName: "other-box", ConnectorSeenAt: &recent},
		},
		now,
	)
	if len(cwdOffline) != 0 {
		t.Fatalf("offline CWD-only holder must not fall back to unrelated machine: %+v", cwdOffline)
	}
	noProject := OrderReinforcementTargets("", nil, []ReinforcementMachine{
		{MachineID: 2, MachineName: "holder-box", ConnectorSeenAt: &recent, DeclaredRepos: []string{"shop-repo"}},
		{MachineID: 3, MachineName: "other-box", ConnectorSeenAt: &recent},
	}, now)
	if len(noProject) != 0 {
		t.Fatalf("crew without project and without holders must emit 0 targets: %+v", noProject)
	}
	sameMachineSecondHolder := OrderReinforcementTargets("",
		[]ReinforcementHolder{
			{MachineID: 2, MachineName: "holder-box"},
			{MachineID: 2, MachineName: "holder-box", Repo: "shop-repo", CWD: "/srv/shop-repo"},
		},
		[]ReinforcementMachine{
			{MachineID: 2, MachineName: "holder-box", ConnectorSeenAt: &recent, DeclaredRepos: []string{"shop-repo"}},
		},
		now,
	)
	if len(sameMachineSecondHolder) != 1 || sameMachineSecondHolder[0].Repo != "shop-repo" || sameMachineSecondHolder[0].CWD != "/srv/shop-repo" {
		t.Fatalf("second holder with project on same machine must be eligible: %+v", sameMachineSecondHolder)
	}
	if HasReinforcementProject("  ", []ReinforcementHolder{{MachineID: 2, MachineName: "holder-box"}}) {
		t.Error("HasReinforcementProject must be false without crew repo or holder project")
	}
	if !HasReinforcementProject("shop-repo", nil) {
		t.Error("HasReinforcementProject must be true with crew repo")
	}
	if !HasReinforcementProject("", []ReinforcementHolder{{MachineID: 2, Repo: "shop-repo"}}) {
		t.Error("HasReinforcementProject must be true with holder repo")
	}
	if !HasReinforcementProject("", []ReinforcementHolder{{MachineID: 2, CWD: "/srv/shop-repo"}}) {
		t.Error("HasReinforcementProject must be true with holder cwd")
	}

	for name, tc := range map[string]struct {
		levels SeatLevels
		want   CognitiveLevel
	}{
		"basic cap":      {SeatLevels{Highest: CognitiveLevelBasic}, CognitiveLevelBasic},
		"standard range": {SeatLevels{Lowest: CognitiveLevelStandard, Highest: CognitiveLevelAdvanced}, CognitiveLevelStandard},
		"advanced floor": {SeatLevels{Lowest: CognitiveLevelAdvanced, Highest: CognitiveLevelExpert}, CognitiveLevelAdvanced},
		"expert to max":  {SeatLevels{Lowest: CognitiveLevelExpert, Highest: CognitiveLevelMax}, CognitiveLevelExpert},
		"max only":       {SeatLevels{Lowest: CognitiveLevelMax, Highest: CognitiveLevelMax}, ""},
	} {
		reinforcement := SeatReinforcement{Seat: Seat{Levels: tc.levels}}
		if got := reinforcement.PreferredLevel(); got != tc.want {
			t.Errorf("%s: preferred level = %q, want %q", name, got, tc.want)
		}
	}
	if capped, ok := (SeatLevels{Lowest: CognitiveLevelExpert, Highest: CognitiveLevelMax}).WithoutMax(); !ok || capped.Highest != CognitiveLevelExpert {
		t.Errorf("WithoutMax(expert..max) = (%+v, %t)", capped, ok)
	}
	if capped, ok := (SeatLevels{}).WithoutMax(); !ok || capped.Highest != CognitiveLevelExpert {
		t.Errorf("WithoutMax(unbounded) = (%+v, %t)", capped, ok)
	}
	if _, ok := (SeatLevels{Lowest: CognitiveLevelMax, Highest: CognitiveLevelMax}).WithoutMax(); ok {
		t.Error("WithoutMax(max..max) must be false")
	}

	longSeat := SeatReinforcement{Seat: Seat{Key: "desk", Name: strings.Repeat("Support ", 30)}, OpenCount: 9, Holders: 2}
	for _, line := range []string{
		longSeat.AlertLine(ReinforcementNoPlace),
		longSeat.AlertLine(ReinforcementNoAgent),
		ReinforcementHandedLine(strings.Repeat("a", 180), 42, 7),
		ReinforcementReceivedLine(strings.Repeat("b", 180), 42, 7),
	} {
		if utf8.RuneCountInString(line) > 200 {
			t.Errorf("breadcrumb line over 200 runes: %d (%q)", utf8.RuneCountInString(line), line)
		}
	}
}

func TestSessionOriginReadingAudienceAndColleagueLaunch(t *testing.T) {
	reading := SessionOriginReading{
		Origin:   StructureOrigin{CrewID: 7, StructureID: 3, Version: 2, Kind: StructureObjectSeat, Key: "desk", Constraint: string(SeatConstraintReinforcement)},
		Audience: CrewAudience{OwnerUserID: 1, HoldsSeat: false},
	}
	if got := reading.ShownTo(Actor{Kind: ActorOperator, UserID: 1}); got == nil || got.Key != "desk" {
		t.Errorf("owner should see origin: got %+v", got)
	}
	if got := reading.ShownTo(Actor{Kind: ActorSession, UserID: 1, SessionID: 55}); got != nil {
		t.Errorf("unseated session must not see origin: got %+v", got)
	}
	if got := reading.ShownTo(Actor{Kind: ActorOperator, UserID: 2}); got != nil {
		t.Errorf("other user must not see origin: got %+v", got)
	}
	reading.Audience.HoldsSeat = true
	if got := reading.ShownTo(Actor{Kind: ActorSession, UserID: 1, SessionID: 55}); got == nil || got.Constraint != string(SeatConstraintReinforcement) {
		t.Errorf("seated colleague should see origin: got %+v", got)
	}

	action := Action{
		StructureOrigin: &StructureOrigin{CrewID: 7, StructureID: 3, Version: 2, Kind: StructureObjectSeat, Key: "desk", Constraint: string(SeatConstraintReinforcement)},
		OriginAudience:  CrewAudience{OwnerUserID: 1, HoldsSeat: false},
	}
	if action.WithOriginFor(Actor{Kind: ActorOperator, UserID: 1}).StructureOrigin == nil {
		t.Error("owner should see action structure origin")
	}
	for label, forbidden := range map[string]Actor{
		"machine":          {Kind: ActorMachine, UserID: 1, MachineID: 9},
		"other user":       {Kind: ActorOperator, UserID: 2},
		"unseated session": {Kind: ActorSession, UserID: 1, SessionID: 55},
		"gateway":          {Kind: ActorGateway, UserID: 1},
	} {
		if action.WithOriginFor(forbidden).StructureOrigin != nil {
			t.Errorf("%s must not see action structure origin", label)
		}
	}
	action.OriginAudience.HoldsSeat = true
	if action.WithOriginFor(Actor{Kind: ActorSession, UserID: 1, SessionID: 55}).StructureOrigin == nil {
		t.Error("seated colleague should see action structure origin")
	}

	work := reinforcementWork(2, PlanCount{AtMost: 3}, nil, []CrewSession{{Lineage: 20, Seat: "desk", CanAnswer: true}})
	seat, _ := work.Situation.Plan.SeatOf("desk")
	if taken, err := seat.TakesLaunch("desk"); err != nil || !taken {
		t.Errorf("colleague launch into own seat: taken=%t, err=%v", taken, err)
	}
	answer := JudgeStructureGesture(work.Situation, StructureGesture{
		Kind:   StructureGestureLaunchSession,
		By:     CrewMember{Party: PlanPartySeat, Seat: "desk", Lineage: 20},
		Target: CrewMember{Party: PlanPartySeat, Seat: "desk"},
		Level:  CognitiveLevelStandard,
	})
	if answer.Verdict != StructureVerdictYes {
		t.Errorf("colleague launch verdict = %+v, want yes", answer)
	}
}

func TestReinforcementEnumsAndAlerts(t *testing.T) {
	for _, value := range AllReinforcementReasons() {
		if !value.Valid() {
			t.Errorf("reason %q invalid", value)
		}
	}
	for _, value := range AllReinforcementSteps() {
		if !value.Valid() {
			t.Errorf("step %q invalid", value)
		}
	}
	for _, value := range AllReinforcementIdleSteps() {
		if !value.Valid() {
			t.Errorf("idle step %q invalid", value)
		}
	}
	toldID := int64(50)
	alert := ReinforcementAlert{CrewID: 7, Seat: "desk", Reason: ReinforcementNoPlace, ToldSessionID: &toldID}
	if alert.NeedsTell(ReinforcementNoPlace, true) {
		t.Error("already told same reason must not re-alert")
	}
	if !alert.NeedsTell(ReinforcementNoAgent, true) {
		t.Error("changed reason must alert once")
	}
	unheard := ReinforcementAlert{CrewID: 7, Seat: "desk", Reason: ReinforcementNoPlace}
	if unheard.NeedsTell(ReinforcementNoPlace, false) {
		t.Error("no holder above must not re-alert")
	}
	if !unheard.NeedsTell(ReinforcementNoPlace, true) {
		t.Error("new holder above arriving should be told once")
	}
	peak := int64(103)
	noAgent := ReinforcementAlert{CrewID: 7, Seat: "desk", Reason: ReinforcementNoAgent, LastRequestID: &peak}
	if !noAgent.BlocksRetry(103) || noAgent.BlocksRetry(104) {
		t.Errorf("BlocksRetry mismatch for peak 103/104")
	}
	observed := ReinforcementAlert{CrewID: 7, Seat: "desk", Reason: ReinforcementObserved, LastRequestID: &peak}
	if !observed.AlreadyObserved(103) || observed.AlreadyObserved(104) || observed.BlocksRetry(103) {
		t.Errorf("AlreadyObserved/BlocksRetry mismatch for observed alert")
	}
}
