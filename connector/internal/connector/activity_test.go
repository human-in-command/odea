package connector

import (
	"encoding/json"
	"testing"

	"odea/connector/internal/contract"
)

func act(currentState string, tk *contract.Tokens) *SessionActivity {
	sid := int64(7)
	return &SessionActivity{SessionID: &sid, WithActivity: true, Activity: contract.Activity{State: currentState}, Tokens: tk}
}

func TestActivityTokensCadenceIs15Seconds(t *testing.T) {
	if ActivityTokensS != 15.0 {
		t.Fatalf("ActivityTokensS = %v, want 15.0", ActivityTokensS)
	}
}

func TestActivityToSend(t *testing.T) {
	t1 := &contract.Tokens{Input: 10, Output: 2}
	t2 := &contract.Tokens{Input: 30, Output: 5}
	cases := []struct {
		name   string
		before *SessionActivity
		fresh  *SessionActivity
		sinceS float64
		want   bool
	}{
		{"rien à dire", nil, &SessionActivity{}, 500, false},
		{"première fois", nil, act("inactif", nil), 0, true},
		{"l'activité change : tout de suite", act("inactif", t1), act("travaille", t1), 1, true},
		{"le détail change", act("attend", nil), &SessionActivity{WithActivity: true, Activity: contract.Activity{State: "attend", Detail: "dialog open"}}, 1, true},
		{"changing tokens: not before 15 s", act("travaille", t1), act("travaille", t2), 5, false},
		{"changing tokens: at 15 s", act("travaille", t1), act("travaille", t2), ActivityTokensS, true},
		{"changing tokens: just before 15 s", act("travaille", t1), act("travaille", t2), ActivityTokensS - 0.1, false},
		{"premiers tokens", act("travaille", nil), act("travaille", t1), 1, true},
		{"WithCacheWrite changes: sends at cadence", act("travaille", t1), act("travaille", &contract.Tokens{Input: 10, Output: 2, WithCacheWrite: true}), ActivityTokensS, true},
		{"rien ne change", act("inactif", t1), act("inactif", &contract.Tokens{Input: 10, Output: 2}), 90, false},
		{"rien ne change, rappel", act("inactif", t1), act("inactif", t1), RepeatS, true},
	}
	for _, c := range cases {
		if got := ActivityToSend(c.before, c.fresh, c.sinceS); got != c.want {
			t.Errorf("%s : %v, attendu %v", c.name, got, c.want)
		}
	}
}

func TestActivityView(t *testing.T) {
	mustJSON := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	sid := int64(7)
	a := &SessionActivity{SessionID: &sid, WithActivity: true,
		Activity: contract.Activity{State: "travaille", Detail: "tour", Since: "2026-10-12T15:00:00.000000Z"},
		Tokens:   &contract.Tokens{Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4, Requests: 5, WithCacheWrite: true, WithRequests: true}}
	got := mustJSON(a.View())
	want := `{"session_id":7,"activity":{"state":"travaille","detail":"tour","since":"2026-10-12T15:00:00.000000Z"},` +
		`"tokens":{"input":1,"output":2,"cache_read":3,"cache_write":4,"requests":5}}`
	if got != want {
		t.Fatalf("%s\nattendu %s", got, want)
	}
	without := &SessionActivity{SessionID: &sid, Tokens: &contract.Tokens{Input: 1}}
	if got := mustJSON(without.View()); got != `{"session_id":7,"tokens":{"input":1,"output":0,"cache_read":0}}` {
		t.Fatalf("without requests or cache write: %s", got)
	}
	zeroMeasured := &SessionActivity{SessionID: &sid, Tokens: &contract.Tokens{Input: 1, WithCacheWrite: true, WithRequests: true}}
	if got := mustJSON(zeroMeasured.View()); got != `{"session_id":7,"tokens":{"input":1,"output":0,"cache_read":0,"cache_write":0,"requests":0}}` {
		t.Fatalf("zero measured: %s", got)
	}
	nonZeroWithoutFlag := &SessionActivity{SessionID: &sid, Tokens: &contract.Tokens{Input: 1, CacheWrite: 7}}
	if got := mustJSON(nonZeroWithoutFlag.View()); got != `{"session_id":7,"tokens":{"input":1,"output":0,"cache_read":0}}` {
		t.Fatalf("non-zero cache_write without WithCacheWrite must be omitted: %s", got)
	}
	split := &SessionActivity{SessionID: &sid, Tokens: &contract.Tokens{Input: 1, CacheWrite5m: 8, CacheWrite1h: 9, WithCacheWriteSplit: true, PromptTokensPerCall: 50, WithPromptPerCall: true}}
	if got := mustJSON(split.View()); got != `{"session_id":7,"tokens":{"input":1,"output":0,"cache_read":0,"cache_write_5m":8,"cache_write_1h":9,"prompt_tokens_per_call":50}}` {
		t.Fatalf("split and prompt mean: %s", got)
	}
	unflagged := &SessionActivity{SessionID: &sid, Tokens: &contract.Tokens{Input: 1, CacheWrite5m: 8, CacheWrite1h: 9, PromptTokensPerCall: 50}}
	if got := mustJSON(unflagged.View()); got != `{"session_id":7,"tokens":{"input":1,"output":0,"cache_read":0}}` {
		t.Fatalf("unobserved split and mean must be absent: %s", got)
	}
	exact := &SessionActivity{SessionID: &sid, Tokens: &contract.Tokens{Input: 1, PromptTokens: 90, WithPromptTotal: true}}
	if got := mustJSON(exact.View()); got != `{"session_id":7,"tokens":{"input":1,"output":0,"cache_read":0,"prompt_tokens":90}}` {
		t.Fatalf("exact prompt sum: %s", got)
	}
	unmeasured := &SessionActivity{SessionID: &sid, Tokens: &contract.Tokens{Input: 1, PromptTokens: 90}}
	if got := mustJSON(unmeasured.View()); got != `{"session_id":7,"tokens":{"input":1,"output":0,"cache_read":0}}` {
		t.Fatalf("unmeasured exact sum must be absent: %s", got)
	}
	zeroID := int64(0)
	if got := mustJSON((&SessionActivity{SessionID: &zeroID}).View()); got != `{"session_id":0}` {
		t.Fatalf("zero session_id must be preserved: %s", got)
	}
	if got := mustJSON((&SessionActivity{SessionID: nil}).View()); got != `{"session_id":null}` {
		t.Fatalf("nil session_id must serialize as null: %s", got)
	}
}

func TestCutDetail(t *testing.T) {
	if got := cut("ééééé", 3); got != "ééé" {
		t.Fatalf("%q", got)
	}
}

func TestWakeSessions(t *testing.T) {
	c := &Connector{wakeSessionsCh: make(chan struct{}, 1)}
	if c.TakeRereadSessions() {
		t.Fatal("relireSessions doit partir à faux")
	}
	// Several quick calls never block and merge in the channel buffered to
	// 1.
	c.WakeSessions(false)
	c.WakeSessions(true)
	c.WakeSessions(false)
	if !c.TakeRereadSessions() {
		t.Fatal("relireListe=true doit être retenu")
	}
	if c.TakeRereadSessions() {
		t.Fatal("ConsommerRelireSessions doit remettre le drapeau à faux")
	}
	select {
	case <-c.wakeSessionsCh:
	default:
		t.Fatal("un signal de réveil était attendu dans reveilSessions")
	}
}
