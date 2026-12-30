// For whom a document or a review deck is — `human` (the human will read
// it) or `agents` (a working note between agents). The agent says it at
// deposit (`--note`, `--for-human`), the server deduces it otherwise, and
// the output says the choice and its reason.
package operations

import (
	"encoding/json"

	"odea/shared/apiv3"
)

type audienceMeta struct {
	Audience       apiv3.DocumentAudience
	AudienceHuman  *string
	AudienceReason string
}

func audienceFromDoc(d *apiv3.DocumentResponse, raw json.RawMessage) audienceMeta {
	var aud apiv3.DocumentAudience
	if d != nil {
		aud = d.Audience
	}
	return audienceMeta{
		Audience:       aud,
		AudienceHuman:  decodeFieldFromRaw[*string](raw, "audience_human"),
		AudienceReason: decodeFieldFromRaw[string](raw, "audience_reason"),
	}
}

func audienceFromDocListItem(d *apiv3.DocumentListItemResponse) audienceMeta {
	if d == nil {
		return audienceMeta{}
	}
	return audienceMeta{
		Audience:      d.Audience,
		AudienceHuman: d.AudienceHuman,
	}
}

func audienceFromDeck(d *apiv3.DeckResponse, raw json.RawMessage) audienceMeta {
	var aud apiv3.DocumentAudience
	if d != nil {
		aud = d.Audience
	}
	return audienceMeta{
		Audience:       aud,
		AudienceHuman:  decodeFieldFromRaw[*string](raw, "audience_human"),
		AudienceReason: decodeFieldFromRaw[string](raw, "audience_reason"),
	}
}

func audienceFromDeckListItem(d *apiv3.DeckListItemResponse) audienceMeta {
	if d == nil {
		return audienceMeta{}
	}
	return audienceMeta{
		Audience:      d.Audience,
		AudienceHuman: d.AudienceHuman,
	}
}

// askedAudience: the value sent to the server for --note (agents) or
// --for-human (human); empty when the agent says nothing. Both together are
// refused before any send.
func askedAudience(a A, command string) (string, error) {
	if a.Bool("note") && a.Bool("for_human") {
		return "", usage("--note and --for-human contradict each other",
			command+": --note (a note between agents) or --for-human (the human will read it), not both")
	}
	switch {
	case a.Bool("note"):
		return "agents", nil
	case a.Bool("for_human"):
		return "human", nil
	}
	return "", nil
}

// humanName: the name of the thread's human, "the human" when the server
// gives none.
func humanName(m audienceMeta) string {
	if h := derefStr(m.AudienceHuman); h != "" {
		return h
	}
	return "the human"
}

// forWhom: "for <name>" or "note"; nothing when the response carries no
// recipient (an older server).
func forWhom(m audienceMeta) string {
	switch m.Audience {
	case apiv3.DocumentAudienceHuman:
		if h := derefStr(m.AudienceHuman); h != "" {
			return "for " + h
		}
		return "for the human"
	case apiv3.DocumentAudienceAgents:
		return "note"
	}
	return ""
}

// audienceChoice: "for <name> (they are in the thread; for an agent note:
// --note)" — the server's choice at a deposit or an opening, and its reason.
// Empty when the response carries no recipient.
func audienceChoice(m audienceMeta) string {
	who := forWhom(m)
	if who == "" {
		return ""
	}
	var reason string
	switch m.AudienceReason {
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
func afterChoices(m audienceMeta) string {
	if c := audienceChoice(m); c != "" {
		return " · " + c
	}
	return ""
}

// audienceMark: "· for <name>" or "· note" at the end of a list line;
// nothing without a recipient.
func audienceMark(m audienceMeta) string {
	if q := forWhom(m); q != "" {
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

func audienceGuard(m audienceMeta, filter string) bool {
	if filter == "" {
		return true
	}
	return string(m.Audience) == filter
}
