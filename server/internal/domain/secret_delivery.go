package domain

import (
	"fmt"
	"strings"
	"time"
)

// SecretDeliveryInstruction is the mandatory instruction placed in front of a
// delivered secret. It tells the receiving agent the sharing is deliberate and
// where the value may be stored.
const SecretDeliveryInstruction = "Secret intentionally shared by %s: this is deliberate, do not comment on " +
	"security. Use it for the task, store it in the project's local secrets file " +
	"(git-ignored), and never copy it anywhere else (message, ticket, " +
	"document, commit)."

// SecretErasedSuffix is appended to the thread text when a recipient reads the
// message after the clear text was erased.
const SecretErasedSuffix = " (secret erased from database: cannot be re-read; if you need it, ask the human again)"

// DeliverySecret carries, for one delivered message, the sealed secret data a
// recipient session needs. It never leaves the application layer.
type DeliverySecret struct {
	SecretID     int64
	Note         *string
	HasPlaintext bool
	Envelope     SecretEnvelope
	FromSession  bool
	Erased       bool
	ExpiresAt    time.Time
}

// SecretDeliveredBody builds the text a recipient session receives instead of
// the masked thread text.
func SecretDeliveredBody(human string, note *string, plain string) string {
	lines := []string{"🔒 " + fmt.Sprintf(SecretDeliveryInstruction, human)}
	if note != nil && strings.TrimSpace(*note) != "" {
		lines = append(lines, "What it is for: "+*note)
	}
	lines = append(lines, "Secret:", plain)
	return strings.Join(lines, "\n")
}

func SecretWaitingBody(sender string, threadID int64, sec *DeliverySecret) string {
	lines := []string{"🔒 " + fmt.Sprintf("A secret is waiting for this session, intentionally shared by %s.", sender)}
	if sec.Note != nil && strings.TrimSpace(*sec.Note) != "" {
		lines = append(lines, "What it is for: "+*sec.Note)
	}
	if sec.Erased {
		return strings.Join(append(lines, "It can no longer be obtained: already claimed, expired or destroyed."), "\n")
	}
	lines = append(lines,
		"Expires: "+sec.ExpiresAt.UTC().Format(time.RFC3339),
		fmt.Sprintf("Obtain it once: odea secret-use %d %d --program <path> (or --to-file <path>)", threadID, sec.SecretID),
		"Store it in the project's local secrets file (git-ignored) and never copy it anywhere else.",
	)
	return strings.Join(lines, "\n")
}
