// The activity and tokens of sessions (PUT /api/v3/connector/activity): read at the
// round of sessions, sent apart from the measurements, with their own
// sobriety.
package connector

import (
	"fmt"
	"strconv"
	"time"

	"odea/connector/internal/contract"
)

// ActivityPermissionView carries a pending permission prompt on a waiting session.
type ActivityPermissionView struct {
	Tool        string `json:"tool,omitempty"`
	Description string `json:"description,omitempty"`
}

// ActivityDetailView is the typed activity block sent in PUT /api/v3/connector/activity.
type ActivityDetailView struct {
	State      string                  `json:"state"`
	Detail     string                  `json:"detail,omitempty"`
	Since      string                  `json:"since,omitempty"`
	Background bool                    `json:"background,omitempty"`
	Permission *ActivityPermissionView `json:"permission,omitempty"`
}

// ActivityTokensView is the typed token counters block sent in PUT /api/v3/connector/activity.
type ActivityTokensView struct {
	Input      int64  `json:"input"`
	Output     int64  `json:"output"`
	CacheRead  int64  `json:"cache_read"`
	CacheWrite *int64 `json:"cache_write,omitempty"`
	Requests   *int64 `json:"requests,omitempty"`

	CacheWrite5m        *int64 `json:"cache_write_5m,omitempty"`
	CacheWrite1h        *int64 `json:"cache_write_1h,omitempty"`
	PromptTokensPerCall *int64 `json:"prompt_tokens_per_call,omitempty"`
	PromptTokens        *int64 `json:"prompt_tokens,omitempty"`
}

// SessionActivityView is the typed wire entry for a session in PUT /api/v3/connector/activity.
type SessionActivityView struct {
	SessionID *int64              `json:"session_id"`
	Activity  *ActivityDetailView `json:"activity,omitempty"`
	Tokens    *ActivityTokensView `json:"tokens,omitempty"`
}

type activitySessionsBody struct {
	Sessions []*SessionActivityView `json:"sessions"`
}

// SessionActivity: what the session is doing and has consumed. WithActivity
// false: the capability is not held (nothing to say); held but the tool
// cannot tell, State is "unknown".
type SessionActivity struct {
	SessionID    *int64
	WithActivity bool
	Activity     contract.Activity
	Tokens       *contract.Tokens
}

func sessionIDKey(sid *int64) string {
	if sid == nil {
		return "None"
	}
	return strconv.FormatInt(*sid, 10)
}

func (a *SessionActivity) empty() bool { return a == nil || (!a.WithActivity && a.Tokens == nil) }

// View: the sent form.
func (a *SessionActivity) View() *SessionActivityView {
	out := &SessionActivityView{SessionID: a.SessionID}
	if a.WithActivity {
		act := &ActivityDetailView{
			State:  a.Activity.State,
			Detail: a.Activity.Detail,

			Background: a.Activity.Background,
			Since:      a.Activity.Since,
		}
		// what the session is asking, when it is waiting for a permission
		// (the server turns it into the "For You" card).
		if a.Activity.PermissionTool != "" || a.Activity.PermissionDescription != "" {
			act.Permission = &ActivityPermissionView{
				Tool:        a.Activity.PermissionTool,
				Description: a.Activity.PermissionDescription,
			}
		}
		out.Activity = act
	}
	if t := a.Tokens; t != nil {
		tk := &ActivityTokensView{
			Input:     t.Input,
			Output:    t.Output,
			CacheRead: t.CacheRead,
		}
		if t.WithCacheWrite {
			cw := t.CacheWrite
			tk.CacheWrite = &cw
		}
		if t.WithRequests {
			rq := t.Requests
			tk.Requests = &rq
		}
		if t.WithCacheWriteSplit {
			w5, w1 := t.CacheWrite5m, t.CacheWrite1h
			tk.CacheWrite5m, tk.CacheWrite1h = &w5, &w1
		}
		if t.WithPromptPerCall {
			pp := t.PromptTokensPerCall
			tk.PromptTokensPerCall = &pp
		}
		if t.WithPromptTotal {
			pt := t.PromptTokens
			tk.PromptTokens = &pt
		}
		out.Tokens = tk
	}
	return out
}

// ActivityToSend (pure): the activity is worth sending again. A change of
// activity leaves right away; changing tokens, at most every ActivityTokensS;
// otherwise nothing before RepeatS (the server thus knows the value is still true).
func ActivityToSend(before, fresh *SessionActivity, sinceS float64) bool {
	if fresh.empty() {
		return false
	}
	if before.empty() || sinceS >= RepeatS {
		return true
	}
	if before.WithActivity != fresh.WithActivity || before.Activity != fresh.Activity ||
		(before.Tokens == nil) != (fresh.Tokens == nil) {
		return true
	}
	if fresh.Tokens != nil && *fresh.Tokens != *before.Tokens {
		return sinceS >= ActivityTokensS
	}
	return false
}

// cut: the detail fits within the server's bound.
func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// readActivity: the activity and tokens of a session, according to the held
// capabilities. nil: neither.
func readActivity(o contract.Tool, s *contract.LocalSession, states map[string]contract.State, sid *int64) (a *SessionActivity, err error) {
	defer func() {
		if r := recover(); r != nil {
			a, err = nil, fmt.Errorf("%T", r)
		}
	}()
	out := &SessionActivity{SessionID: sid}
	if yes(states, CapActivity) {
		act, known, err := o.(contract.ReadsActivity).ReadActivity(s)
		if err != nil {
			return nil, err
		}
		if !known {
			act = contract.Activity{State: contract.ActivityUnknown}
		}
		act.Detail = cut(act.Detail, contract.MaxActivityDetail)
		act.PermissionTool = cut(act.PermissionTool, 60)
		act.PermissionDescription = cut(act.PermissionDescription, contract.MaxPermissionDescription)
		out.WithActivity, out.Activity = true, act
	}
	if yes(states, CapTokens) {
		t, err := o.(contract.ReadsTokens).ReadTokens(s)
		if err != nil {
			return nil, err
		}
		out.Tokens = t
	}
	if out.empty() {
		return nil, nil
	}
	return out, nil
}

type activitySend struct {
	a    *SessionActivity
	when time.Time
	seq  uint64
}

// sameSessionActivity reports whether two non-nil readings carry the exact
// same activity and token snapshot.
func sameSessionActivity(a, b *SessionActivity) bool {
	if a == nil || b == nil {
		return false
	}
	if a.WithActivity != b.WithActivity || a.Activity != b.Activity {
		return false
	}
	if (a.Tokens == nil) != (b.Tokens == nil) {
		return false
	}
	return a.Tokens == nil || *a.Tokens == *b.Tokens
}

func (c *Connector) currentActivitySeq() uint64 {
	c.activityMu.Lock()
	defer c.activityMu.Unlock()
	return c.activitySeq
}

// sendActivities: the batch of activities worth saying, sent in one call.
func (c *Connector) sendActivities(readOnes []*SessionActivity, opened map[string]bool, now time.Time) error {
	return c.sendActivitiesAfter(readOnes, opened, now, c.currentActivitySeq())
}

// sendActivitiesAfter sends the batch of activities worth saying, skipping any
// reading superseded by a newer flush recorded after roundSeq.
func (c *Connector) sendActivitiesAfter(readOnes []*SessionActivity, opened map[string]bool, now time.Time, roundSeq uint64) error {
	c.activityMu.Lock()
	defer c.activityMu.Unlock()
	if c.activities == nil {
		c.activities = map[string]activitySend{}
	}
	for k := range c.activities {
		if !opened[k] {
			delete(c.activities, k)
		}
	}
	if now.Before(c.silentActivity) {
		return nil
	}
	var batch []*SessionActivity
	for _, a := range readOnes {
		k := sessionIDKey(a.SessionID)
		e, ok := c.activities[k]
		if ok && e.seq > roundSeq {
			// A newer reading (e.g. FlushSessionUsage) was already sent after
			// this round started reading; do not overwrite it with a stale one.
			continue
		}
		since := RepeatS
		if ok {
			since = now.Sub(e.when).Seconds()
		}
		if ActivityToSend(e.a, a, since) {
			batch = append(batch, a)
		}
	}
	if len(batch) == 0 {
		return nil
	}
	views := make([]*SessionActivityView, len(batch))
	for i, a := range batch {
		views[i] = a.View()
	}
	raw, r, err := c.callRaw("PUT", "/api/v3/connector/activity", activitySessionsBody{Sessions: views})
	if err != nil {
		if ok, code := isAgora(err); ok && code == 404 {
			c.silentActivity = now.Add(SilentActivityS)
			c.Journal("activity: route missing on Odea, muted for 10 min")
			return nil
		}
		return err
	}
	refusal := decodeActivityAckRefusals(raw, r)
	// A refusal is not retried at each round: at the next change, or after
	// RepeatS, like a send.
	for _, a := range batch {
		k := sessionIDKey(a.SessionID)
		if x, ok := refusal[k]; ok {
			c.Journal(fmt.Sprintf("activity for session %s refused: %s (%s)", k, x.code, x.reason))
		}
		c.activities[k] = activitySend{a: a, when: now, seq: c.activitySeq}
	}
	return nil
}
