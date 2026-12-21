// For whom a document or a review deck is — `human` (the human will read
// it) or `agents` (a working note between agents). The agent says it at
// deposit (`--note`, `--for-human`), the server deduces it otherwise, and
// the output says the choice and its reason.
package operations

import (
	"encoding/json"

	"odea/connector/internal/pyjson"
)

type audienceFields struct {
	Audience       jsonStr `json:"audience"`
	AudienceHuman  jsonStr `json:"audience_human"`
	AudienceReason jsonStr `json:"audience_reason"`
}

func decodeAudience(o *pyjson.Object) (audienceFields, bool) {
	if o == nil {
		return audienceFields{}, false
	}
	b, err := json.Marshal(o)
	if err != nil {
		return audienceFields{}, false
	}
	var f audienceFields
	if err := json.Unmarshal(b, &f); err != nil {
		return audienceFields{}, false
	}
	return f, true
}

// askedAudience: the value sent to the server for --note (agents) or
// --for-human (human); nil when the agent says nothing. Both together are
// refused before any send.
func askedAudience(a A, command string) (any, error) {
	if a.Bool("note") && a.Bool("for_human") {
		return nil, usage("--note and --for-human contradict each other",
			command+": --note (a note between agents) or --for-human (the human will read it), not both")
	}
	switch {
	case a.Bool("note"):
		return "agents", nil
	case a.Bool("for_human"):
		return "human", nil
	}
	return nil, nil
}

// humanName: the name of the thread's human, "the human" when the server
// gives none.
func humanName(r *pyjson.Object) string {
	f, ok := decodeAudience(r)
	if ok && f.AudienceHuman.Val != "" {
		return f.AudienceHuman.Val
	}
	return "the human"
}

// forWhom: "for <name>" or "note"; nothing when the response carries no
// recipient (an older server).
func forWhom(f audienceFields, ok bool) string {
	if !ok {
		return ""
	}
	switch f.Audience.Val {
	case "human":
		if f.AudienceHuman.Val != "" {
			return "for " + f.AudienceHuman.Val
		}
		return "for the human"
	case "agents":
		return "note"
	}
	return ""
}

// audienceChoice: "for <name> (they are in the thread; for an agent note:
// --note)" — the server's choice at a deposit or an opening, and its reason.
// Empty when the response carries no recipient.
func audienceChoice(r *pyjson.Object) string {
	f, ok := decodeAudience(r)
	who := forWhom(f, ok)
	if who == "" {
		return ""
	}
	var reason string
	switch f.AudienceReason.Val {
	case "requested":
		reason = "as requested"
	case "human_in_thread":
		reason = "they are in the thread; for an agent note: --note"
	case "no_human":
		reason = "no human in the thread; for the human: --for-human"
	case "to_decide":
		reason = "a review deck to decide is always for them"
	}
	if reason == "" {
		return who
	}
	return who + " (" + reason + ")"
}

// afterChoices: "· for <name> (reason)" at the end of the output of a
// deposit.
func afterChoices(r *pyjson.Object) string {
	if c := audienceChoice(r); c != "" {
		return " · " + c
	}
	return ""
}

// audienceMark: "· for <name>" or "· note" at the end of a list line;
// nothing without a recipient.
func audienceMark(d *pyjson.Object) string {
	f, ok := decodeAudience(d)
	if q := forWhom(f, ok); q != "" {
		return " · " + q
	}
	return ""
}

// audienceFilter: the --notes / --for-human filter of a list. Without
// a filter, everything passes; both together are refused.
func audienceFilter(a A, command string) (string, error) {
	if a.Bool("notes") && a.Bool("for_human") {
		return "", usage("--notes and --for-human contradict each other",
			command+": --notes (notes between agents) or --for-human (what the human will read), not both")
	}
	switch {
	case a.Bool("notes"):
		return "agents", nil
	case a.Bool("for_human"):
		return "human", nil
	}
	return "", nil
}

func audienceGuard(d *pyjson.Object, filter string) bool {
	if filter == "" {
		return true
	}
	f, ok := decodeAudience(d)
	return ok && f.Audience.Val == filter
}
