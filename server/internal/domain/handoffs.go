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
	HandoffUnreadRescueMax        = time.Hour
)

// The bound is the age since the deadline, not how long the reads have been failing.
func KeepsUnreadHandoff(dueAt, now time.Time) bool {
	return now.Sub(dueAt) <= HandoffUnreadRescueMax
}

const (
	HandoffHeadingRoleAndPosture      = "## My role and posture"
	HandoffHeadingWhenIDelegate       = "## When and how I delegate"
	HandoffHeadingDurableInstructions = "## Durable instructions from the human"
)

var HandoffContinuitySections = []string{
	HandoffHeadingRoleAndPosture,
	HandoffHeadingWhenIDelegate,
	HandoffHeadingDurableInstructions,
}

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

const (
	HandoffEndTerminated = "terminated"
	HandoffEndClosed     = "closed"
	HandoffEndMarked     = "marked"
)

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
	Kind      string
	Title     string
	Version   int
	DateLabel string
}

type HandoffAttachment struct {
	ID           int64
	Name         string
	ContentType  string
	SizeBytes    int64
	MessageID    *int64
	ContentKeyID *string
}

type HandoffThreadInventory struct {
	ID                   int64
	Subject              string
	LastActivityAt       *time.Time
	ActivityLabel        string
	Goal                 string
	GoalStale            bool
	GoalDate             string
	Alone                bool
	Outside              bool
	Participants         []string
	RequestsForMe        []OpenRequestResume
	RequestsFromMe       []HandoffRequestSummary
	Wakeups              []HandoffWakeupSummary
	StalePinnedDocIDs    []int64
	ActiveDocs           []HandoffDocSummary
	Attachments          []HandoffAttachment
	OpenCards            []HandoffCardSummary
	CorrectedCards       []HandoffCardSummary
	Steps                []ThreadStep
	StepsUnread          bool
	RequestsUnread       bool
	OpenCardsUnread      bool
	CorrectedCardsUnread bool
}

type HandoffCardSummary struct {
	MessageID     int64
	To            string
	DateLabel     string
	PromptExcerpt string
}

// Legacy rows render as before: the optional details appear only when at least one of them is known.
type HandoffLaunchedSession struct {
	ActionID        int64
	SessionID       int64
	Role            string
	Code            string
	State           string
	PrimaryThreadID *int64
}

// Pointer fields distinguish omitted (nil) from an explicit empty string, which means the tool default.
type HandoffChoice struct {
	Tool      string
	Model     *string
	Reasoning *string
	Level     string
	Fallback  *LevelFallback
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
	Automatic       bool
	Unread          HandoffUnread
}

// The brief names the parts it could not read, instead of passing them off as absent.
type HandoffUnread struct {
	Threads  bool
	Launched bool
	Original bool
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

// Sent to a predecessor session that Odea cannot terminate directly.
func HandoffLineRelayed(successor string) string {
	start := "Handoff done: "
	end := " took over your threads and requests. You are handed off: stop, do not write in Odea anymore; close the session."
	budget := HandoffBreadcrumbMax - utf8.RuneCountInString(start) - utf8.RuneCountInString(end)
	if budget < 1 {
		budget = 1
	}
	return truncateRunes(start+handoffName(handoffSuccessorName(successor), budget)+end, HandoffBreadcrumbMax)
}

func HandoffLineAbandoned(handoffID int64, reason string) string {
	start := fmt.Sprintf("Handoff #%d abandoned: ", handoffID)
	end := ". You stay in place: continue your work."
	budget := HandoffBreadcrumbMax - utf8.RuneCountInString(start) - utf8.RuneCountInString(end)
	if budget < 1 {
		budget = 1
	}
	return truncateRunes(start+handoffName(reason, budget)+end, HandoffBreadcrumbMax)
}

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

// Empty when no detail is known, so that the line stays strictly identical to the legacy one.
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

func HandoffMissingSectionCount(handoffNote string) int {
	missing := 0
	for _, variants := range handoffContinuitySectionVariants {
		if !handoffContainsAnySection(handoffNote, variants) {
			missing++
		}
	}
	return missing
}
