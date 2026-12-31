package turnspine

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"
)

// Only the connector that handed a batch knows its name: a text in a message can never name a real hand.
func handNonce() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic("hand name: no randomness available: " + err.Error()) // a name must never be predictable
	}
	return hex.EncodeToString(b)
}

// The turn's record echoes the marker: how a message is known to have entered.

var markerRe = regexp.MustCompile(`\[odea-hand:([0-9A-Za-z_-]+) msgs:([0-9A-Za-z_,.-]*)\]`)

func HandMarker(hand string, ids []string) string {
	return "[odea-hand:" + hand + " msgs:" + strings.Join(ids, ",") + "]"
}

type HandSeen struct {
	Hand string
	IDs  []string
}

func MarkersIn(s string) []HandSeen {
	var out []HandSeen
	for _, m := range markerRe.FindAllStringSubmatch(s, -1) {
		h := HandSeen{Hand: m[1]}
		if m[2] != "" {
			h.IDs = strings.Split(m[2], ",")
		}
		out = append(out, h)
	}
	return out
}

// Breaks the marker keyword, so a message's own text never reads as a hand marker.
func NeutralizeMarkers(s string) string {
	return strings.ReplaceAll(s, "[odea-hand:", "[odea hand:")
}

func SteerText(hand, header string, ids, texts []string) string {
	parts := []string{HandMarker(hand, ids), NeutralizeMarkers(header)}
	for _, t := range texts {
		parts = append(parts, NeutralizeMarkers(t))
	}
	return strings.Join(parts, "\n\n")
}
