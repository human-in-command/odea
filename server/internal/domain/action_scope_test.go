package domain

import "testing"

func TestCanPerformSessionActionMatrix(t *testing.T) {
	t.Parallel()

	allActions := AllSessionActionKinds()
	if len(allActions) != 6 {
		t.Fatalf("AllSessionActionKinds len = %d, want 6", len(allActions))
	}

	cases := []struct {
		name string
		rel  SessionActionRelation
		want bool
	}{
		{name: "session_owner", rel: SessionActionRelation{Owner: true}, want: true},
		{name: "thread_owner_not_session_owner", rel: SessionActionRelation{Owner: false}, want: false},
		{name: "team_member_not_session_owner", rel: SessionActionRelation{Owner: false}, want: false},
		{name: "participant_not_session_owner", rel: SessionActionRelation{Owner: false}, want: false},
		{name: "platform_admin_not_session_owner", rel: SessionActionRelation{Owner: false}, want: false},
	}

	for _, tc := range cases {
		for _, action := range allActions {
			if !action.Valid() {
				t.Fatalf("action %q should be valid", action)
			}
			got := CanPerformSessionAction(action, tc.rel)
			if got != tc.want {
				t.Errorf("actor=%s action=%s: CanPerformSessionAction = %v, want %v", tc.name, action, got, tc.want)
			}
		}
	}

	if CanPerformSessionAction(SessionActionKind("unknown"), SessionActionRelation{Owner: true}) {
		t.Error("unknown SessionActionKind must be denied by default")
	}
	if SessionActionKind("unknown").Valid() {
		t.Error("unknown SessionActionKind must not be valid")
	}
}

func TestCanPerformThreadActionMatrix(t *testing.T) {
	t.Parallel()

	allActions := AllThreadActionKinds()
	if len(allActions) != 9 {
		t.Fatalf("AllThreadActionKinds len = %d, want 9", len(allActions))
	}

	cases := []struct {
		name string
		rel  ThreadActionRelation
		want map[ThreadActionKind]bool
	}{
		{
			name: "session_owner_outsider",
			rel:  ThreadActionRelation{TeamThread: true},
			want: map[ThreadActionKind]bool{},
		},
		{
			name: "thread_owner_personal",
			rel:  ThreadActionRelation{TeamThread: false, Owner: true},
			want: map[ThreadActionKind]bool{
				ThreadActionClose:              true,
				ThreadActionReopen:             true,
				ThreadActionRename:             true,
				ThreadActionChangeGoal:         true,
				ThreadActionConfirmGoal:        true,
				ThreadActionManageParticipants: true,
				ThreadActionEditDocuments:      true,
				ThreadActionTakeAnnouncement:   false,
				ThreadActionOpenTeamThread:     false,
			},
		},
		{
			name: "team_member_open_team_thread",
			rel:  ThreadActionRelation{TeamThread: true, TeamMember: true},
			want: map[ThreadActionKind]bool{
				ThreadActionClose:              true,
				ThreadActionReopen:             true,
				ThreadActionRename:             true,
				ThreadActionChangeGoal:         true,
				ThreadActionConfirmGoal:        true,
				ThreadActionManageParticipants: true,
				ThreadActionEditDocuments:      true,
				ThreadActionTakeAnnouncement:   true,
				ThreadActionOpenTeamThread:     true,
			},
		},
		{
			name: "team_member_participants_only_without_participation",
			rel:  ThreadActionRelation{TeamThread: true, TeamMember: true, TeamParticipantsOnly: true},
			want: map[ThreadActionKind]bool{
				ThreadActionTakeAnnouncement: true,
				ThreadActionOpenTeamThread:   true,
			},
		},
		{
			name: "team_member_participants_only_with_participation",
			rel:  ThreadActionRelation{TeamThread: true, TeamMember: true, TeamParticipantsOnly: true, Participant: true},
			want: map[ThreadActionKind]bool{
				ThreadActionClose:              true,
				ThreadActionReopen:             true,
				ThreadActionRename:             true,
				ThreadActionChangeGoal:         true,
				ThreadActionConfirmGoal:        true,
				ThreadActionManageParticipants: true,
				ThreadActionEditDocuments:      true,
				ThreadActionTakeAnnouncement:   true,
				ThreadActionOpenTeamThread:     true,
			},
		},
		{
			name: "participant_not_owner_not_team_member",
			rel:  ThreadActionRelation{TeamThread: true, Participant: true},
			want: map[ThreadActionKind]bool{},
		},
		{
			name: "org_guest_in_team",
			rel:  ThreadActionRelation{TeamThread: true, TeamMember: true, OrgGuest: true, Participant: true},
			want: map[ThreadActionKind]bool{},
		},
		{
			name: "platform_admin_outside_team",
			rel:  ThreadActionRelation{TeamThread: true},
			want: map[ThreadActionKind]bool{},
		},
		{
			name: "platform_admin_outside_personal",
			rel:  ThreadActionRelation{TeamThread: false},
			want: map[ThreadActionKind]bool{},
		},
	}

	for _, tc := range cases {
		for _, action := range allActions {
			if !action.Valid() {
				t.Fatalf("action %q should be valid", action)
			}
			got := CanPerformThreadAction(action, tc.rel)
			want := tc.want[action]
			if got != want {
				t.Errorf("actor=%s action=%s: CanPerformThreadAction = %v, want %v", tc.name, action, got, want)
			}
		}
	}

	if CanPerformThreadAction(ThreadActionKind("unknown"), ThreadActionRelation{TeamThread: true, Owner: true, TeamMember: true}) {
		t.Error("unknown ThreadActionKind must be denied by default")
	}
	if ThreadActionKind("unknown").Valid() {
		t.Error("unknown ThreadActionKind must not be valid")
	}
}
