package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"odea/shared/apiv3"
)

const CodeJournalRefused apiv3.RefusalCode = "journal_refused"

type ConductRule string

const (
	ConductRuleQuestionTooThin ConductRule = "question_too_thin"
	ConductRuleOpenQuestion    ConductRule = "open_question"
	ConductRuleTooLong         ConductRule = "too_long"
	ConductRuleJournal         ConductRule = "journal"
	ConductRuleBurst           ConductRule = "burst"
	ConductRuleGoalStale       ConductRule = "goal_stale"
	ConductRulePinnedDocStale  ConductRule = "pinned_doc_stale"
	ConductRuleOpenRequests    ConductRule = "open_requests"
	ConductRuleStepsStale      ConductRule = "steps_stale"
)

const (
	ConductAckMaxChars         = 400
	ConductAckMaxLines         = 4
	ConductQuestionMinChars    = 80
	ConductJournalHeartbeatGap = 8 * time.Minute
	DefaultJournalThreshold    = 3
	DefaultJournalRefuseAt     = 0
	DefaultLongOverChars       = 1500
	ReactionExcerptMax         = 80
	ReactionBreadcrumbMaxLen   = 200
	ReactionNoReplyFooter      = `No reply expected — end your turn with "Done.".`
)

type ConductConfig struct {
	JournalThreshold int
	JournalRefuseAt  int
	LongOver         int

	GoalReviewRefuseAt int
}

func DefaultConductConfig() ConductConfig {
	return ConductConfig{
		JournalThreshold: DefaultJournalThreshold,
		JournalRefuseAt:  DefaultJournalRefuseAt,
		LongOver:         DefaultLongOverChars,

		GoalReviewRefuseAt: DefaultGoalReviewRefuseAt,
	}
}

type ConductReminder struct {
	Rule ConductRule `json:"rule"`
	Line string      `json:"line"`
	Firm bool        `json:"-"`
}

type ConductAuthor struct {
	AgentID   *int64
	SessionID *int64
}

type ConductRecentMessage struct {
	ID            int64
	Kind          string
	AuthorAgent   *int64
	AuthorSession *int64
	Content       string
	Event         string
	Options       []byte
	ForHuman      bool
	CreatedAt     time.Time
}

func sameConductAuthor(a, b ConductAuthor) bool {
	return sameOptionalInt64(a.AgentID, b.AgentID) && sameOptionalInt64(a.SessionID, b.SessionID)
}

func sameOptionalInt64(a, b *int64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func authorOfRecent(m ConductRecentMessage) ConductAuthor {
	return ConductAuthor{
		AgentID:   m.AuthorAgent,
		SessionID: m.AuthorSession,
	}
}

func IsSpeechMessage(m ConductRecentMessage) bool {
	if m.Kind == MessageKindMessage || m.Kind == MessageKindRequest {
		return true
	}
	return m.Event == "work_feedback"
}

func IsQuestionMessage(m ConductRecentMessage) bool {
	return m.Kind == MessageKindRequest && (len(m.Options) > 0 || m.ForHuman)
}

func IsShortAck(m ConductRecentMessage) bool {
	if m.Kind != "" && m.Kind != MessageKindMessage {
		return false
	}
	text := strings.TrimSpace(m.Content)
	if text == "" || utf8.RuneCountInString(text) > ConductAckMaxChars {
		return false
	}
	nonEmpty := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			nonEmpty++
		}
	}
	return nonEmpty <= ConductAckMaxLines
}

var (
	reCodeFence  = regexp.MustCompile("```[^\\n]*")
	reHeading    = regexp.MustCompile(`^\s*#{1,6}\s+`)
	reQuote      = regexp.MustCompile(`^\s*>\s?`)
	reBullet     = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)
	reLink       = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	reInlineCode = regexp.MustCompile("`([^`]*)`")
	reBoldStar   = regexp.MustCompile(`\*\*(\S(?:.*?\S)?)\*\*`)
	reBoldUnder  = regexp.MustCompile(`__(\S(?:.*?\S)?)__`)
	reItalic     = regexp.MustCompile(`(^|[^\w*])[*_](\S(?:.*?\S)?)[*_]`)
)

func ReadableText(content string) string {
	raw := strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	raw = reCodeFence.ReplaceAllString(raw, "")
	type lineEntry struct {
		text   string
		bullet bool
	}
	var lines []lineEntry
	for _, line := range strings.Split(raw, "\n") {
		bullet := reBullet.MatchString(line)
		cleaned := reHeading.ReplaceAllString(line, "")
		cleaned = reQuote.ReplaceAllString(cleaned, "")
		cleaned = reBullet.ReplaceAllString(cleaned, "")
		cleaned = strings.TrimSpace(cleaned)
		if cleaned != "" {
			lines = append(lines, lineEntry{text: cleaned, bullet: bullet})
		}
	}
	parts := make([]string, 0, len(lines))
	for i, item := range lines {
		if i > 0 && item.bullet {
			parts = append(parts, "· "+item.text)
		} else {
			parts = append(parts, item.text)
		}
	}
	s := strings.Join(parts, " ")
	s = reLink.ReplaceAllString(s, "$1")
	s = reInlineCode.ReplaceAllString(s, "$1")
	s = reBoldStar.ReplaceAllString(s, "$1")
	s = reBoldUnder.ReplaceAllString(s, "$1")
	s = reItalic.ReplaceAllString(s, "$1$2")
	s = strings.ReplaceAll(strings.ReplaceAll(s, "**", ""), "`", "")
	return strings.Join(strings.Fields(s), " ")
}

func ReactionExcerpt(content string, limit int) string {
	if limit <= 0 {
		limit = ReactionExcerptMax
	}
	text := ReadableText(content)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	if limit <= 1 {
		return "…"
	}
	head := string(runes[:limit-1])
	if strings.Contains(head, " ") && runes[limit-1] != ' ' {
		if idx := strings.LastIndex(head, " "); idx > 0 {
			head = head[:idx]
		}
	}
	head = strings.TrimRight(head, " ,;:—–-")
	return head + "…"
}

func ReactionNotificationLine(who, emoji string, messageID int64, content string) string {
	compose := func(ex string) string {
		quoted := ""
		if ex != "" {
			quoted = fmt.Sprintf(" %q", ex)
		}
		return fmt.Sprintf("%s reacted %s to your message %d%s\n%s", who, emoji, messageID, quoted, ReactionNoReplyFooter)
	}

	ex := ReactionExcerpt(content, ReactionExcerptMax)
	line := compose(ex)
	if utf8.RuneCountInString(line) > ReactionBreadcrumbMaxLen && ex != "" {
		overflow := utf8.RuneCountInString(line) - ReactionBreadcrumbMaxLen
		place := utf8.RuneCountInString(ex) - overflow
		if place > 1 {
			line = compose(ReactionExcerpt(ex, place))
		} else {
			line = compose("")
		}
	}
	if utf8.RuneCountInString(line) > ReactionBreadcrumbMaxLen {
		footerRunes := utf8.RuneCountInString(ReactionNoReplyFooter)
		maxHead := ReactionBreadcrumbMaxLen - footerRunes - 2
		if maxHead < 1 {
			maxHead = 1
		}
		headRunes := []rune(line)
		if len(headRunes) > maxHead {
			headRunes = headRunes[:maxHead]
		}
		line = string(headRunes) + "…\n" + ReactionNoReplyFooter
	}
	return line
}

type RoleHolderSummary = apiv3.RoleHolderSummary

type SessionIgnoredField = apiv3.SessionIgnoredField

type RecipientStatus struct {
	AgentID           int64      `json:"-"`
	Handle            string     `json:"handle"`
	SessionCode       *string    `json:"session_code"`
	State             string     `json:"state"`
	Live              bool       `json:"live"`
	Line              string     `json:"line"`
	SessionsOpen      int        `json:"sessions_open"`
	SessionsListening int        `json:"sessions_listening"`
	LastSeenAt        *time.Time `json:"last_seen_at"`
}

type OpenHumanQuestion struct {
	ID           int64     `json:"id"`
	AuthorHandle string    `json:"author"`
	Summary      string    `json:"summary"`
	Excerpt      string    `json:"excerpt"`
	CreatedAt    time.Time `json:"created_at"`
}

var reSlugInvalid = regexp.MustCompile(`[^a-z0-9-]+`)

var reSlugMultiDash = regexp.MustCompile(`-{2,}`)

func namingSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = reSlugInvalid.ReplaceAllString(s, "-")
	s = reSlugMultiDash.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func NormalizeRepositorySlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	if s == "" {
		return "none"
	}
	return s
}

func DerivedAgentName(agentType, repo string) string {
	toolSlug := namingSlug(ToolAgentSlug(agentType))
	if toolSlug == "" {
		toolSlug = "agent"
	}
	maxBase := 63 - len(toolSlug) - 1
	if maxBase < 0 {
		maxBase = 0
	}
	base := namingSlug(NormalizeRepositorySlug(repo))
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	if base == "" {
		return toolSlug
	}
	return base + "-" + toolSlug
}

func NormalizeRoleKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	decomposed := norm.NFKD.String(trimmed)
	var b strings.Builder
	b.Grow(len(decomposed))
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
