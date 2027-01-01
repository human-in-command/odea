package structures

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"odea/server/internal/domain"
)

func TestOnlyASignedInOwnerLinksAThread(t *testing.T) {
	const path, body = "/crews/8/threads/daily/link", `{"thread_id":9,"structure_id":5,"version":1,"readers":[],"participants":[],"lost_invitations":0}`
	for name, tc := range map[string]struct {
		actor domain.Actor
		want  int
	}{
		"an agent": {domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}, http.StatusForbidden},
		"a guest":  {domain.Actor{Kind: domain.ActorGateway, UserID: 1}, http.StatusForbidden},
		"nobody":   {domain.Actor{}, http.StatusUnauthorized},
	} {
		if resp := call(&oneStructure{}, tc.actor, http.MethodPost, path, body); resp.Code != tc.want {
			t.Errorf("%s links: %d %s", name, resp.Code, resp.Body)
		}
		if resp := call(&oneStructure{}, tc.actor, http.MethodGet, path+"?thread_id=9", ""); resp.Code != tc.want {
			t.Errorf("%s reads the card: %d %s", name, resp.Code, resp.Body)
		}
	}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	if resp := call(&oneStructure{}, owner, http.MethodGet, path, ""); resp.Code != http.StatusUnprocessableEntity && resp.Code != http.StatusBadRequest {
		t.Errorf("a card without a thread: %d %s", resp.Code, resp.Body)
	}
}

func TestTheCardIsWrittenForTheScreen(t *testing.T) {
	written, err := json.Marshal(threadLinkToJSON(domain.ThreadLinkCard{
		ThreadID: 9, Subject: "Orders", Access: domain.ThreadAccessFree, CrewID: 8, StructureID: 5, Version: 2, Key: "daily",
		Readers: []domain.ThreadLinkReader{
			{ThreadReader: domain.ThreadReader{Party: domain.PlanPartySeat, Seat: "desk"}, SeatName: "Front desk", Entry: domain.PlanParticipantPresent, Sessions: []string{"web@laptop#aaaaa"}},
			{ThreadReader: domain.ThreadReader{Party: domain.PlanPartyOwnerAgents}, Entry: domain.PlanParticipantMayEnter, Sessions: []string{}},
		},
		Participants:    []domain.ThreadLinkParticipant{{ID: 11, Handle: "Visitor", Party: domain.PlanPartyOutside}},
		LostInvitations: 2, Replaced: &domain.ReplacedThread{ID: 4, Subject: "Day to day", Closes: true},
	}))
	if err != nil {
		t.Fatalf("write the card: %v", err)
	}
	const want = `{"thread_id":9,"subject":"Orders","access":"free","crew_id":8,"structure_id":5,"version":2,"key":"daily","readers":[` +
		`{"party":"seat","seat":"desk","seat_name":"Front desk","entry":"present","sessions":["web@laptop#aaaaa"]},` +
		`{"party":"owner_agents","entry":"may_enter","sessions":[]}],"participants":[{"id":11,"handle":"Visitor","party":"outside","foreseen":false}],` +
		`"lost_invitations":2,"replaced_thread":{"id":4,"subject":"Day to day","closes":true}}`
	if string(written) != want {
		t.Errorf("card = %s\nwant   %s", written, want)
	}
	var body linkThreadBody
	if err := json.Unmarshal([]byte(`{"readers":[{"party":"seat","seat":"desk"},{"party":"owner_agents"}]}`), &body); err != nil ||
		!reflect.DeepEqual(body.Readers, []domain.ThreadReader{{Party: domain.PlanPartySeat, Seat: "desk"}, {Party: domain.PlanPartyOwnerAgents}}) {
		t.Errorf("readers sent back = %+v, %v", body.Readers, err)
	}
}
