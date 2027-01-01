package zcode

// The Z.ai provider answers HTTP 429 with business error 1308 (5-hour limit) or 1310 (weekly or monthly limit), printed on stderr
// with the announced reset time, in China time (UTC+8). The plan is common to the account: a plan error suspends the wake-ups of
// all conversations until that time; it is not a holding failure.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Paris time everywhere, Windows included

	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

var (
	planRe   = regexp.MustCompile(`(?:\[|providerCode:\s*'|"code"\s*:\s*"?)(1308|1310)\b`)
	resumeRe = regexp.MustCompile(`reset at (\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2})`)
	reRetry  = regexp.MustCompile(`(?i)retry-after['"]?\s*[:=]\s*['"]?(\d+)`)
)

const defaultPlanPause = 10 * time.Minute

var (
	chinaZone = time.FixedZone("UTC+8", 8*3600)
	parisZone = func() *time.Location {
		l, err := time.LoadLocation("Europe/Paris")
		if err != nil {
			return time.Local
		}
		return l
	}()
)

// The announced time wins, being absolute: an old error left in the buffer extends nothing. An announced time already past is a stale error.
func PlanResume(output string, now time.Time) (time.Time, bool) {
	ms := planRe.FindAllStringIndex(output, -1)
	if len(ms) == 0 {
		return time.Time{}, false
	}
	queue := output[ms[len(ms)-1][0]:]
	if m := resumeRe.FindStringSubmatch(queue); m != nil {
		t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.Replace(m[1], "T", " ", 1), chinaZone)
		if err == nil {
			if !t.After(now) {
				return time.Time{}, false
			}
			return t, true
		}
	}
	if m := reRetry.FindStringSubmatch(queue); m != nil {
		if s, err := strconv.Atoi(m[1]); err == nil && s > 0 {
			return now.Add(time.Duration(s) * time.Second), true
		}
	}
	return now.Add(defaultPlanPause), true
}

func newFrom(before, after string) string {
	if strings.HasPrefix(after, before) {
		return after[len(before):]
	}
	marker := before
	if len(marker) > 256 {
		marker = marker[len(marker)-256:]
	}
	if marker != "" {
		if i := strings.LastIndex(after, marker); i >= 0 {
			return after[i+len(marker):]
		}
	}
	return after
}

func (z *ZCode) planSuspended() bool {
	z.lmu.Lock()
	defer z.lmu.Unlock()
	return time.Now().Before(z.planUntil)
}

func (z *ZCode) OnPlanExhausted(fn func(provider, window string, resumed time.Time, detail string)) {
	z.lmu.Lock()
	z.onPlan = fn
	z.lmu.Unlock()
}

func (z *ZCode) observePlan(output string) bool {
	now := time.Now()
	resumed, ok := PlanResume(output, now)
	if !ok {
		return false
	}
	z.lmu.Lock()
	already := now.Before(z.planUntil)
	if resumed.After(z.planUntil) {
		z.planUntil = resumed
		z.persistPlan()
	}
	cb := z.onPlan
	z.lmu.Unlock()
	if !already {
		loc := z.tzLocation()
		when := resumed.In(loc)
		text := when.Format("15:04")
		if when.Format("2006-01-02") != now.In(loc).Format("2006-01-02") {
			text = when.Format("02/01 15:04")
		}
		z.journal("GLM plan exhausted, resuming at %s (%s)", text, loc.String())
		if cb != nil {
			fen := "5h"
			if strings.Contains(output, "1310") {
				fen = "week"
			}
			cb("zai", fen, resumed, "429 Z.ai")
		}
	}
	return true
}

// The suspension is persisted: a restart must not retry an exhausted plan. It has its own file, because the conversation table
// must stay a JSON array that the previous version (automatic rollback) can still read.

const planFile = "zcode-forfait.json"

type planState struct {
	Until time.Time `json:"until"`
}

func (z *ZCode) planPath() string { return filepath.Join(z.stateDir, planFile) }

// persistPlan: lmu held.
func (z *ZCode) persistPlan() {
	b, err := json.Marshal(planState{Until: z.planUntil.UTC()})
	if err != nil {
		return
	}
	if err := machine.WriteAtomic(z.planPath(), b, 0o600); err != nil {
		z.journal("plan pause not persisted (%v)", err)
	}
}

func (z *ZCode) loadPlan() {
	b, err := os.ReadFile(z.planPath())
	if err != nil {
		return
	}
	var e planState
	if state.Unmarshal(b, &e) != nil || !time.Now().Before(e.Until) {
		return
	}
	z.lmu.Lock()
	z.planUntil = e.Until
	z.lmu.Unlock()
	loc := z.tzLocation()
	z.journal("GLM plan exhausted (paused before restart), resuming at %s (%s)",
		e.Until.In(loc).Format("02/01 15:04"), loc.String())
}
