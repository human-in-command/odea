package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const ExpiredHandoffRescueNote = "Odea emergency relaunch: the predecessor did not deposit a handoff note before the deadline."

func EmergencyHandoffNote(cause UnavailableCause) string {
	return fmt.Sprintf("Odea emergency relaunch: the predecessor was unavailable (%s) and could not deposit a handoff note.", cause.Label())
}

func IsPredecessorHandoffNote(note string) bool {
	note = strings.TrimSpace(note)
	if note == "" || note == ExpiredHandoffRescueNote {
		return false
	}
	for _, cause := range []UnavailableCause{
		"", UnavailableCauseExhausted, UnavailableCauseSuspended, UnavailableCauseLaunchFailures,
		UnavailableCauseNoteExpired, UnavailableCauseTurnCut,
	} {
		if note == EmergencyHandoffNote(cause) {
			return false
		}
	}
	return true
}

func CheckSessionHandoffCreation(sessionID int64, existingState HandoffState) *Refusal {
	switch existingState {
	case HandoffStateDone:
		return Conflict(
			apiv3.CodeHandoffCompleted,
			fmt.Sprintf("Session %d already completed a handoff and a successor has taken over.", sessionID),
			"Stop immediately without acting further; the successor session now owns the work.",
		)
	case HandoffStateHibernated:
		return Conflict(
			apiv3.CodeHandoffInProgress,
			fmt.Sprintf("Session %d already has a hibernated handoff.", sessionID),
			"Wake the hibernated session instead of starting another handoff.",
		)
	case HandoffStateNote, HandoffStateLaunch:
		return Conflict(
			apiv3.CodeHandoffInProgress,
			fmt.Sprintf("Session %d already has an active handoff in progress.", sessionID),
			"Wait for the current handoff to complete or deposit its handoff note.",
		)
	default:
		return nil
	}
}

func HandoffRequiresImmediateEnd(handoffNote string, fallbackCredit, creditSwitch bool) bool {
	return fallbackCredit || creditSwitch || handoffNote == ExpiredHandoffRescueNote
}

// Handoff domain bounds and timing constants.
const (
	HandoffBreadcrumbMax          = 2000
	HandoffInstructionReserve     = 8000
	HandoffNoteMaxBase            = 200000
	HandoffThreadsMax             = 25
	HandoffOutgoingReminderMax    = 3
	HandoffSubjectMax             = 60
	HandoffGoalMax                = 0
	HandoffLastMax                = 0
	HandoffHumanLastMax           = 0
	HandoffMemoryAidMax           = 200
	HandoffLastThreadsMax         = 0
	HandoffLaunchedRoleMax        = 30
	HandoffCitedLaunchedMax       = 8
	HandoffLaunchedListMax        = 20
	HandoffAfterReturn            = 30 * time.Minute
	HandoffSoftEndMax             = 5 * time.Minute
	HandoffDefaultDelayMinutes    = 5
	HandoffDefaultReturnDelayMins = 10.0
	// HandoffUnreadRescueMax: how long past its deadline a handoff is kept
	// while its rescue cannot read.
	HandoffUnreadRescueMax = time.Hour
)

// KeepsUnreadHandoff reports whether an expired handoff whose rescue could not
// read is kept for another pass. The bound is the age since the deadline, not
// how long the reads have been failing.
func KeepsUnreadHandoff(dueAt, now time.Time) bool {
	return now.Sub(dueAt) <= HandoffUnreadRescueMax
}

// Continuity headings expected at the top of a handoff note (advisory only).
const (
	HandoffHeadingRoleAndPosture      = "## My role and posture"
	HandoffHeadingWhenIDelegate       = "## When and how I delegate"
	HandoffHeadingDurableInstructions = "## Durable instructions from the human"
)

// HandoffContinuitySections lists the three canonical English continuity
// headings reported when missing on deposit.
var HandoffContinuitySections = []string{
	HandoffHeadingRoleAndPosture,
	HandoffHeadingWhenIDelegate,
	HandoffHeadingDurableInstructions,
}

// handoffContinuitySectionVariants pairs each canonical English heading with
// its accepted French equivalents (accented, ASCII, and curly apostrophe).
var handoffContinuitySectionVariants = [][]string{
	{
		HandoffHeadingRoleAndPosture,
		"Mon rôle et ma posture",
		"Mon role et ma posture",
	},
	{
		HandoffHeadingWhenIDelegate,
		"Quand et comment je délègue",
		"Quand et comment je delegue",
	},
	{
		HandoffHeadingDurableInstructions,
		"Consignes durables de l'humain",
		"Consignes durables de l’humain",
	},
}

// Handoff end modes recorded on completed handoffs.
const (
	HandoffEndTerminated = "terminated"
	HandoffEndClosed     = "closed"
	HandoffEndMarked     = "marked"
)

// Handoff successor return states.
const (
	HandoffReturnReturned = "returned"
	HandoffReturnExpected = "expected"
	HandoffReturnSilent   = "silent"
)

type HandoffRequestSummary struct {
	ID        int64
	WaitingOn []string
}

type HandoffWakeupSummary struct {
	Number   int
	NextFire string
	Cadence  string
	Text     string
}

type HandoffDocSummary struct {
	ID        int64
	Kind      string // "doc", "note", or "deck"
	Title     string
	Version   int
	DateLabel string // deposit or last-update date, "02/01 15:04" UTC; "" when unknown
}

// HandoffAttachment describes an unarchived file attached to a message or thread,
// rendered verbatim in emergency handoff briefs.
type HandoffAttachment struct {
	ID           int64
	Name         string
	ContentType  string
	SizeBytes    int64
	MessageID    *int64
	ContentKeyID *string
}

// HandoffThreadInventory holds the structured state of an open thread for
// outgoing memory-aid breadcrumbs and successor instructions.
type HandoffThreadInventory struct {
	ID             int64
	Subject        string
	LastActivityAt *time.Time
	ActivityLabel  string
	Goal           string
	GoalStale      bool
	GoalDate       string
	Alone          bool
	// Outside: a guest, a team or another human than the owner reads the thread.
	Outside           bool
	Participants      []string
	RequestsForMe     []OpenRequestResume
	RequestsFromMe    []HandoffRequestSummary
	Wakeups           []HandoffWakeupSummary
	StalePinnedDocIDs []int64
	ActiveDocs        []HandoffDocSummary
	Attachments       []HandoffAttachment
	OpenCards         []HandoffCardSummary
	// CorrectedCards are the cards whose answer the human corrected.
	CorrectedCards []HandoffCardSummary
	Steps          []ThreadStep
	StepsUnread    bool
	RequestsUnread bool
	// OpenCardsUnread and CorrectedCardsUnread: the read of those cards failed.
	OpenCardsUnread      bool
	CorrectedCardsUnread bool
}

// HandoffCardSummary is one open decision card (ask) still waiting for a
// human answer on a taken-over thread.
type HandoffCardSummary struct {
	MessageID     int64
	To            string
	DateLabel     string
	PromptExcerpt string
}

// HandoffLaunchedSession describes a live child session spawned by the predecessor lineage.
// The optional Code, State and PrimaryThreadID details appear in the successor
// line only when at least one of them is known (legacy rows render as before).
type HandoffLaunchedSession struct {
	ActionID        int64
	SessionID       int64
	Role            string
	Code            string
	State           string
	PrimaryThreadID *int64
}

// HandoffChoice captures explicit tool/model/reasoning/level choices made at handoff.
// Pointer fields distinguish omitted (nil) from explicit empty string ("" = tool default).
type HandoffChoice struct {
	Tool      string
	Model     *string
	Reasoning *string
	Level     string
	// Fallback states that Level could not be served; nil when it was.
	Fallback *LevelFallback
}

type HandoffInstructionInput struct {
	Requester       string
	OldSession      string
	HandoffNote     string
	OriginalRole    string
	OriginalBrief   string
	LastKnownNote   string
	LastKnownNoteAt *time.Time
	EmergencyCause  UnavailableCause
	Threads         []HandoffThreadInventory
	Choice          *HandoffChoice
	Launched        []HandoffLaunchedSession
	LaunchedOmitted int
	FallbackCredit  bool
	Automatic       bool // a warm hibernation woken by a message: the brief names no requester
	Unread          HandoffUnread
}

// HandoffUnread says which parts of the brief could not be read, so that the
// brief names them instead of passing them off as absent.
type HandoffUnread struct {
	Threads  bool
	Launched bool
	Original bool // the original role and brief
}

type HandoffReturnStatus struct {
	State      string     `json:"state"`
	ReturnedAt *time.Time `json:"returned_at,omitempty"`
	Deadline   *time.Time `json:"deadline,omitempty"`
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

// TruncateBreadcrumbLine bounds a breadcrumb line to HandoffBreadcrumbMax
// runes, ellipsis included, without splitting a multi-byte UTF-8 sequence.
func TruncateBreadcrumbLine(line string) string {
	if utf8.RuneCountInString(line) <= HandoffBreadcrumbMax {
		return line
	}
	return TruncateRunes(line, HandoffBreadcrumbMax-3) + "..."
}

func handoffName(s string, max int) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		trimmed = "?"
	}
	return truncateRunes(trimmed, max)
}

func formatHandoffMinutes(m float64) string {
	if m == float64(int(m)) {
		return fmt.Sprintf("%d min", int(m))
	}
	return fmt.Sprintf("%g min", m)
}

func formatTokensK(n int) string {
	if n <= 0 {
		return "?"
	}
	return fmt.Sprintf("%d k", (n+500)/1000)
}

func handoffSuccessorName(successor string) string {
	if strings.TrimSpace(successor) == "" {
		return "successor"
	}
	return successor
}

func HandoffEndReason(successor string) string {
	return "handed off to " + handoffSuccessorName(successor)
}

// HandoffLineRelayed builds the final breadcrumb sent to a predecessor session
// that Odea cannot terminate directly.
func HandoffLineRelayed(successor string) string {
	start := "Handoff done: "
	end := " took over your threads and requests. You are handed off: stop, do not write in Odea anymore; close the session."
	budget := HandoffBreadcrumbMax - utf8.RuneCountInString(start) - utf8.RuneCountInString(end)
	if budget < 1 {
		budget = 1
	}
	return truncateRunes(start+handoffName(handoffSuccessorName(successor), budget)+end, HandoffBreadcrumbMax)
}

// HandoffLineAbandoned builds the breadcrumb notifying a predecessor that its
// handoff was abandoned and it remains in place.
func HandoffLineAbandoned(handoffID int64, reason string) string {
	start := fmt.Sprintf("Handoff #%d abandoned: ", handoffID)
	end := ". You stay in place: continue your work."
	budget := HandoffBreadcrumbMax - utf8.RuneCountInString(start) - utf8.RuneCountInString(end)
	if budget < 1 {
		budget = 1
	}
	return truncateRunes(start+handoffName(reason, budget)+end, HandoffBreadcrumbMax)
}

// HandoffLineLateSuccessor builds the breadcrumb sent to a successor that
// declared itself after its handoff was already abandoned.
func HandoffLineLateSuccessor(oldSession string, predecessorEnded bool) string {
	start := "Handoff abandoned before you declared: "
	end := " stays in place, you have nothing to take over: stop."
	if predecessorEnded {
		end = " has ended and nothing was transferred to you: stop."
	}
	budget := HandoffBreadcrumbMax - utf8.RuneCountInString(start) - utf8.RuneCountInString(end)
	if budget < 1 {
		budget = 1
	}
	return truncateRunes(start+handoffName(oldSession, budget)+end, HandoffBreadcrumbMax)
}

// HandoffLineLaunched formats the predecessor's still-alive spawned sessions
// for the successor's prompt header. Returns "" when none are active.
func HandoffLineLaunched(launched []HandoffLaunchedSession, omitted int) string {
	if len(launched) == 0 {
		return ""
	}
	limit := min(len(launched), HandoffCitedLaunchedMax)
	cites := make([]string, 0, limit+1)
	for _, l := range launched[:limit] {
		cite := fmt.Sprintf("#%d", l.ActionID)
		if role := strings.TrimSpace(l.Role); role != "" {
			cite += fmt.Sprintf(` "%s"`, truncateRunes(role, HandoffLaunchedRoleMax))
		}
		if detail := launchedSessionDetail(l); detail != "" {
			cite += " (" + detail + ")"
		}
		cites = append(cites, cite)
	}
	if more := len(launched) - limit + omitted; more > 0 {
		cites = append(cites, fmt.Sprintf("… and %d more", more))
	}
	return "Its spawned sessions still alive, to keep idle while follow-up is possible " +
		"then terminate once the topic is closed " +
		"(odea terminate --action <n>; odea me lists them): " +
		strings.Join(cites, ", ") + "."
}

// launchedSessionDetail renders the live details of a spawned session, empty
// when none is known so the line stays strictly identical to the legacy one.
func launchedSessionDetail(l HandoffLaunchedSession) string {
	var parts []string
	if code := strings.TrimSpace(l.Code); code != "" {
		parts = append(parts, code)
	}
	if state := strings.TrimSpace(l.State); state != "" {
		parts = append(parts, state)
	}
	if l.PrimaryThreadID != nil && *l.PrimaryThreadID > 0 {
		parts = append(parts, fmt.Sprintf("#%d", *l.PrimaryThreadID))
	}
	return strings.Join(parts, ", ")
}

// ClassifyChildSessionState refines a spawned child's base state with live presence.
func ClassifyChildSessionState(baseState string, inTurn bool) string {
	switch baseState {
	case "", "pending", HandoffStateHibernated:
		return baseState
	}
	if inTurn {
		return "working"
	}
	return baseState
}

func handoffContainsSection(text, section string) bool {
	label := strings.TrimSpace(strings.TrimLeft(section, "#"))
	pattern := `(?im)^#{1,3}\s*(?:\d+\s*[.)—–:-]?\s*)?` + regexp.QuoteMeta(label) + `\b`
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	return re.MatchString(text)
}

func handoffContainsAnySection(text string, variants []string) bool {
	for _, v := range variants {
		if handoffContainsSection(text, v) {
			return true
		}
	}
	return false
}

// HandoffMissingSectionCount returns how many of the three required continuity
// headings (accepted in English or French) are missing from handoffNote.
func HandoffMissingSectionCount(handoffNote string) int {
	missing := 0
	for _, variants := range handoffContinuitySectionVariants {
		if !handoffContainsAnySection(handoffNote, variants) {
			missing++
		}
	}
	return missing
}
