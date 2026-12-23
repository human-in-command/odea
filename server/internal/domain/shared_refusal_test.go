package domain

import (
	"testing"
	"time"
)

func TestPossibleRefusalAccounts(t *testing.T) {
	accounts := twoAccountsOfOneProvider()
	one := twoLinkedAccounts()[:1]
	declared := func(caps string) []Installation {
		out := twoLinkedAccounts()[:1]
		out[0].Capabilities = []byte(caps)
		return out
	}
	twoTools := []Installation{
		{ID: 1, Tool: "opencode", ToolAccountID: idPtr(accountA)},
		{ID: 2, Tool: "pi", ToolAccountID: idPtr(accountB)},
	}
	for _, tc := range []struct {
		name, tool string
		insts      []Installation
		want       []int64
	}{
		{"two accounts at once on one tool", "", one, []int64{accountA, accountB}},
		{"two linked, one at a time", "", declared(`{"parallel_accounts":false}`), []int64{accountA}},
		{"two tools", "", twoTools, []int64{accountA, accountB}},
		{"two tools, one named", "pi", twoTools, []int64{accountB}},
		{"named tool without such an account", "zcode", twoTools, []int64{accountA, accountB}},
		{"the same account twice", "", []Installation{twoTools[0], {ID: 3, Tool: "pi", ToolAccountID: idPtr(accountA)}}, []int64{accountA}},
		{"none", "", nil, nil},
	} {
		got := PossibleRefusalAccounts("OpenRouter", tc.tool, tc.insts, accounts)
		same := len(got) == len(tc.want)
		for i := range got {
			same = same && got[i].ID == tc.want[i]
		}
		if !same {
			t.Errorf("%s: got %+v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSharedRefusalMarks(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 123456789, time.UTC)
	first := SharedRefusal{At: now, Until: now.Add(time.Hour), Credit: true}
	caps := MarkSharedRefusal([]byte(`{"plan":"free"}`), first)

	// Two refusals still running are both kept; one that is over is dropped.
	second := SharedRefusal{At: now.Add(time.Minute), Until: now.Add(5 * time.Hour), Credit: true}
	caps = MarkSharedRefusal(caps, second)
	if got := ReadSharedRefusals(caps); len(got) != 2 {
		t.Fatalf("marks = %+v, want both", got)
	}
	third := SharedRefusal{At: now.Add(2 * time.Hour), Until: now.Add(3 * time.Hour)}
	if got := ReadSharedRefusals(MarkSharedRefusal(caps, third)); len(got) != 2 || got[0] != second || got[1] != third {
		t.Fatalf("marks = %+v, want the second and the third", got)
	}

	// The database keeps microseconds.
	full := 100.0
	w := QuotaWindow{Source: QuotaSourceOutOfCredit, Utilization: &full, MeasuredAt: now.Truncate(time.Microsecond)}
	if !IsSharedRefusalWindow(w, LiftableSharedRefusals(caps, now.Add(time.Second))) {
		t.Error("the stored window of the refusal is not recognised")
	}
	w.MeasuredAt = now.Add(time.Second)
	if IsSharedRefusalWindow(w, ReadSharedRefusals(caps)) {
		t.Error("a later refusal of the account's own is taken for the shared one")
	}

	// A reading lifts what came before it, and nothing else.
	if got := ReadSharedRefusals(LiftSharedRefusals(caps, now.Add(time.Second))); len(got) != 1 || got[0] != second {
		t.Errorf("marks = %+v, want the second", got)
	}
	if got := string(LiftSharedRefusals(caps, now.Add(time.Hour))); got != `{"plan":"free"}` {
		t.Errorf("document = %s, want no mark left", got)
	}
}
