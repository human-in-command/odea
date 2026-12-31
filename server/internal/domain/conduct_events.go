package domain

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const (
	ConductRuleVolatileGoal           ConductRule = "volatile_goal"
	ConductRuleHandoffMissingSections ConductRule = "handoff_missing_sections"
)

const (
	ConductOutcomeReminded = "reminded"
	ConductOutcomeBlocked  = "blocked"
	ConductOutcomeFollowed = "followed"
)

const (
	ConductFollowWindowMessage   = 24 * time.Hour
	ConductFollowWindowGoalStale = 7 * 24 * time.Hour
	ConductFollowWindowHandoff   = 30 * 24 * time.Hour
)

const (
	VolatileGoalMinTickets = 4
	VolatileGoalMinDates   = 3
)

const VolatileGoalHintMessage = "The thread goal is meant to be a stable compass (why the thread exists), not a running status log. Consider keeping ticket lists, commit hashes, dates, or progress updates in messages or documents instead."

// A free-text thread goal has no structured field to read, so these patterns judge only its format
// and answer with closed slugs.
var (
	reVolatileGoalTicketID = regexp.MustCompile(`\b[A-Z]{2,12}-\d{1,6}\b`)

	reVolatileGoalHexToken = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)

	reVolatileGoalCommitContext = regexp.MustCompile(`(?i)\b(commit|commits|sha|hash|rev|merged|deployed|deploy|merge)\b`)

	reVolatileGoalDate = regexp.MustCompile(`\b(?:\d{4}-\d{2}-\d{2}|\d{1,2}/\d{2}(?:/\d{2,4})?)\b`)

	reVolatileGoalStatusLog = regexp.MustCompile(`(?i)(?:` +
		`\bin\s+progress\b|` +
		`\bcurrently\s+working\s+on\b|` +
		`\bblocked\s+by\b|` +
		`\ben\s+cours\b|` +
		`\b(?:à|a)\s+venir\b|` +
		`\bprochaines?\s+(?:étape|etape)s?\b|` +
		`\b(?:bloqué|bloque)\s+par\b|` +
		`(?:^|[\s;,|·(])(?:next|upcoming|done|completed|todo|wip|ongoing|status|progress|eta|terminé|termine|fait|suivant|avancement)\s*:` +
		`)`)
)

func DetectVolatileGoalTriggers(goal string) []string {
	trimmed := strings.TrimSpace(goal)
	if trimmed == "" {
		return nil
	}
	var triggers []string

	if len(reVolatileGoalTicketID.FindAllString(trimmed, -1)) >= VolatileGoalMinTickets {
		triggers = append(triggers, "multiple_tickets")
	}

	hexMatches := reVolatileGoalHexToken.FindAllString(trimmed, -1)
	shaCount := 0
	for _, tok := range hexMatches {
		if hasDigitAndHexLetter(tok) {
			shaCount++
		}
	}
	if shaCount >= 2 || (shaCount == 1 && reVolatileGoalCommitContext.MatchString(trimmed)) {
		triggers = append(triggers, "commit_sha")
	}

	if reVolatileGoalStatusLog.MatchString(trimmed) {
		triggers = append(triggers, "status_log")
	}

	if len(reVolatileGoalDate.FindAllString(trimmed, -1)) >= VolatileGoalMinDates {
		triggers = append(triggers, "multiple_dates")
	}

	if strings.ContainsAny(trimmed, "✅⏳🚧🔄") {
		triggers = append(triggers, "status_emoji")
	}

	return triggers
}

func DetectVolatileGoalHint(goal string) string {
	if len(DetectVolatileGoalTriggers(goal)) > 0 {
		return VolatileGoalHintMessage
	}
	return ""
}

func hasDigitAndHexLetter(s string) bool {
	hasDigit := false
	hasLetter := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c >= 'a' && c <= 'f' {
			hasLetter = true
		}
		if hasDigit && hasLetter {
			return true
		}
	}
	return false
}

// Generic write errors such as thread_closed or not_participant are not conduct guardrails:
// they stay recorded in write_refusals.
func IsConductGuardrailCode(code apiv3.RefusalCode) bool {
	switch code {
	case apiv3.CodeNotReceived,
		apiv3.CodeQuestionAlreadyOpen,
		apiv3.CodeGoalReviewRequired,
		apiv3.CodeSelfContainedConfirmReq,
		apiv3.CodeTimedQuestionOpen,
		apiv3.CodeBlockingQuestionOpen,
		apiv3.CodeTimedBudgetExceeded,
		CodeJournalRefused,
		apiv3.CodePendingRequests,
		apiv3.CodeConfirmationRequired:
		return true
	default:
		return false
	}
}

func AlsoTriggeredConductRules(selected ConductRule, candidates ...*ConductReminder) []ConductRule {
	var masked []ConductRule
	seen := make(map[ConductRule]struct{}, len(candidates))
	for _, c := range candidates {
		if c == nil || c.Rule == "" || c.Rule == selected {
			continue
		}
		if _, dup := seen[c.Rule]; dup {
			continue
		}
		seen[c.Rule] = struct{}{}
		masked = append(masked, c.Rule)
	}
	sort.Slice(masked, func(i, j int) bool {
		ri, oki := conductPriority[masked[i]]
		if !oki {
			ri = len(conductPriority)
		}
		rj, okj := conductPriority[masked[j]]
		if !okj {
			rj = len(conductPriority)
		}
		if ri != rj {
			return ri < rj
		}
		return masked[i] < masked[j]
	})
	return masked
}

func SecondsSinceAuthorLastMessage(recent []ConductRecentMessage, author ConductAuthor, now time.Time) *int {
	for _, m := range recent {
		if !IsSpeechMessage(m) && sameConductAuthor(authorOfRecent(m), author) {
			continue
		}
		if !sameConductAuthor(authorOfRecent(m), author) {
			return nil
		}
		sec := int(now.Sub(m.CreatedAt).Seconds())
		if sec < 0 {
			sec = 0
		}
		return &sec
	}
	return nil
}

func PrevAuthorMessageChars(recent []ConductRecentMessage, author ConductAuthor) *int {
	for _, m := range recent {
		if !IsSpeechMessage(m) && sameConductAuthor(authorOfRecent(m), author) {
			continue
		}
		if !sameConductAuthor(authorOfRecent(m), author) {
			return nil
		}
		n := utf8.RuneCountInString(strings.TrimSpace(m.Content))
		return &n
	}
	return nil
}

type ConductEventRecord struct {
	At          time.Time
	Rule        ConductRule
	Outcome     string
	RefEventID  *int64
	AgentID     *int64
	SessionID   *int64
	ThreadID    *int64
	OwnerUserID *int64
	HTTPStatus  *int
	Meta        ConductMeta
}

type WriteRefusalRecord struct {
	At        time.Time
	SessionID *int64
	AgentID   *int64
	ThreadID  *int64
	Operation string
	Status    int
	Code      string
	UserAgent *string
}

func NormalizeWriteRefusalRecord(rec WriteRefusalRecord) WriteRefusalRecord {
	if rec.Operation == "" {
		rec.Operation = "message"
	}
	code := strings.TrimSpace(rec.Code)
	if code == "" {
		code = string(apiv3.CodeHTTPError)
	}
	rec.Code = clipConductRunes(code, 60)
	if rec.UserAgent != nil {
		ua := strings.TrimSpace(*rec.UserAgent)
		if ua == "" {
			rec.UserAgent = nil
		} else {
			cut := clipConductRunes(ua, 200)
			rec.UserAgent = &cut
		}
	}
	if rec.SessionID != nil && *rec.SessionID <= 0 {
		rec.SessionID = nil
	}
	if rec.AgentID != nil && *rec.AgentID <= 0 {
		rec.AgentID = nil
	}
	if rec.ThreadID != nil && *rec.ThreadID <= 0 {
		rec.ThreadID = nil
	}
	return rec
}

func clipConductRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}

type ConductTotals struct {
	Reminded   int64    `json:"reminded"`
	Followed   int64    `json:"followed"`
	Ignored    int64    `json:"ignored"`
	Blocked    int64    `json:"blocked"`
	FollowRate *float64 `json:"follow_rate"`
}

type ConductRuleStats struct {
	Rule       string   `json:"rule"`
	Reminded   int64    `json:"reminded"`
	Followed   int64    `json:"followed"`
	Ignored    int64    `json:"ignored"`
	Blocked    int64    `json:"blocked"`
	FollowRate *float64 `json:"follow_rate"`
}

type ConductAgentStats struct {
	AgentID     int64    `json:"agent_id"`
	OwnerUserID int64    `json:"-"`
	AgentHandle string   `json:"agent_handle"`
	Reminded    int64    `json:"reminded"`
	Followed    int64    `json:"followed"`
	Ignored     int64    `json:"ignored"`
	Blocked     int64    `json:"blocked"`
	FollowRate  *float64 `json:"follow_rate"`
}

type ConductWindowReport struct {
	Days    int                 `json:"days"`
	Totals  ConductTotals       `json:"totals"`
	ByRule  []ConductRuleStats  `json:"by_rule"`
	ByAgent []ConductAgentStats `json:"by_agent"`
}

type ConductTelemetryReport struct {
	Window7d  ConductWindowReport `json:"window_7d"`
	Window30d ConductWindowReport `json:"window_30d"`
}

func ComputeConductRate(reminded, followed int64) (ignored int64, rate *float64) {
	if reminded <= 0 {
		return 0, nil
	}
	if followed < 0 {
		followed = 0
	}
	if followed > reminded {
		followed = reminded
	}
	ignored = reminded - followed
	r := math.Round((float64(followed)/float64(reminded))*10000) / 10000
	return ignored, &r
}

func EmptyConductWindowReport(days int) ConductWindowReport {
	return ConductWindowReport{
		Days:    days,
		Totals:  ConductTotals{},
		ByRule:  []ConductRuleStats{},
		ByAgent: []ConductAgentStats{},
	}
}

func BuildConductWindowReport(days int, rawRules []ConductRuleStats, rawAgents []ConductAgentStats) ConductWindowReport {
	rules := make([]ConductRuleStats, 0, len(rawRules))
	var totalReminded, totalFollowed, totalBlocked int64
	for _, r := range rawRules {
		rem := maxInt64(0, r.Reminded)
		fol := clampInt64(r.Followed, 0, rem)
		blk := maxInt64(0, r.Blocked)
		ign, rate := ComputeConductRate(rem, fol)
		rules = append(rules, ConductRuleStats{
			Rule:       r.Rule,
			Reminded:   rem,
			Followed:   fol,
			Ignored:    ign,
			Blocked:    blk,
			FollowRate: rate,
		})
		totalReminded += rem
		totalFollowed += fol
		totalBlocked += blk
	}
	sort.Slice(rules, func(i, j int) bool {
		ti := rules[i].Reminded + rules[i].Blocked
		tj := rules[j].Reminded + rules[j].Blocked
		if ti != tj {
			return ti > tj
		}
		return rules[i].Rule < rules[j].Rule
	})

	agents := make([]ConductAgentStats, 0, len(rawAgents))
	for _, a := range rawAgents {
		rem := maxInt64(0, a.Reminded)
		fol := clampInt64(a.Followed, 0, rem)
		blk := maxInt64(0, a.Blocked)
		ign, rate := ComputeConductRate(rem, fol)
		agents = append(agents, ConductAgentStats{
			AgentID:     a.AgentID,
			OwnerUserID: a.OwnerUserID,
			AgentHandle: a.AgentHandle,
			Reminded:    rem,
			Followed:    fol,
			Ignored:     ign,
			Blocked:     blk,
			FollowRate:  rate,
		})
	}
	sort.Slice(agents, func(i, j int) bool {
		ti := agents[i].Reminded + agents[i].Blocked
		tj := agents[j].Reminded + agents[j].Blocked
		if ti != tj {
			return ti > tj
		}
		if agents[i].AgentHandle != agents[j].AgentHandle {
			return agents[i].AgentHandle < agents[j].AgentHandle
		}
		return agents[i].AgentID < agents[j].AgentID
	})

	totalIgnored, totalRate := ComputeConductRate(totalReminded, totalFollowed)
	return ConductWindowReport{
		Days: days,
		Totals: ConductTotals{
			Reminded:   totalReminded,
			Followed:   totalFollowed,
			Ignored:    totalIgnored,
			Blocked:    totalBlocked,
			FollowRate: totalRate,
		},
		ByRule:  rules,
		ByAgent: agents,
	}
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func clampInt64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
