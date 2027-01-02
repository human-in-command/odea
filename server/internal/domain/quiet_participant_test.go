package domain

import "testing"

func TestWhatCallsAQuietParticipant(t *testing.T) {
	system := func(event, data string, isAimedAtIt bool) QuietMessageFacts {
		return QuietMessageFacts{IsSystem: true, Event: event, EventData: []byte(data), IsAimedAtIt: isAimedAtIt}
	}
	for name, example := range map[string]struct {
		facts QuietMessageFacts
		want  bool
	}{
		"an ordinary message":                   {QuietMessageFacts{IsAimedAtIt: true}, false},
		"a message of the owner":                {QuietMessageFacts{IsFromOwner: true}, true},
		"a request made to it":                  {QuietMessageFacts{IsRequestToIt: true}, true},
		"an answer to its message":              {QuietMessageFacts{IsAnswerToIt: true}, true},
		"a wake-up that rings":                  {system("wake", `{"what":"occurrence","number":2}`, true), true},
		"a wake-up being set":                   {system("wake", `{"what":"set","number":2}`, true), false},
		"a wake-up being stopped":               {system("wake", `{"what":"stop","number":2}`, true), false},
		"someone joining":                       {system("joined", `{}`, true), false},
		"a line without data":                   {system("wake", ``, true), false},
		"the owner's remarks on its document":   {system("document", `{"feedback":true}`, true), true},
		"the owner's remarks on another's work": {system("document", `{"feedback":true}`, false), false},
		"a document being published":            {system("document", `{"action":"ready"}`, true), false},
		"its question left without an answer":   {system("question_expired", `{}`, true), true},
		"a message to nobody, for its seat":     {QuietMessageFacts{IsWokenForSeat: true}, true},
		"a message that a colleague takes":      {QuietMessageFacts{IsWokenForSeat: true, IsLeftToColleague: true}, false},
		"the owner, when a colleague takes it":  {QuietMessageFacts{IsFromOwner: true, IsLeftToColleague: true}, false},
		"a request to it beside a colleague":    {QuietMessageFacts{IsRequestToIt: true, IsLeftToColleague: true}, true},
		"an answer to it beside a colleague":    {QuietMessageFacts{IsAnswerToIt: true, IsLeftToColleague: true}, true},
		"a wake-up that a colleague takes": {QuietMessageFacts{
			IsSystem: true, Event: "wake", EventData: []byte(`{"what":"occurrence","number":2}`), IsAimedAtIt: true, IsLeftToColleague: true,
		}, false},
		"someone joining, for its seat":         {QuietMessageFacts{IsSystem: true, Event: "joined", IsAimedAtIt: true, IsWokenForSeat: true}, true},
		"remarks on another's work, for a seat": {QuietMessageFacts{IsSystem: true, Event: "document", EventData: []byte(`{"feedback":true}`), IsWokenForSeat: true}, false},
		"self wake-up for junior session": {QuietMessageFacts{
			IsSystem: true, Event: "wake", EventData: []byte(`{"what":"occurrence","number":3,"self":true,"target_lineages":[20]}`),
			SessionLineageID: 20, IsAimedAtIt: true, IsWokenForSeat: true, IsLeftToColleague: true,
		}, true},
		"elder facing junior self wake-up": {QuietMessageFacts{
			IsSystem: true, Event: "wake", EventData: []byte(`{"what":"occurrence","number":3,"self":true,"target_lineages":[20]}`),
			SessionLineageID: 10, IsAimedAtIt: true, IsWokenForSeat: true, IsLeftToColleague: false,
		}, false},
		"elder of another seat facing seat desk wake-up": {QuietMessageFacts{
			IsSystem: true, Event: "wake", EventData: []byte(`{"what":"occurrence","number":4,"seats":["desk"],"target_lineages":[10]}`),
			SessionLineageID: 30, IsAimedAtIt: true, IsWokenForSeat: true, IsLeftToColleague: false,
		}, false},
		"elder of targeted seat facing seat desk wake-up": {QuietMessageFacts{
			IsSystem: true, Event: "wake", EventData: []byte(`{"what":"occurrence","number":4,"seats":["desk"],"target_lineages":[10]}`),
			SessionLineageID: 10, IsAimedAtIt: true, IsWokenForSeat: true, IsLeftToColleague: false,
		}, true},
		"junior of targeted seat facing seat desk wake-up": {QuietMessageFacts{
			IsSystem: true, Event: "wake", EventData: []byte(`{"what":"occurrence","number":4,"seats":["desk"],"target_lineages":[10]}`),
			SessionLineageID: 20, IsAimedAtIt: true, IsWokenForSeat: true, IsLeftToColleague: true,
		}, false},
		"chosen junior of targeted seat when elder later returns": {QuietMessageFacts{
			IsSystem: true, Event: "wake", EventData: []byte(`{"what":"occurrence","number":4,"seats":["desk"],"target_lineages":[20]}`),
			SessionLineageID: 20, IsAimedAtIt: true, IsWokenForSeat: true, IsLeftToColleague: true,
		}, true},
	} {
		if got := example.facts.CallsParticipant(); got != example.want {
			t.Errorf("%s calls it = %v, want %v", name, got, example.want)
		}
	}
}
