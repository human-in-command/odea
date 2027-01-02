package domain

import (
	"errors"
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestARequestToASeatGoesToOneOfItsSessionsHere(t *testing.T) {
	since := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	seated := map[SeatKey][]SeatedSession{
		"desk": {
			{SessionID: 1, OpenRequests: 2, Since: since},
			{SessionID: 2, Since: since.Add(time.Hour)},
			{SessionID: 3, Since: since},
			{SessionID: 4, Since: since.Add(-time.Hour)},
			{SessionID: 5, IsAway: true, Since: since.Add(-2 * time.Hour)},
			{SessionID: 6, IsStopping: true, Since: since.Add(-3 * time.Hour)},
		},
		"lead": {{SessionID: 7, Since: since}},
	}
	for name, tried := range map[string]struct {
		seat    SeatKey
		party   PlanParty
		present []int64
		writer  int64
		answers int64
		want    int64
		code    apiv3.RefusalCode
	}{
		"the fewest open requests, then the oldest": {"desk", PlanPartyOwnerAgents, []int64{1, 2, 3}, 0, 0, 3, ""},
		"awake younger over hibernated elder":       {"desk", PlanPartyOwnerAgents, []int64{2, 5}, 0, 0, 2, ""},
		"non-stopping younger over stopping elder":  {"desk", PlanPartyOwnerAgents, []int64{1, 6}, 0, 0, 1, ""},
		"a colleague out of the thread":             {"desk", PlanPartyOwnerAgents, []int64{1}, 0, 0, 1, ""},
		"an answer stays with who wrote":            {"desk", PlanPartyOwnerAgents, []int64{1, 2, 3}, 0, 1, 1, ""},
		"an answer to someone out of the thread":    {"desk", PlanPartyOwnerAgents, []int64{1, 2}, 0, 3, 2, ""},
		"a colleague of the writer":                 {"desk", PlanPartyOwnerAgents, []int64{1, 3}, 3, 3, 1, ""},
		"the writer alone in its seat":              {"desk", PlanPartyOwnerAgents, []int64{3}, 3, 0, 0, apiv3.CodeSelfTarget},
		"nobody of the seat here":                   {"desk", PlanPartyOwnerAgents, []int64{7}, 0, 0, 0, apiv3.CodeUnreadableAddress},
		"a closed seat, for the owner's agents":     {"lead", PlanPartyOwnerAgents, []int64{7}, 0, 0, 7, ""},
		"an open seat, for the outside":             {"desk", PlanPartyOutside, []int64{2}, 0, 0, 2, ""},
		"a closed seat, for the outside":            {"lead", PlanPartyOutside, []int64{7}, 0, 0, 0, apiv3.CodeUnreadableAddress},
		"an unknown seat, for the outside":          {"gone", PlanPartyOutside, []int64{7}, 0, 0, 0, apiv3.CodeUnreadableAddress},
		"an unknown seat, for the owner's agents":   {"gone", PlanPartyOwnerAgents, []int64{7}, 0, 0, 0, apiv3.CodeUnknownAgent},
	} {
		opener := addressedOpener(tried.seat, seated)
		opener.SessionID = tried.writer
		receiver, err := opener.ReceiverHere(SeatRequest{Address: SeatAddress(9, tried.seat), Party: tried.party, Present: tried.present, AnsweredSession: tried.answers})
		var refusal *Refusal
		errors.As(err, &refusal)
		if receiver.SessionID != tried.want || (refusal == nil) != (tried.code == "") || (refusal != nil && refusal.Code != tried.code) {
			t.Errorf("%s: session %d, %v, want %d %s", name, receiver.SessionID, err, tried.want, tried.code)
		}
	}
}

func TestARequestToEveryoneSparesTheColleaguesOfASeat(t *testing.T) {
	since := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	seated := map[SeatKey][]SeatedSession{
		"desk": {
			{SessionID: 1, OpenRequests: 1, Since: since},
			{SessionID: 2, Since: since.Add(time.Hour)},
			{SessionID: 3, Since: since.Add(2 * time.Hour)},
			{SessionID: 4, IsAway: true, Since: since.Add(-time.Hour)},
			{SessionID: 5, IsStopping: true, Since: since.Add(-2 * time.Hour)},
		},
		"lead": {{SessionID: 7, Since: since}},
	}
	for name, tried := range map[string]struct {
		present []int64
		writer  int64
		answers int64
		want    []int64
	}{
		"from outside the seat":               {[]int64{1, 2, 7}, 0, 0, []int64{1}},
		"an answer to the busiest":            {[]int64{1, 2, 7}, 0, 1, []int64{2}},
		"from a session of it":                {[]int64{1, 2, 3}, 2, 0, []int64{1}},
		"awake younger over hibernated elder": {[]int64{2, 4, 7}, 0, 0, []int64{4}},
		"non-stopping over stopping elder":    {[]int64{1, 5, 7}, 0, 0, []int64{5}},
		"one session of each seat":            {[]int64{2, 7}, 0, 0, nil},
		"the writer and a colleague":          {[]int64{1, 2}, 1, 0, nil},
	} {
		opener := addressedOpener("", seated)
		opener.SessionID = tried.writer
		if got := opener.SessionsToSpare(tried.present, tried.answers); !slices.Equal(got, tried.want) {
			t.Errorf("%s: spared %v, want %v", name, got, tried.want)
		}
	}
}
