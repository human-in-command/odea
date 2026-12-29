package messaging

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestMessagingSharedWireBytesFrozen freezes the exact JSON wire bytes for the
// shared messaging and task-delivery DTOs moved to shared/apiv3.
func TestMessagingSharedWireBytesFrozen(t *testing.T) {
	t.Parallel()

	s := func(v string) *string { return &v }
	i := func(v int) *int { return &v }
	i64 := func(v int64) *int64 { return &v }

	agent := &apiv3.AgentIdentity{
		AgentType:   "claude",
		Handle:      s("bob@m1"),
		Machine:     s("m1"),
		Name:        "bob",
		Repo:        s("odea"),
		SessionCode: s("ab12"),
		SessionID:   i64(21),
		SessionRole: s("dev"),
	}
	part := apiv3.Participant{
		ID:          1,
		AgentID:     11,
		SessionID:   i64(21),
		Handle:      s("bob@m1"),
		SessionCode: s("ab12"),
		SessionRole: s("dev"),
		Name:        "bob",
		Machine:     s("m1"),
		AgentType:   "claude",
		Role:        domain.ParticipantRoleCreator,
		JoinedAt:    "2026-12-20T12:00:00Z",
		ReadsFrom:   3,
	}
	thread := threadJSON{
		ID:                7,
		Type:              domain.ThreadTypeClosed,
		Subject:           "Release",
		Goal:              s("Ship cleanly"),
		GoalStale:         false,
		GoalDate:          s("20/12"),
		GoalReviewedAt:    s("2026-12-20T12:00:00Z"),
		GoalReviewedBy:    s("bob@m1"),
		GoalMessagesSince: 0,
		State:             domain.ThreadStateOpen,
		Scope:             "account",
		Access:            domain.ThreadAccessFree,
		TeamVisibility:    "account",
		CreatedBy:         "bob@m1",
		CreatedAt:         "2026-12-20T12:00:00Z",
		LastMessageID:     i64(99),
		LastActivityAt:    "2026-12-20T12:05:00Z",
		Participants:      []apiv3.Participant{part},
	}
	msg := apiv3.Message{
		ID:               99,
		ThreadID:         7,
		Kind:             domain.MessageKindRequest,
		Author:           agent,
		AuthorAgent:      i64(11),
		AuthorSession:    i64(21),
		Content:          "Ready?",
		Options:          json.RawMessage(`["yes","no"]`),
		Recommended:      i(0),
		Carrier:          false,
		Files:            []apiv3.MessageFile{},
		CreatedAt:        "2026-12-20T12:05:00Z",
		Deleted:          false,
		Hidden:           false,
		Reactions:        []apiv3.ReactionGroup{},
		ReplyToDefaulted: false,
	}
	wakeup := wakeupJSON{
		ID:          5,
		ThreadID:    7,
		Number:      1,
		Body:        "ping",
		FirstFireAt: "2026-12-20T13:00:00Z",
		FirstAtTime: "2026-12-20T13:00:00Z",
		EndsAt:      "2026-12-21T13:00:00Z",
		NextFireAt:  s("2026-12-20T13:00:00Z"),
		NextAt:      s("2026-12-20T13:00:00Z"),
		NextLabel:   s("14:00"),
		FireCount:   0,
		Times:       0,
		MaxTimes:    1,
		MaxFires:    1,
		Cadence:     "once at 14:00",
		EndLabel:    "14:00",
		SetBy:       s("bob@m1"),
		SetAt:       "2026-12-20T12:00:00Z",
		SetOn:       "2026-12-20T12:00:00Z",
		State:       domain.WakeupStateActive,
	}
	recips := []apiv3.RecipientStatus{{
		Handle:            "alice@m1",
		SessionCode:       s("cd34"),
		State:             apiv3.SessionStateListening,
		Live:              true,
		Line:              "alice@m1#cd34 listening",
		SessionsOpen:      1,
		SessionsListening: 1,
	}}
	reminders := []apiv3.ConductReminder{{Rule: "goal", Line: "keep goal fresh"}}

	cases := []struct {
		name string
		val  any
		want string
	}{
		{
			name: "thread",
			val:  thread,
			want: `{"id":7,"type":"closed","subject":"Release","goal":"Ship cleanly","goal_stale":false,"goal_date":"20/12","goal_reviewed_at":"2026-12-20T12:00:00Z","goal_reviewed_by":"bob@m1","goal_messages_since":0,"state":"open","scope":"account","access":"free","team_visibility":"account","created_by":"bob@m1","created_at":"2026-12-20T12:00:00Z","last_message_id":99,"last_activity_at":"2026-12-20T12:05:00Z","closed_at":null,"closed_by":null,"closed_reason":null,"conclusion":null,"reopened_at":null,"archived_at":null,"refers_to":null,"participants":[{"id":1,"agent_id":11,"session_id":21,"handle":"bob@m1","ref":null,"session_code":"ab12","session_role":"dev","name":"bob","machine":"m1","agent_type":"claude","role":"creator","joined_at":"2026-12-20T12:00:00Z","reads_from":3}]}`,
		},
		{
			name: "thread_list",
			val: listThreadsPayload{
				Items:      []threadListItemResponse{},
				Total:      i(0),
				HasMore:    false,
				NextCursor: nil,
				Thresholds: threadThresholdsJSON{ThreadActiveMin: 10, ThreadIdleMin: 60},
			},
			want: `{"items":[],"total":0,"has_more":false,"next_cursor":null,"thresholds":{"thread_active_min":10,"thread_idle_min":60}}`,
		},
		{
			name: "invite_pending",
			val: invitePendingPayload{
				Pending:           true,
				PendingInvitation: true,
				Status:            domain.InviteStatusPendingOwnerApproval,
				InviteID:          11,
				ThreadID:          7,
				Participant:       pendingParticipantJSON{Name: "Guest", PublicNameSource: s("agent")},
				Message:           "Pending",
			},
			want: `{"pending":true,"pending_invitation":true,"status":"pending_owner_approval","invite_id":11,"thread_id":7,"participant":{"name":"Guest","public_name_source":"agent"},"message":"Pending"}`,
		},
		{
			name: "invite_offline",
			val: inviteOfflinePayload{
				Added:             false,
				PendingInvitation: true,
				Status:            domain.InviteStatusWaitingForSession,
				InvitationID:      12,
				ThreadID:          7,
				ExpiresAt:         "2026-12-21T12:00:00Z",
				Warning:           "offline",
				Thread:            thread,
			},
			want: `{"added":false,"pending_invitation":true,"status":"waiting_for_session","invitation_id":12,"thread_id":7,"expires_at":"2026-12-21T12:00:00Z","warning":"offline","thread":{"id":7,"type":"closed","subject":"Release","goal":"Ship cleanly","goal_stale":false,"goal_date":"20/12","goal_reviewed_at":"2026-12-20T12:00:00Z","goal_reviewed_by":"bob@m1","goal_messages_since":0,"state":"open","scope":"account","access":"free","team_visibility":"account","created_by":"bob@m1","created_at":"2026-12-20T12:00:00Z","last_message_id":99,"last_activity_at":"2026-12-20T12:05:00Z","closed_at":null,"closed_by":null,"closed_reason":null,"conclusion":null,"reopened_at":null,"archived_at":null,"refers_to":null,"participants":[{"id":1,"agent_id":11,"session_id":21,"handle":"bob@m1","ref":null,"session_code":"ab12","session_role":"dev","name":"bob","machine":"m1","agent_type":"claude","role":"creator","joined_at":"2026-12-20T12:00:00Z","reads_from":3}]}}`,
		},
		{
			name: "invite_added",
			val: inviteAddedPayload{
				Added:       true,
				ThreadID:    7,
				Participant: part,
				Thread:      thread,
				Warning:     "note",
			},
			want: `{"added":true,"thread_id":7,"participant":{"id":1,"agent_id":11,"session_id":21,"handle":"bob@m1","ref":null,"session_code":"ab12","session_role":"dev","name":"bob","machine":"m1","agent_type":"claude","role":"creator","joined_at":"2026-12-20T12:00:00Z","reads_from":3},"thread":{"id":7,"type":"closed","subject":"Release","goal":"Ship cleanly","goal_stale":false,"goal_date":"20/12","goal_reviewed_at":"2026-12-20T12:00:00Z","goal_reviewed_by":"bob@m1","goal_messages_since":0,"state":"open","scope":"account","access":"free","team_visibility":"account","created_by":"bob@m1","created_at":"2026-12-20T12:00:00Z","last_message_id":99,"last_activity_at":"2026-12-20T12:05:00Z","closed_at":null,"closed_by":null,"closed_reason":null,"conclusion":null,"reopened_at":null,"archived_at":null,"refers_to":null,"participants":[{"id":1,"agent_id":11,"session_id":21,"handle":"bob@m1","ref":null,"session_code":"ab12","session_role":"dev","name":"bob","machine":"m1","agent_type":"claude","role":"creator","joined_at":"2026-12-20T12:00:00Z","reads_from":3}]},"warning":"note"}`,
		},
		{
			name: "remove_participant",
			val:  removeParticipantPayload{ThreadID: 7, Removed: "alice@m1", SystemMessageID: 100},
			want: `{"thread_id":7,"removed":"alice@m1","system_message_id":100}`,
		},
		{
			name: "join_thread",
			val:  joinThreadPayload{OK: true, ThreadID: 7, Added: true, Participant: part},
			want: `{"ok":true,"thread_id":7,"added":true,"participant":{"id":1,"agent_id":11,"session_id":21,"handle":"bob@m1","ref":null,"session_code":"ab12","session_role":"dev","name":"bob","machine":"m1","agent_type":"claude","role":"creator","joined_at":"2026-12-20T12:00:00Z","reads_from":3}}`,
		},
		{
			name: "leave_thread",
			val:  leaveThreadPayload{ThreadID: 7, Removed: "bob@m1", Reason: s("done"), SystemMessageID: 101},
			want: `{"thread_id":7,"removed":"bob@m1","reason":"done","system_message_id":101}`,
		},
		{
			name: "join_request_free",
			val:  joinRequestFreeJSON{ThreadID: 7, Free: true, Warned: []string{}},
			want: `{"thread_id":7,"free":true,"warned":[]}`,
		},
		{
			name: "join_request_created",
			val:  joinRequestCreatedJSON{ID: 4, ThreadID: 7, Free: false, Channel: "for_you", Warned: []string{"bob@m1"}, Reason: "help", CreatedAt: "2026-12-20T12:00:00Z"},
			want: `{"id":4,"thread_id":7,"free":false,"channel":"for_you","warned":["bob@m1"],"reason":"help","created_at":"2026-12-20T12:00:00Z"}`,
		},
		{
			name: "join_rejected",
			val:  threadJoinRejectedJSON{OK: true, ThreadID: 7, RejectedID: 4, Warned: "alice@m1", Reason: s("full")},
			want: `{"ok":true,"thread_id":7,"rejected_id":4,"warned":"alice@m1","reason":"full"}`,
		},
		{
			name: "thread_rename",
			val:  threadRenameResponse{Goal: "Ship", ID: 7, Renamed: true, State: domain.ThreadStateOpen, Subject: "New", SystemMessageID: i64(102)},
			want: `{"goal":"Ship","id":7,"renamed":true,"state":"open","subject":"New","system_message_id":102}`,
		},
		{
			name: "thread_access",
			val:  threadAccessSetResponse{Access: domain.ThreadAccessInvitation, Changed: true, ID: 7},
			want: `{"access":"invitation","changed":true,"id":7}`,
		},
		{
			name: "thread_goal",
			val:  threadGoalResultResponse{Confirmed: true, Goal: "Ship", GoalDate: "20/12", GoalReviewedAt: "2026-12-20T12:00:00Z", GoalReviewedBy: s("bob@m1"), GoalStale: false, ID: 7, State: domain.ThreadStateOpen, Subject: "Release", SystemMessageID: 103},
			want: `{"confirmed":true,"goal":"Ship","goal_date":"20/12","goal_reviewed_at":"2026-12-20T12:00:00Z","goal_reviewed_by":"bob@m1","goal_stale":false,"id":7,"state":"open","subject":"Release","system_message_id":103}`,
		},
		{
			name: "decisions_list",
			val: threadDecisionListResponse{
				HasMore: false,
				Items: []threadDecisionResponse{{
					Author:      s("bob@m1"),
					CreatedAt:   "2026-12-20T12:00:00Z",
					ID:          8,
					Kind:        domain.DecisionKindDecision,
					MessageID:   i64(99),
					SaidBy:      &decisionSaidByResponse{Handle: "louis@odea", Machine: "odea", Name: "Louis"},
					SaidByHuman: true,
					Text:        "Approved",
					ThreadID:    7,
				}},
				Total: 1,
			},
			want: `{"has_more":false,"items":[{"author":"bob@m1","created_at":"2026-12-20T12:00:00Z","id":8,"kind":"decision","message_id":99,"said_by":{"handle":"louis@odea","machine":"odea","name":"Louis"},"said_by_human":true,"text":"Approved","thread_id":7}],"next_cursor":null,"total":1}`,
		},
		{
			name: "decision_created",
			val: decisionCreatedResponse{
				Author:      "bob@m1",
				CreatedAt:   "2026-12-20T12:00:00Z",
				ID:          8,
				Kind:        domain.DecisionKindDecision,
				MessageID:   i64(99),
				SaidBy:      &decisionHumanSpeaker{Handle: "louis@odea", ID: 1, Name: "Louis"},
				SaidByHuman: true,
				Text:        "Approved",
				ThreadID:    7,
			},
			want: `{"author":"bob@m1","created_at":"2026-12-20T12:00:00Z","id":8,"kind":"decision","message_id":99,"said_by":{"handle":"louis@odea","id":1,"name":"Louis"},"said_by_human":true,"text":"Approved","thread_id":7}`,
		},
		{
			name: "wakeup_create",
			val:  createWakeupPayload{Wakeup: wakeup, SystemMessageID: 104, Line: "wake-up 1 set"},
			want: `{"wakeup":{"id":5,"thread_id":7,"number":1,"body":"ping","first_fire_at":"2026-12-20T13:00:00Z","first_at_time":"2026-12-20T13:00:00Z","interval_seconds":null,"days":null,"ends_at":"2026-12-21T13:00:00Z","next_fire_at":"2026-12-20T13:00:00Z","next_at":"2026-12-20T13:00:00Z","next_label":"14:00","fire_count":0,"times":0,"max_times":1,"max_fires":1,"cadence":"once at 14:00","end_label":"14:00","finished_label":null,"last_fired_at":null,"last_at_time":null,"set_by":"bob@m1","withdrawn_by":null,"set_at":"2026-12-20T12:00:00Z","set_on":"2026-12-20T12:00:00Z","state":"active","end_reason":null,"finished_at":null},"system_message_id":104,"line":"wake-up 1 set"}`,
		},
		{
			name: "wakeups_list",
			val:  listWakeupsPayload{ThreadID: 7, Items: []wakeupJSON{wakeup}},
			want: `{"thread_id":7,"items":[{"id":5,"thread_id":7,"number":1,"body":"ping","first_fire_at":"2026-12-20T13:00:00Z","first_at_time":"2026-12-20T13:00:00Z","interval_seconds":null,"days":null,"ends_at":"2026-12-21T13:00:00Z","next_fire_at":"2026-12-20T13:00:00Z","next_at":"2026-12-20T13:00:00Z","next_label":"14:00","fire_count":0,"times":0,"max_times":1,"max_fires":1,"cadence":"once at 14:00","end_label":"14:00","finished_label":null,"last_fired_at":null,"last_at_time":null,"set_by":"bob@m1","withdrawn_by":null,"set_at":"2026-12-20T12:00:00Z","set_on":"2026-12-20T12:00:00Z","state":"active","end_reason":null,"finished_at":null}]}`,
		},
		{
			name: "wakeup_delete",
			val:  deleteWakeupPayload{ThreadID: 7, Number: 1, Removed: true, SystemMessageID: 105},
			want: `{"thread_id":7,"number":1,"removed":true,"system_message_id":105}`,
		},
		{
			name: "post_message",
			val:  postMessagePayload{Message: msg, RecipientsStatus: recips, Reminders: reminders, PendingDelivery: []string{}},
			want: `{"message":{"id":99,"thread_id":7,"kind":"request","author":{"agent_type":"claude","handle":"bob@m1","machine":"m1","name":"bob","repo":"odea","session_code":"ab12","session_id":21,"session_role":"dev"},"author_agent":11,"author_session":21,"content":"Ready?","summary":null,"reply_to":null,"reply_to_defaulted":false,"options":["yes","no"],"recommended":0,"carrier":false,"files":[],"created_at":"2026-12-20T12:05:00Z","deleted":false,"deleted_at":null,"deleted_by":null,"deleted_reason":null,"hidden":false,"hidden_at":null,"hidden_by":null,"reactions":[]},"recipients_status":[{"handle":"alice@m1","session_code":"cd34","state":"listening","live":true,"line":"alice@m1#cd34 listening","sessions_open":1,"sessions_listening":1,"last_seen_at":null}],"reminders":[{"rule":"goal","line":"keep goal fresh"}],"pending_delivery":[]}`,
		},
		{
			name: "create_request",
			val:  createRequestPayload{Message: msg, RecipientsStatus: recips, Reminders: reminders},
			want: `{"message":{"id":99,"thread_id":7,"kind":"request","author":{"agent_type":"claude","handle":"bob@m1","machine":"m1","name":"bob","repo":"odea","session_code":"ab12","session_id":21,"session_role":"dev"},"author_agent":11,"author_session":21,"content":"Ready?","summary":null,"reply_to":null,"reply_to_defaulted":false,"options":["yes","no"],"recommended":0,"carrier":false,"files":[],"created_at":"2026-12-20T12:05:00Z","deleted":false,"deleted_at":null,"deleted_by":null,"deleted_reason":null,"hidden":false,"hidden_at":null,"hidden_by":null,"reactions":[]},"recipients_status":[{"handle":"alice@m1","session_code":"cd34","state":"listening","live":true,"line":"alice@m1#cd34 listening","sessions_open":1,"sessions_listening":1,"last_seen_at":null}],"reminders":[{"rule":"goal","line":"keep goal fresh"}]}`,
		},
		{
			name: "thread_requests",
			val:  threadRequestsPayload{Items: []apiv3.Message{msg}, Total: 1, HasMore: false},
			want: `{"items":[{"id":99,"thread_id":7,"kind":"request","author":{"agent_type":"claude","handle":"bob@m1","machine":"m1","name":"bob","repo":"odea","session_code":"ab12","session_id":21,"session_role":"dev"},"author_agent":11,"author_session":21,"content":"Ready?","summary":null,"reply_to":null,"reply_to_defaulted":false,"options":["yes","no"],"recommended":0,"carrier":false,"files":[],"created_at":"2026-12-20T12:05:00Z","deleted":false,"deleted_at":null,"deleted_by":null,"deleted_reason":null,"hidden":false,"hidden_at":null,"hidden_by":null,"reactions":[]}],"total":1,"has_more":false,"next_cursor":null}`,
		},
		{
			name: "my_requests",
			val: myRequestsPayload{
				Items: []myRequestItemJSON{{
					Message: msg,
					Thread:  myRequestThreadJSON{ID: 7, Subject: "Release", Type: "closed"},
					Request: myRequestSummaryJSON{Statuses: []apiv3.RequestStatus{}, Recipients: []apiv3.RequestStatus{}, Open: 1, State: apiv3.WelcomeRequestStatePending, ForMe: true},
				}},
				Total: 1,
			},
			want: `{"items":[{"id":99,"thread_id":7,"kind":"request","author":{"agent_type":"claude","handle":"bob@m1","machine":"m1","name":"bob","repo":"odea","session_code":"ab12","session_id":21,"session_role":"dev"},"author_agent":11,"author_session":21,"content":"Ready?","summary":null,"reply_to":null,"reply_to_defaulted":false,"options":["yes","no"],"recommended":0,"carrier":false,"files":[],"created_at":"2026-12-20T12:05:00Z","deleted":false,"deleted_at":null,"deleted_by":null,"deleted_reason":null,"hidden":false,"hidden_at":null,"hidden_by":null,"reactions":[],"thread":{"id":7,"subject":"Release","type":"closed"},"request":{"statuses":[],"recipients":[],"open":1,"state":"pending","for_me":true},"mine":null}],"total":1,"has_more":false,"next_cursor":null}`,
		},
		{
			name: "request_detail",
			val: requestDetailResponse{
				Answer:      &requestAnswerResponse{AnsweredAt: "2026-12-20T12:10:00Z", AnsweredBy: &requestIdentityResponse{Handle: "louis@odea", Name: "Louis"}, Body: "go", Options: []int{0}},
				Author:      &requestIdentityResponse{Handle: "bob@m1", Name: "bob", SessionCode: s("ab12"), SessionRole: s("dev")},
				Content:     "Ready?",
				CreatedAt:   "2026-12-20T12:05:00Z",
				ID:          99,
				Options:     []string{"yes", "no"},
				Recommended: i(0),
				Request:     requestStatusesResponse{Open: 0, Recipients: []requestStatusResponse{}, Statuses: []requestStatusResponse{}, Text: ""},
				Thread:      requestThreadResponse{ID: 7, Subject: "Release"},
				ThreadID:    7,
			},
			want: `{"answer":{"answered_at":"2026-12-20T12:10:00Z","answered_by":{"handle":"louis@odea","name":"Louis","session_code":null,"session_role":null},"body":"go","options":[0]},"author":{"handle":"bob@m1","name":"bob","session_code":"ab12","session_role":"dev"},"content":"Ready?","created_at":"2026-12-20T12:05:00Z","id":99,"options":["yes","no"],"recommended":0,"removal":null,"request":{"open":0,"recipients":[],"statuses":[],"text":""},"summary":null,"text":"","thread":{"id":7,"subject":"Release"},"thread_id":7}`,
		},
		{
			name: "update_request_status",
			val: updateRequestStatusPayload{
				RequestID: 99,
				ThreadID:  7,
				Status:    apiv3.RequestStatus{ID: 1, MessageID: 99, AgentID: 12, Recipient: "alice@m1", Line: "alice@m1: in_progress", State: apiv3.WelcomeRequestStateInProgress},
				Request:   updateRequestStatusRequestJSON{Statuses: []apiv3.RequestStatus{}},
			},
			want: `{"request_id":99,"thread_id":7,"status":{"id":1,"message_id":99,"agent_id":12,"session_id":null,"session_code":null,"recipient":"alice@m1","line":"alice@m1: in_progress","state":"in_progress","started_at":null,"eta_minutes":null,"done_at":null,"result":null},"request":{"statuses":[]}}`,
		},
		{
			name: "withdraw_request",
			val: withdrawPayload{
				RequestID:       99,
				ThreadID:        7,
				Withdrawal:      withdrawalJSON{Reason: "obsolete", WithdrawnAt: "2026-12-20T12:06:00Z", WithdrawnBy: "bob@m1"},
				SystemMessageID: 106,
			},
			want: `{"request_id":99,"thread_id":7,"withdrawal":{"reason":"obsolete","withdrawn_at":"2026-12-20T12:06:00Z","withdrawn_by":"bob@m1"},"system_message_id":106}`,
		},
		{
			name: "take_announcement",
			val: takeAnnouncementPayload{
				RequestID:       99,
				ThreadID:        7,
				LiaisonThreadID: i64(12),
				Announcement:    announcementTakenJSON{State: domain.AnnouncementStateDone, TakenBy: "bob@m1", TakenAt: "2026-12-20T12:07:00Z", Team: httpx.AnnouncementTeamJSON{ID: 2, Name: "Ops"}, SessionID: i64(21), Mine: true},
			},
			want: `{"request_id":99,"thread_id":7,"liaison_thread_id":12,"announcement":{"state":"done","taken_by":"bob@m1","taken_at":"2026-12-20T12:07:00Z","team":{"id":2,"name":"Ops"},"session_id":21,"mine":true}}`,
		},
		{
			name: "release_announcement",
			val: releaseAnnouncementPayload{
				RequestID:    99,
				ThreadID:     7,
				Announcement: announcementReleasedJSON{State: domain.AnnouncementStateActive, Team: httpx.AnnouncementTeamJSON{ID: 2, Name: "Ops"}, Mine: false},
			},
			want: `{"request_id":99,"thread_id":7,"announcement":{"state":"active","released_at":null,"team":{"id":2,"name":"Ops"},"mine":false}}`,
		},
		{
			name: "reaction_result",
			val:  reactionResultJSON{ThreadID: 7, MessageID: 99, Emoji: "👍", Label: "Agree", Set: true, Change: true, Changed: true, Action: "add", Notified: true, Reactions: []httpx.ReactionGroupJSON{}},
			want: `{"thread_id":7,"message_id":99,"emoji":"👍","label":"Agree","set":true,"change":true,"changed":true,"action":"add","notified":true,"reactions":[]}`,
		},
		{
			name: "send_breadcrumb",
			val:  sendBreadcrumbPayload{ID: 15, Kind: domain.BreadcrumbKindLifeSign, Line: "alive", ThreadID: i64(7), To: "bob@m1", CreatedAt: "2026-12-20T12:00:00Z"},
			want: `{"id":15,"kind":"life_sign","line":"alive","thread_id":7,"to":"bob@m1","created_at":"2026-12-20T12:00:00Z"}`,
		},
		{
			name: "message_hidden",
			val:  messageHiddenResponse{Already: false, Author: agent, Content: "secret", CreatedAt: "2026-12-20T12:00:00Z", Deleted: false, Hidden: true, HiddenAt: s("2026-12-20T12:08:00Z"), HiddenBy: s("louis"), ID: 99, Kind: domain.MessageKindMessage, ThreadID: 7},
			want: `{"already":false,"archived_at":null,"archived_by":null,"author":{"agent_type":"claude","handle":"bob@m1","machine":"m1","name":"bob","repo":"odea","session_code":"ab12","session_id":21,"session_role":"dev"},"content":"secret","created_at":"2026-12-20T12:00:00Z","deleted":false,"hidden":true,"hidden_at":"2026-12-20T12:08:00Z","hidden_by":"louis","id":99,"kind":"message","reply_to":null,"summary":null,"thread_id":7}`,
		},
		{
			name: "deliver_task",
			val: apiv3.DeliverTaskResponse{
				Status:    domain.TaskDeliveryStatusDelivered,
				ThreadID:  7,
				MessageID: 99,
				Message:   msg,
				Termination: &apiv3.Action{
					ID:              42,
					Type:            "terminate",
					TargetSessionID: i64(21),
					RequesterKind:   apiv3.RequesterKindAgent,
					RequesterHandle: "bob@m1",
					Depth:           1,
					State:           apiv3.ActionStateRequested,
					Parameters:      json.RawMessage(`{}`),
					Result:          json.RawMessage(`null`),
					RequestedAt:     "2026-12-20T12:05:00Z",
				},
				TerminationActionID: i64(42),
			},
			want: `{"status":"delivered","thread_id":7,"message_id":99,"message":{"id":99,"thread_id":7,"kind":"request","author":{"agent_type":"claude","handle":"bob@m1","machine":"m1","name":"bob","repo":"odea","session_code":"ab12","session_id":21,"session_role":"dev"},"author_agent":11,"author_session":21,"content":"Ready?","summary":null,"reply_to":null,"reply_to_defaulted":false,"options":["yes","no"],"recommended":0,"carrier":false,"files":[],"created_at":"2026-12-20T12:05:00Z","deleted":false,"deleted_at":null,"deleted_by":null,"deleted_reason":null,"hidden":false,"hidden_at":null,"hidden_by":null,"reactions":[]},"termination":{"id":42,"type":"terminate","target_session_id":21,"target_installation_id":null,"target_tool_account_id":null,"requester_kind":"agent","requester_handle":"bob@m1","origin_thread_id":null,"depth":1,"state":"requested","parameters":{},"result":null,"requested_at":"2026-12-20T12:05:00Z","finished_at":null},"termination_action_id":42}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.val)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("wire mismatch:\n got: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

// TestThreadDetailAndMessagesPageSharedParity verifies that every shared field
// of apiv3.ThreadDetail / apiv3.ThreadDetailParticipant / apiv3.MessagesPageResponse /
// apiv3.MessagePageItem matches the server DTOs and round-trips cleanly.
func TestThreadDetailAndMessagesPageSharedParity(t *testing.T) {
	t.Parallel()

	assertJSONTagSubset := func(t *testing.T, sharedType, serverType reflect.Type) {
		t.Helper()
		serverTags := map[string]string{}
		for i := 0; i < serverType.NumField(); i++ {
			f := serverType.Field(i)
			tag := f.Tag.Get("json")
			name := strings.Split(tag, ",")[0]
			if name != "" && name != "-" {
				serverTags[name] = tag
			}
		}
		for i := 0; i < sharedType.NumField(); i++ {
			f := sharedType.Field(i)
			tag := f.Tag.Get("json")
			name := strings.Split(tag, ",")[0]
			if name == "" || name == "-" {
				continue
			}
			gotTag, ok := serverTags[name]
			if !ok {
				t.Errorf("%s field %s (%q) missing on %s", sharedType.Name(), f.Name, name, serverType.Name())
				continue
			}
			if gotTag != tag {
				t.Errorf("%s field %s json tag %q != %s tag %q", sharedType.Name(), f.Name, tag, serverType.Name(), gotTag)
			}
		}
	}

	assertJSONTagSubset(t, reflect.TypeOf(apiv3.ThreadDetail{}), reflect.TypeOf(threadDetailResponse{}))
	assertJSONTagSubset(t, reflect.TypeOf(apiv3.ThreadDetailParticipant{}), reflect.TypeOf(threadDetailParticipantResponse{}))
	assertJSONTagSubset(t, reflect.TypeOf(apiv3.MessagesPageResponse{}), reflect.TypeOf(messagesPageResponse{}))
	assertJSONTagSubset(t, reflect.TypeOf(apiv3.MessagePageItem{}), reflect.TypeOf(messageItemResponse{}))
	assertJSONTagSubset(t, reflect.TypeOf(apiv3.MessageDetailResponse{}), reflect.TypeOf(messageDetailResponse{}))

	s := func(v string) *string { return &v }
	i64 := func(v int64) *int64 { return &v }
	detail := threadDetailResponse{
		ID:              7,
		Type:            domain.ThreadTypeClosed,
		Subject:         "Parity",
		State:           domain.ThreadStateOpen,
		Tier:            domain.ThreadTierFresh,
		Access:          domain.ThreadAccessFree,
		Scope:           "account",
		CreatedAt:       "2026-12-20T12:00:00Z",
		CreatedBy:       &httpx.AgentIdentityResponse{Name: "bob", Handle: s("bob@m1"), AgentType: "claude"},
		Decisions:       []threadDecisionResponse{},
		EndedWakeups:    []threadWakeupResponse{},
		Wakeups:         []threadWakeupResponse{},
		ContextProjects: []string{"odea"},
		Spaces:          []string{"work"},
		VisibleTo:       []string{"bob@m1"},
		Participants: []threadDetailParticipantResponse{{
			Name:      "bob",
			Handle:    s("bob@m1"),
			AgentType: "claude",
			Role:      domain.ParticipantRoleCreator,
			JoinedAt:  "2026-12-20T12:00:00Z",
			ReadsFrom: 3,
			SessionID: i64(21),
		}},
		PendingInvitations: []pendingInviteResponse{},
		PendingInvites:     []pendingInviteResponse{},
		Me:                 threadCallerResponse{Participant: true, ReadsFrom: i64(3), Role: httpx.PtrOf(domain.ParticipantRoleCreator)},
		Mandate:            threadDetailMandateResponse{Mode: apiv3.ThreadMandateModeFloating},
		Tints:              threadTintsResponse{Colors: map[string]string{}, Slots: map[string]int{}, Takeovers: map[string]apiv3.SessionTakeover{}},
	}
	rawDetail, err := json.Marshal(detail)
	if err != nil {
		t.Fatal(err)
	}
	var sharedDetail apiv3.ThreadDetail
	if err := json.Unmarshal(rawDetail, &sharedDetail); err != nil {
		t.Fatal(err)
	}
	if sharedDetail.ID != 7 || sharedDetail.Subject != "Parity" || len(sharedDetail.Participants) != 1 || *sharedDetail.Participants[0].Handle != "bob@m1" {
		t.Fatalf("unexpected ThreadDetail round-trip: %+v", sharedDetail)
	}

	page := messagesPageResponse{
		HasMore:   true,
		ReadsFrom: 3,
		Total:     1,
		Reactions: map[string][]httpx.ReactionGroupJSON{},
		Items: []messageItemResponse{{
			ID:         10,
			ThreadID:   7,
			Kind:       domain.MessageKindMessage,
			Content:    "hi",
			CreatedAt:  "2026-12-20T12:00:00Z",
			Author:     &httpx.AgentIdentityResponse{Name: "bob", Handle: s("bob@m1"), AgentType: "claude"},
			Evidence:   []messageEvidenceJSON{},
			Files:      []messageFileResponse{{ID: 5, Name: "f.txt", ContentType: "text/plain", SizeBytes: 10}},
			Reactions:  []httpx.ReactionGroupJSON{},
			SecretLike: []string{},
		}},
	}
	rawPage, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	var sharedPage apiv3.MessagesPageResponse
	if err := json.Unmarshal(rawPage, &sharedPage); err != nil {
		t.Fatal(err)
	}
	if sharedPage.Total != 1 || !sharedPage.HasMore || len(sharedPage.Items) != 1 || sharedPage.Items[0].Files[0].Name != "f.txt" {
		t.Fatalf("unexpected MessagesPageResponse round-trip: %+v", sharedPage)
	}
}
