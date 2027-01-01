package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestDraftPanelsKeepsOnlyThePanelsNotWrittenYet(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	held := int64(7)
	recent := now.Add(-10 * time.Minute)
	blocks := []Block{
		{Position: 1},
		{Position: 2, Claim: PanelClaim{AnnouncedAt: &now}},
		{Position: 3, Claim: PanelClaim{SessionID: &held, Since: &recent}},
	}
	drafts := DraftPanels(blocks, now)
	if len(drafts) != 2 || drafts[0].Position != 2 || drafts[1].Position != 3 {
		t.Fatalf("drafts = %+v, want the to-write and the writing panels", drafts)
	}
}

func TestDraftInProgressRefusal(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	held := int64(7)
	recent := now.Add(-10 * time.Minute)
	stale := now.Add(-3 * time.Hour)
	writer := func(ActorIdentity) string { return "agent-b" }

	tests := []struct {
		name     string
		blocks   []Block
		wantCode apiv3.RefusalCode
		wantNil  bool
	}{
		{name: "no panel", blocks: []Block{{Position: 1}}, wantNil: true},
		{
			name:     "a panel to write",
			blocks:   []Block{{Position: 2, Claim: PanelClaim{AnnouncedAt: &now}}},
			wantCode: apiv3.CodeDraftInProgress,
		},
		{
			name:     "a panel being written",
			blocks:   []Block{{Position: 3, Claim: PanelClaim{SessionID: &held, Since: &recent}}},
			wantCode: apiv3.CodeDraftInProgress,
		},
		{
			name:    "a claim past its time to live is no longer a draft",
			blocks:  []Block{{Position: 3, Claim: PanelClaim{SessionID: &held, Since: &stale}}},
			wantNil: true,
		},
		{
			name:    "a claim held by an ended session is no longer a draft",
			blocks:  []Block{{Position: 3, Claim: PanelClaim{SessionID: &held, Since: &recent, SessionEnded: true}}},
			wantNil: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref := DraftInProgressRefusal(DraftPanels(tt.blocks, now), now, writer)
			if tt.wantNil {
				if ref != nil {
					t.Fatalf("refusal = %+v, want none", ref)
				}
				return
			}
			if ref == nil || ref.Code != tt.wantCode {
				t.Fatalf("refusal = %+v, want code %q", ref, tt.wantCode)
			}
			if ref.Status != 409 {
				t.Fatalf("status = %d, want 409", ref.Status)
			}
		})
	}
}

func TestDraftInProgressRefusalNamesTheWriterAndTheStatus(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	held := int64(7)
	recent := now.Add(-10 * time.Minute)
	blocks := []Block{
		{Position: 2, Claim: PanelClaim{AnnouncedAt: &now}},
		{Position: 3, Claim: PanelClaim{SessionID: &held, Since: &recent}},
	}
	ref := DraftInProgressRefusal(DraftPanels(blocks, now), now, func(ActorIdentity) string { return "agent-b" })
	panels, ok := ref.Details["panels"].([]openDetails)
	if !ok || len(panels) != 2 {
		t.Fatalf("details = %+v, want two panels", ref.Details)
	}
	if panels[0]["progress"] != string(apiv3.PanelToWrite) || panels[0]["writer"] != nil {
		t.Fatalf("to-write panel = %+v, want progress only", panels[0])
	}
	if panels[1]["progress"] != string(apiv3.PanelWriting) || panels[1]["writer"] != "agent-b" {
		t.Fatalf("writing panel = %+v, want writer agent-b", panels[1])
	}
}

func TestNotDocumentOwnerWarning(t *testing.T) {
	const owner, other = int64(1), int64(2)
	owned := int64(10)
	successor := int64(11)
	other7 := int64(77)
	alive := []SessionChainLink{
		{SessionID: owned, AgentID: owner, Alive: false},
		{SessionID: successor, AgentID: owner, Alive: true},
	}
	ended := []SessionChainLink{
		{SessionID: owned, AgentID: owner, Alive: false},
	}

	tests := []struct {
		name          string
		caller        int64
		callerSession *int64
		chain         []SessionChainLink
		wantWarning   bool
	}{
		{name: "the owner sees none", caller: owner, chain: alive, wantWarning: false},
		{name: "no owner session gives no warning", caller: other, chain: nil, wantWarning: false},
		{name: "a session of the chain sees none", caller: other, callerSession: &successor, chain: alive, wantWarning: false},
		{name: "the owner's session is ended and nothing took over", caller: other, chain: ended, wantWarning: false},
		{name: "another agent while the owner is alive", caller: other, callerSession: &other7, chain: alive, wantWarning: true},
		{name: "another agent while only a successor is alive", caller: other, chain: alive[1:], wantWarning: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			warning, got := NotDocumentOwnerWarning(owner, tt.caller, tt.callerSession, tt.chain)
			if got != tt.wantWarning {
				t.Fatalf("warning = %v (%+v), want %v", got, warning, tt.wantWarning)
			}
			if got && warning.Code != DeckWarningNotDocumentOwner {
				t.Fatalf("code = %q, want %q", warning.Code, DeckWarningNotDocumentOwner)
			}
		})
	}
}
