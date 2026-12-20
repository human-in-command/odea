// Package words is the only place where the French words of the commands and
// of the texts served to agents meet the English values of the server
// contract. Each domain maps the word used here to the value on the wire; a
// word a domain does not list is the same on both sides.
package words

// Domains of values, named after what they describe.
const (
	Inventory = "inventory state"
	Window    = "quota window"

	RepositorySource   = "repository source"
	EndMode            = "end mode"
	EndKey             = "end key"
	PermissionDecision = "permission decision"
	ReconnectStep      = "reconnect step"
	NameState          = "installation name state"
)

var domains = map[string]map[string]string{
	Inventory: {"detecte": "detected", "confirme": "confirmed", "exclu": "excluded"},
	Window:    {"semaine": "week"},

	RepositorySource:   {"racine": "root"},
	EndMode:            {"hors_lancement": "outside_launch", "lancement": "launch"},
	EndKey:             {"cle": "key", "lancement": "launch"},
	PermissionDecision: {"autoriser": "allow", "refuser": "deny"},
	ReconnectStep: {"demande": "request", "lien": "link", "fait": "done", "echoue": "failed",
		"annule": "cancelled", "expire": "expired"},
	NameState: {"libre": "free", "existe": "exists", "liee": "linked", "retiree": "retired"},
}

// Wire returns the value to send for a word typed or kept here. Anything that
// is not a listed word is returned as it is.
func Wire(domain string, v any) any {
	if s, ok := v.(string); ok {
		if w, ok := domains[domain][s]; ok {
			return w
		}
	}
	return v
}

// Local returns the word to show or keep for a value read from the server.
// Anything that is not a listed value is returned as it is.
func Local(domain string, v any) any {
	if s, ok := v.(string); ok {
		for word, w := range domains[domain] {
			if w == s {
				return word
			}
		}
	}
	return v
}
