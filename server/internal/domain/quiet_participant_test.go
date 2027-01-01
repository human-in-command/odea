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
	} {
		if got := example.facts.CallsParticipant(); got != example.want {
			t.Errorf("%s calls it = %v, want %v", name, got, example.want)
		}
	}
}
