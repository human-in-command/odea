package domain

import (
	"math"
	"regexp"
	"sort"
	"time"

	"odea/shared/apiv3"
)

// Outcomes of a command an agent ran. A refusal is Odea doing its work (a
// guardrail, a missing right) and is no failure.
const (
	CommandOutcomeOK      = "ok"
	CommandOutcomeRefused = "refused"
	CommandOutcomeError   = "error"

	// MaxCommandUsageBatch is the number of totals accepted in one request.
	MaxCommandUsageBatch = 500

	maxCommandUses      = 100_000
	maxCommandLeMS      = 600_000
	commandTopErrors    = 3
	commandErrorUnnamed = "other"
	// maxCommandErrorLen is what the stored error column takes.
	maxCommandErrorLen = 64
)

var commandSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// CommandUsageTotal is a total reported by a connector. SessionID only serves
// to find the agent.
type CommandUsageTotal struct {
	SessionID int64
	Command   string
	Outcome   string
	Error     string
	LeMS      int
	Uses      int64
}

// NormalizeCommandUsage keeps the totals that can be stored: names that are
// plain slugs (never a free text), a known outcome, bounded numbers. A total
// whose usage reason is not of the closed list is refused.
func NormalizeCommandUsage(in []CommandUsageTotal) []CommandUsageTotal {
	out := make([]CommandUsageTotal, 0, min(len(in), MaxCommandUsageBatch))
	for _, t := range in {
		if len(out) == MaxCommandUsageBatch {
			break
		}
		if !commandSlugRE.MatchString(t.Command) || t.Uses <= 0 || t.LeMS <= 0 {
			continue
		}
		switch t.Outcome {
		case CommandOutcomeOK:
			t.Error = ""
		case CommandOutcomeRefused, CommandOutcomeError:
			slug, ok := storedCommandError(t.Error)
			if !ok {
				continue
			}
			t.Error = slug
		default:
			continue
		}
		t.SessionID = maxInt64(0, t.SessionID)
		t.Uses = clampInt64(t.Uses, 1, maxCommandUses)
		t.LeMS = int(clampInt64(int64(t.LeMS), 1, maxCommandLeMS))
		out = append(out, t)
	}
	return out
}

// storedCommandError is the slug stored for an error, and false to refuse the
// total: a usage slug with an unknown reason or a malformed name.
func storedCommandError(slug string) (string, bool) {
	reason, name, named, claimed := apiv3.SplitUsageSlug(slug)
	switch {
	case claimed:
		return slug, reason.Valid() && len(slug) <= maxCommandErrorLen && (!named || commandSlugRE.MatchString(name))
	case commandSlugRE.MatchString(slug):
		return slug, true
	}
	return commandErrorUnnamed, true
}

// CommandUsageSince returns the first day of a window of `days` days that ends
// today (UTC).
func CommandUsageSince(now time.Time, days int) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d-days+1, 0, 0, 0, 0, time.UTC)
}

// CommandUsageCount is a stored total of a window, for one command.
type CommandUsageCount struct {
	Command string
	Outcome string
	Error   string
	LeMS    int
	Uses    int64
}

// CommandAgentCount is a stored total of a window, for one agent.
type CommandAgentCount struct {
	AgentID     int64
	OwnerUserID int64
	AgentHandle string
	Outcome     string
	Uses        int64
}

// CommandUsageTotals counts uses by outcome. FailureRate is the share of
// errors (nil without any use); refusals do not raise it.
type CommandUsageTotals struct {
	Uses        int64    `json:"uses"`
	Refused     int64    `json:"refused"`
	Errors      int64    `json:"errors"`
	FailureRate *float64 `json:"failure_rate"`
}

func (t *CommandUsageTotals) add(outcome string, uses int64) {
	t.Uses += uses
	switch outcome {
	case CommandOutcomeRefused:
		t.Refused += uses
	case CommandOutcomeError:
		t.Errors += uses
	}
}

func (t *CommandUsageTotals) computeRate() {
	if t.Uses > 0 {
		r := math.Round(float64(t.Errors)/float64(t.Uses)*10000) / 10000
		t.FailureRate = &r
	}
}

// CommandError is an error of a command and how often it came.
type CommandError struct {
	Error string `json:"error"`
	Uses  int64  `json:"uses"`
}

// CommandUsageReason is why a command was refused before it was sent, the
// option or argument it was about ("" without one), and how often.
type CommandUsageReason struct {
	Reason apiv3.UsageReason `json:"reason"`
	Name   string            `json:"name"`
	Uses   int64             `json:"uses"`
}

// CommandStats is one command over a window. The durations are those of the
// runs that worked, as upper bounds of their class (nil without any).
type CommandStats struct {
	Command string `json:"command"`
	CommandUsageTotals
	TopErrors []CommandError `json:"top_errors"`
	// UsageReasons details the "usage" error: the whole list.
	UsageReasons []CommandUsageReason `json:"usage_reasons"`
	P50MS        *int                 `json:"p50_ms"`
	P95MS        *int                 `json:"p95_ms"`
}

// CommandAgentStats is one agent over a window.
type CommandAgentStats struct {
	AgentID     int64  `json:"agent_id"`
	OwnerUserID int64  `json:"-"`
	AgentHandle string `json:"agent_handle"`
	CommandUsageTotals
}

// CommandUsageWindow is the use of the odea command over a window.
type CommandUsageWindow struct {
	Days      int                 `json:"days"`
	Totals    CommandUsageTotals  `json:"totals"`
	ByCommand []CommandStats      `json:"by_command"`
	ByAgent   []CommandAgentStats `json:"by_agent"`
}

// CommandUsageReport is the `commands` block of
// GET /api/v3/admin/telemetry/functional.
type CommandUsageReport struct {
	Window7d  CommandUsageWindow `json:"window_7d"`
	Window30d CommandUsageWindow `json:"window_30d"`
}

// durationQuantile returns the smallest class bound that covers the share q of
// the runs, or nil without any run.
func durationQuantile(byBound map[int]int64, q float64) *int {
	bounds := make([]int, 0, len(byBound))
	var total int64
	for b, n := range byBound {
		bounds = append(bounds, b)
		total += n
	}
	sort.Ints(bounds)
	var seen int64
	for _, b := range bounds {
		seen += byBound[b]
		if float64(seen) >= q*float64(total) {
			found := b
			return &found
		}
	}
	return nil
}

func topCommandErrors(byError map[string]int64) []CommandError {
	out := make([]CommandError, 0, len(byError))
	for e, n := range byError {
		out = append(out, CommandError{e, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Uses != out[j].Uses {
			return out[i].Uses > out[j].Uses
		}
		return out[i].Error < out[j].Error
	})
	return out[:min(len(out), commandTopErrors)]
}

type usageCause struct {
	reason apiv3.UsageReason
	name   string
}

func commandUsageReasons(byCause map[usageCause]int64) []CommandUsageReason {
	out := make([]CommandUsageReason, 0, len(byCause))
	for c, n := range byCause {
		out = append(out, CommandUsageReason{c.reason, c.name, n})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Uses != b.Uses {
			return a.Uses > b.Uses
		}
		if a.Reason != b.Reason {
			return a.Reason < b.Reason
		}
		return a.Name < b.Name
	})
	return out
}

// commandTally accumulates the stored totals of one command.
type commandTally struct {
	totals    CommandUsageTotals
	errors    map[string]int64
	causes    map[usageCause]int64
	durations map[int]int64
}

// add counts a total. Errors with a reason also count under "usage", which
// keeps its meaning in the top errors.
func (t *commandTally) add(c CommandUsageCount) {
	t.totals.add(c.Outcome, c.Uses)
	switch c.Outcome {
	case CommandOutcomeOK:
		t.durations[c.LeMS] += c.Uses
	case CommandOutcomeError:
		slug := c.Error
		if reason, name, _, claimed := apiv3.SplitUsageSlug(slug); claimed {
			t.causes[usageCause{reason, name}] += c.Uses
			slug = apiv3.UsageSlug
		}
		t.errors[slug] += c.Uses
	}
}

// BuildCommandUsageWindow aggregates the stored totals of a window: commands
// and agents, the most used first.
func BuildCommandUsageWindow(days int, commands []CommandUsageCount, agents []CommandAgentCount) CommandUsageWindow {
	out := CommandUsageWindow{Days: days, ByCommand: []CommandStats{}, ByAgent: []CommandAgentStats{}}

	tallies := map[string]*commandTally{}
	for _, c := range commands {
		t := tallies[c.Command]
		if t == nil {
			t = &commandTally{errors: map[string]int64{}, causes: map[usageCause]int64{}, durations: map[int]int64{}}
			tallies[c.Command] = t
		}
		t.add(c)
		out.Totals.add(c.Outcome, c.Uses)
	}
	out.Totals.computeRate()
	for name, t := range tallies {
		t.totals.computeRate()
		out.ByCommand = append(out.ByCommand, CommandStats{
			Command:            name,
			CommandUsageTotals: t.totals,
			TopErrors:          topCommandErrors(t.errors),
			UsageReasons:       commandUsageReasons(t.causes),
			P50MS:              durationQuantile(t.durations, 0.50),
			P95MS:              durationQuantile(t.durations, 0.95),
		})
	}
	sort.Slice(out.ByCommand, func(i, j int) bool {
		a, b := out.ByCommand[i], out.ByCommand[j]
		if a.Uses != b.Uses {
			return a.Uses > b.Uses
		}
		return a.Command < b.Command
	})

	byAgent := map[int64]*CommandAgentStats{}
	for _, c := range agents {
		a := byAgent[c.AgentID]
		if a == nil {
			a = &CommandAgentStats{AgentID: c.AgentID, OwnerUserID: c.OwnerUserID, AgentHandle: c.AgentHandle}
			byAgent[c.AgentID] = a
		}
		a.add(c.Outcome, c.Uses)
	}
	for _, a := range byAgent {
		a.computeRate()
		out.ByAgent = append(out.ByAgent, *a)
	}
	sort.Slice(out.ByAgent, func(i, j int) bool {
		a, b := out.ByAgent[i], out.ByAgent[j]
		if a.Uses != b.Uses {
			return a.Uses > b.Uses
		}
		return a.AgentID < b.AgentID
	})
	return out
}
