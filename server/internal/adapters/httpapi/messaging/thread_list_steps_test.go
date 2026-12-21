package messaging

import (
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"testing"
)

func TestAnnouncementToJSONSteps(t *testing.T) {
	agent, sess, other := int64(5), int64(9), int64(10)
	actor := domain.Actor{UserID: 1, AgentID: agent, SessionID: sess}
	human := httpx.AgentIdentityRow{AgentID: agent, OwnerUserID: 1, AgentType: "human", Handle: "louis@odea"}
	known := map[int64]httpx.AgentIdentityRow{agent: human}

	open := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TeamID: 2}), known, nil)
	if open.State != "open" || open.TakenBy != nil || open.Mine {
		t.Errorf("open: %+v", open)
	}
	mine := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent, TakenBySession: &sess}), known, nil)
	if mine.State != "taken" || !mine.Mine {
		t.Errorf("taken by the caller's session: %+v", mine)
	}
	otherSession := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent, TakenBySession: &other}), known, nil)
	if otherSession.Mine {
		t.Errorf("another session of the same agent must not be mine: %+v", otherSession)
	}
	ownHuman := httpx.AnnouncementToJSON(domain.Actor{UserID: 1}, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent}), known, nil)
	if !ownHuman.Mine {
		t.Errorf("own human agent without a session must be mine: %+v", ownHuman)
	}
	unknown := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent, TakenBySession: &sess}), nil, nil)
	if _, ok := unknown.TakenBy.(httpx.AnnouncementTakenBySession); !ok {
		t.Errorf("unknown taker must be reduced to its session: %+v", unknown)
	}
}

func TestThreadListEntryMode(t *testing.T) {
	cases := []struct {
		name   string
		th     domain.ThreadDetail
		caller bool
		want   string
	}{
		{"participant", domain.ThreadDetail{Scope: "team"}, true, "participant"},
		{"team", domain.ThreadDetail{Scope: "team"}, false, "team"},
		{"free", domain.ThreadDetail{Access: "free"}, false, "free"},
		{"request", domain.ThreadDetail{Access: "invitation"}, false, "request"},
	}
	for _, c := range cases {
		if got := threadListEntryMode(c.th, c.caller); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
