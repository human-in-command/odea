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

func humanName(m audienceMeta) string {
	if h := derefStr(m.AudienceHuman); h != "" {
		return h
	}
	return "the human"
}

// Empty when the response carries no recipient: an older server does not send one.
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

func afterChoices(m audienceMeta) string {
	if c := audienceChoice(m); c != "" {
		return " · " + c
	}
	return ""
}

func audienceMark(m audienceMeta) string {
	if q := forWhom(m); q != "" {
		return " · " + q
	}
	return ""
}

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
