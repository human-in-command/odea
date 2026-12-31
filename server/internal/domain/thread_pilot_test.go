package domain

import "testing"

func TestWritesAsThreadPilot(t *testing.T) {
	t.Parallel()
	const holder, creator, other, human int64 = 1, 2, 3, 4
	id := func(v int64) *int64 { return &v }
	part := func(agent, session int64) ThreadParticipant {
		return ThreadParticipant{AgentID: agent, SessionID: id(session)}
	}
	writer := func(agent, session int64) ConductAuthor {
		return ConductAuthor{AgentID: id(agent), SessionID: id(session)}
	}
	all := []ThreadParticipant{part(holder, 10), part(creator, 20), part(other, 30)}
	mandated := Thread{CreatedBy: creator, CreatedSession: id(20), MandateHolder: id(holder), MandateSession: id(10)}

	cases := []struct {
		name   string
		th     Thread
		parts  []ThreadParticipant
		writer ConductAuthor
		want   bool
	}{
		{"holder", mandated, all, writer(holder, 10), true},
		{"creator while the holder takes part", mandated, all, writer(creator, 20), false},
		{"other while the holder takes part", mandated, all, writer(other, 30), false},
		{"other session of the holder", mandated, all, writer(holder, 11), false},
		{"creator once the holder is gone", mandated, all[1:], writer(creator, 20), true},
		{"other once the holder is gone", mandated, all[1:], writer(other, 30), false},
		{"writer once holder and creator are gone", mandated, all[2:], writer(other, 30), true},
		{"successor after a handoff", Thread{CreatedBy: creator, MandateHolder: id(holder), MandateSession: id(11)},
			[]ThreadParticipant{part(holder, 11), part(other, 30)}, writer(holder, 11), true},
		{"mandate without session covers the agent", Thread{CreatedBy: creator, MandateHolder: id(holder)},
			all, writer(holder, 12), true},
		{"human creator is passed over", Thread{CreatedBy: human},
			[]ThreadParticipant{{AgentID: human, AgentType: "human"}, part(other, 30)}, writer(other, 30), true},
	}
	for _, tc := range cases {
		if got := WritesAsThreadPilot(tc.th, tc.parts, tc.writer); got != tc.want {
			t.Errorf("%s: WritesAsThreadPilot = %v, want %v", tc.name, got, tc.want)
		}
	}
}
