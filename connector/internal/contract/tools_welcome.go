package contract

import (
	"encoding/json"
	"io"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

type Watch interface {
	Wait(argv []string, output io.Writer) int
}

// Replaces the generic welcome for tools that need their own (ZCode: no token on the hook shim side, its own idle watch).
// ctx is typed, not any: an unchecked assertion would risk a panic.
type CustomWelcome interface {
	StartWelcome(ctx WelcomeContext, sig Signal, peerPID int, aPID bool, liveWatch bool) RenderedWelcome
}

// Methods are named apart from the Welcome fields they read: a Go type cannot have a field and a method of the same name.
type WelcomeContext interface {
	RootOf(cwd string) string
	Declare(sig Signal, repo string) (json.RawMessage, error)
	Do(method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error)
	// The commande sheet, short outside startup: ZCode once asked for the api sheet (55,000 characters), which its hook cut, so it got nothing.
	WelcomeSheetPath(sid int64, source string) string
	IdentityLine(ident WelcomeIdentity, sid int64, code, role string) string
	Record(message string)
	ValidateSignal(sig Signal) (Signal, error)
	AgoraAddress() string
	BinaryPath() string
	DelivererOf() DelivererWelcome
	// Fits the parts to the tool's cap: beyond it, the short sheet, asked again from Odea at startup only; then a line in its place.
	// The connector's identity line precedes that line, since the server's one leaves with the sheet. Each fallback is logged.
	BoundWelcome(tool, source string, sid int64, identity string, before []string, sheet string, after []string) (string, bool)
	WakeupLines(sig Signal, sid int64, delivered bool, reason string) []string
}

// Two caps on the startup hook's output: characters counted in UTF-16 units (as JavaScript does), and bytes of the JSON string. 0: no known cap.
type WelcomeCap interface {
	WelcomeCap() (characters, bytesRead int)
}

// Characters are UTF-16 units, the length Claude Code and ZCode compare; bytes are those of the JSON string, quotes and escapes included.
func MeasureWelcome(text string) (characters, bytesRead int) {
	for _, r := range text {
		characters += utf16.RuneLen(r)
	}
	return characters, jsonStringLen(text)
}

// jsonStringLen returns the byte length of s encoded as a JSON string with
// ensure_ascii=False (matching pyjson.Dumps(s, -1)): quotes plus escaped
// `"`, `\`, and ASCII control characters below 0x20.
func jsonStringLen(s string) int {
	n := 2
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
		case '"', '\\', '\n', '\r', '\t', '\b', '\f':
			n += 2
		default:
			if r < 0x20 {
				n += 6
			} else {
				n += size
			}
		}
	}
	return n
}

type WelcomeIdentity struct {
	Machine   string
	Repo      string
	AgentType string
	Handle    string
	Name      string
}

type DelivererWelcome interface {
	ServeSignal(sig Signal, peerPID int, aPID bool, resume bool) (string, error)
}

// SessionID is set only with WithSessionID: early returns, before the declaration, have none.
type RenderedWelcome struct {
	Code          int
	Output        string
	Served        bool
	SessionID     int64
	WithSessionID bool
	Short         bool
}
