package domain

import (
	"testing"
)

func TestMessageWakesHibernatedSession(t *testing.T) {
	const sessionID, agentID = int64(70), int64(7)
	who := SleepingSession{SessionID: sessionID, AgentID: agentID, AgentName: "wake-worker", MachineName: "host-a", Code: "abc12"}
	other := int64(99)
	mine := sessionID
	parentMine := &mine
	parentOther := &other

	cases := []struct {
		name   string
		human  bool
		msg    Message
		parent *int64
		want   bool
	}{
		{name: "human message always wakes", human: true, msg: Message{}, want: true},
		{name: "system message never wakes", msg: Message{Kind: MessageKindSystem}, want: false},
		{name: "untargeted agent message wakes", msg: Message{}, want: true},
		{
			name:   "defaulted reply target to another session is untargeted and wakes",
			msg:    Message{ReplyTo: &other, ReplyToDefaulted: true},
			parent: parentOther,
			want:   true,
		},
		{
			name:   "defaulted reply target to own message is untargeted and wakes",
			msg:    Message{ReplyTo: &mine, ReplyToDefaulted: true},
			parent: parentMine,
			want:   true,
		},
		{
			name: "request addressed to the session wakes it",
			msg:  Message{RequestStatuses: []RequestStatus{{SessionID: &mine}}},
			want: true,
		},
		{
			name: "request addressed to another session does not",
			msg:  Message{RequestStatuses: []RequestStatus{{SessionID: &other}}},
			want: false,
		},
		{
			name: "request addressed to another session with mention wakes it",
			msg:  Message{Content: "cc @wake-worker", RequestStatuses: []RequestStatus{{SessionID: &other}}},
			want: true,
		},
		{
			name: "request addressed to the agent of the session wakes it",
			msg:  Message{RequestStatuses: []RequestStatus{{AgentID: agentID}}},
			want: true,
		},
		{
			name:   "reply to one of its messages wakes it",
			msg:    Message{ReplyTo: &mine},
			parent: parentMine,
			want:   true,
		},
		{
			name:   "reply to another author's message does not",
			msg:    Message{ReplyTo: &other},
			parent: parentOther,
			want:   false,
		},
		{
			name:   "reply to another author's message with mention wakes it",
			msg:    Message{Content: "cc @wake-worker", ReplyTo: &other},
			parent: parentOther,
			want:   true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MessageWakesHibernatedSession(tc.human, tc.msg, who, tc.parent)
			if got != tc.want {
				t.Fatalf("MessageWakesHibernatedSession = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMessageMentionsSession(t *testing.T) {
	who := SleepingSession{AgentName: "wake-worker", MachineName: "host-a", Code: "abc12"}
	cases := []struct {
		text string
		want bool
	}{
		{"ping @wake-worker#abc12 please", true},
		{"ping @wake-worker@host-a#abc12", true},
		{"ping @wake-worker", true},
		{"ping @wake-worker@host-a", true},
		{"ping @wake-worker.", true},
		{"(@wake-worker#abc12)", true},
		{"ping @wake-worker#other", false},
		{"ping @wake-worker@other-host#abc12", false},
		{"ping @wake-worker@other-host", false},
		{"ping @wake-worker-x", false},
		{"ping @wakeworker", false},
		{"ping wake-worker@host-a#abc12 without the at-sign", false},
		{"mail user@wake-worker", false},
		{"no mention here", false},
	}
	for _, tc := range cases {
		if got := MessageMentionsSession(tc.text, who); got != tc.want {
			t.Errorf("MessageMentionsSession(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
	if MessageMentionsSession("@wake-worker", SleepingSession{}) {
		t.Fatal("a session without an agent name must not match any mention")
	}
}
