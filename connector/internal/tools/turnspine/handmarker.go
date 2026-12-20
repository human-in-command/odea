package turnspine

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"
)

// handNonce: the unguessable part of a hand's name (64 random bits). Only the connector
// that handed a batch knows its name, so a text in a message can never name a real hand.
func handNonce() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic("hand name: no randomness available: " + err.Error()) // a name must never be predictable
	}
	return hex.EncodeToString(b)
}

// The marker of a hand: a line at the head of the text handed to a turn, which the
// turn's record echoes — how a message is known to have entered.

var markerRe = regexp.MustCompile(`\[odea-hand:([0-9A-Za-z_-]+) msgs:([0-9A-Za-z_,.-]*)\]`)

// HandMarker (pure): `[odea-hand:<hand> msgs:<id,id>]`.
func HandMarker(hand string, ids []string) string {
	return "[odea-hand:" + hand + " msgs:" + strings.Join(ids, ",") + "]"
}

// HandSeen: a marker found in a turn's record.
type HandSeen struct {
	Hand string
	IDs  []string
}

// MarkersIn (pure): the hands (name → message ids) whose marker the text carries, in
// the order met.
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

// NeutralizeMarkers (pure): a text with the marker's keyword broken, so that nothing
// written in a message can read as a hand marker.
func NeutralizeMarkers(s string) string {
	return strings.ReplaceAll(s, "[odea-hand:", "[odea hand:")
}

// SteerText (pure): the text handed to the running turn — the marker, the batch
// header and the messages.
func SteerText(hand, header string, ids, texts []string) string {
	parts := []string{HandMarker(hand, ids), NeutralizeMarkers(header)}
	for _, t := range texts {
		parts = append(parts, NeutralizeMarkers(t))
	}
	return strings.Join(parts, "\n\n")
}
