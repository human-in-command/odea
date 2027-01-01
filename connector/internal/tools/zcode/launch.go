// Holding only, a deliberate decision: a failure is visible, its messages stay in the box and the holding is retried; never another mode.
// No guard against a second process on a conversation (desktop, TUI): a deliberate choice until a problem is proven.
// Conversations opened in the desktop app are not in the table of spawned ones.
package zcode

import (
	"fmt"
	"time"
)

// Without an end event after this delay, the local database is asked: 'not in a turn' puts the messages back in the box.
// Kept above update.MaxTurnsWait (60 s): an installation waiting for turns sees a re-adopted turn like any other.
var adoptionTimeout = setting(90 * time.Second)

const (
	launchedFile        = "zcode-lancees.json"
	enginesFile         = "zcode-moteurs.json"
	enginesFolder       = "zcode-moteurs"
	instructionsFolder  = "zcode-consignes"
	inProgressFolder    = "zcode-encours"
	promptMax           = 100 * 1024 // a command line argument stays under 128 KiB
	failurePause        = 15 * time.Second
	forgetAfter         = 7 * 24 * time.Hour
	resumeHeader        = "Odea messages arrived while you were idle (reply in their thread):"
	engineSocketTimeout = 10 * time.Second

	maxResumeAttempts = 3

	// 'A prompt is already running' means wait, not failure: the engine restarts a retryable cut prompt itself, and a resume landing
	// in its window burned three attempts. Not counted; bounded by maxBusyWait.
	busyPause   = 20 * time.Second
	maxBusyWait = 45 * time.Minute
)

var resumePauses = [maxResumeAttempts]time.Duration{failurePause, time.Minute, 5 * time.Minute}

func resumePause(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	if n > len(resumePauses) {
		n = len(resumePauses)
	}
	return resumePauses[n-1]
}

var zcodeModes = []string{"build", "edit", "plan", "yolo"}

var discardedEnv = []string{"CLAUDECODE", "CLAUDE_CODE_", "CLAUDE_ENV_FILE", "ODEA_SESSION_", "ODEA_OFF",
	"ZCODE_SESSION_ID", "ZCODE_PROJECT_DIR"}

func (z *ZCode) journal(format string, a ...any) {
	if z.Journal != nil {
		z.Journal("zcode : " + fmt.Sprintf(format, a...))
	}
}

type launchedConversation struct {
	Job        string   `json:"job"`
	Key        string   `json:"key,omitempty"`
	Folder     string   `json:"folder"`
	Mode       string   `json:"mode"`
	Model      string   `json:"model,omitempty"`
	Reasoning  string   `json:"reasoning,omitempty"`
	Role       string   `json:"role,omitempty"`
	Ongoing    []string `json:"ongoing,omitempty"`
	Turns      int      `json:"turns"`
	Hold       bool     `json:"hold,omitempty"`
	Terminated bool     `json:"terminated,omitempty"`
	LaunchedAt float64  `json:"launched_at"`
	Action     int64    `json:"action,omitempty"`

	// Persisted: a restart must not resurrect an abandoned conversation.
	Abandoned     bool   `json:"abandoned,omitempty"`
	AbandonReason string `json:"abandon_reason,omitempty"`

	Scopes []string `json:"scopes,omitempty"`

	nextTry        time.Time
	resumeAttempts int
	busySince      time.Time
	refusal        string
	refusals       int
	// FirstInFlight is persisted: a connector resumed mid-first-turn re-adopts the turn of the detached engine.
	FirstInFlight bool `json:"first_in_flight,omitempty"`
	// A FirstInFlight read from disk is lowered only if THAT engine is dead, never on a mere absence of watcher.
	FirstPID   int    `json:"first_pid,omitempty"`
	FirstStart string `json:"first_start,omitempty"`
	// Never persisted: a FirstInFlight read from disk without it dates from a vanished connector; recoverLostFirst settles it.
	followedFirst bool
	firstWarned   bool
}
