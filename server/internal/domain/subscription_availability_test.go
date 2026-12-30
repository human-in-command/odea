package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestQuotaLevelOf(t *testing.T) {
	if got := QuotaLevelOf(nil); got != nil {
		t.Fatalf("unknown share graded %q", *got)
	}
	for share, want := range map[float64]apiv3.QuotaLevel{
		0: apiv3.QuotaLevelOpen, 69.9: apiv3.QuotaLevelOpen, 69.96: apiv3.QuotaLevelWarm,
		70: apiv3.QuotaLevelWarm, 85: apiv3.QuotaLevelWarn, 99.9: apiv3.QuotaLevelWarn, 100: apiv3.QuotaLevelBlocked,
	} {
		if got := QuotaLevelOf(&share); got == nil || *got != want {
			t.Errorf("QuotaLevelOf(%v) = %v, want %q", share, got, want)
		}
	}
}

func TestQuotaOutdated(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	if QuotaOutdated(now.Add(-QuotaStaleAfter), now) || QuotaOutdated(time.Time{}, now) {
		t.Error("a recent or undated measure is not outdated")
	}
	if !QuotaOutdated(now.Add(-QuotaStaleAfter-time.Second), now) {
		t.Error("an old measure is outdated")
	}
}

func TestAccountAvailability(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	later, past := now.Add(time.Hour), now.Add(-time.Minute)
	share := func(v float64) *float64 { return &v }
	window := func(scope string, used float64) AvailabilityWindow {
		return AvailabilityWindow{Scope: scope, Share: share(used), MeasuredAt: now, Source: "connector"}
	}
	full := window("main", 100)
	full.ResetsAt = &later
	reset := window("main", 100)
	reset.ResetsAt = &past
	gone := window("old", 100)
	gone.MeasuredAt = now.Add(-quotaWindowGoneAfter - time.Minute)
	refusal := window("main", 100)
	refusal.Source = QuotaSourceOutOfCredit
	yes, refused, two, none := true, false, 2, 0
	free := InstallationAccount{Available: &yes, Status: "ready", MaxSlots: &two}
	busy := InstallationAccount{Available: &yes, Status: "busy"}
	saturated := InstallationAccount{Available: &refused, Status: "ready", AvailableSlots: &none}
	down := InstallationAccount{Available: &refused, Status: "offline"}

	for name, tc := range map[string]struct {
		facts AccountAvailabilityInput
		want  AvailabilityReason
	}{
		"suspended wins":       {AccountAvailabilityInput{Suspended: true, Windows: []AvailabilityWindow{full}}, AvailabilitySuspended},
		"local free":           {AccountAvailabilityInput{Local: true, LocalSlots: []InstallationAccount{down, free}}, AvailabilityReady},
		"local busy":           {AccountAvailabilityInput{Local: true, LocalSlots: []InstallationAccount{busy}}, AvailabilityBusy},
		"local saturated":      {AccountAvailabilityInput{Local: true, LocalSlots: []InstallationAccount{saturated}}, AvailabilityBusy},
		"local slots taken":    {AccountAvailabilityInput{Local: true, LocalSlots: []InstallationAccount{free}, LocalActive: 2}, AvailabilityBusy},
		"local offline":        {AccountAvailabilityInput{Local: true, LocalSlots: []InstallationAccount{down}}, AvailabilityOffline},
		"local unbound":        {AccountAvailabilityInput{Local: true}, AvailabilityOffline},
		"no machine":           {AccountAvailabilityInput{}, AvailabilityUnconnected},
		"refusal is no meter":  {AccountAvailabilityInput{Windows: []AvailabilityWindow{refusal}}, AvailabilityUnconnected},
		"connected unmeasured": {AccountAvailabilityInput{Connected: true}, AvailabilityUnmeasured},
		"paused":               {AccountAvailabilityInput{PausedUntil: &later, Windows: []AvailabilityWindow{full}}, AvailabilityPaused},
		"pause over":           {AccountAvailabilityInput{PausedUntil: &past, Windows: []AvailabilityWindow{window("main", 10)}}, AvailabilityReady},
		"full":                 {AccountAvailabilityInput{Windows: []AvailabilityWindow{window("main", 95), full}}, AvailabilityFull},
		"full without reset":   {AccountAvailabilityInput{Windows: []AvailabilityWindow{window("main", 100)}}, AvailabilityFull},
		"full but reset":       {AccountAvailabilityInput{Windows: []AvailabilityWindow{reset}}, AvailabilityReady},
		"nearly full":          {AccountAvailabilityInput{Windows: []AvailabilityWindow{window("main", NearlyFull)}}, AvailabilityNearlyFull},
		"other quota full":     {AccountAvailabilityInput{Windows: []AvailabilityWindow{window("main", 1), window("side", 100)}}, AvailabilityReady},
		"dropped quota":        {AccountAvailabilityInput{Windows: []AvailabilityWindow{gone, window("main", 1)}}, AvailabilityReady},
	} {
		tc.facts.Now = now
		got, until := AccountAvailability(tc.facts)
		if got != tc.want {
			t.Errorf("%s: reason = %q, want %q", name, got, tc.want)
		}
		if tc.want == AvailabilityPaused && (until == nil || !until.Equal(later)) {
			t.Errorf("%s: retry at = %v", name, until)
		}
	}

	if _, until := AccountAvailability(AccountAvailabilityInput{Now: now, Windows: []AvailabilityWindow{full}}); until == nil || !until.Equal(later) {
		t.Errorf("full reset = %v, want %v", until, later)
	}
}

func TestMachineServesAccount(t *testing.T) {
	if !MachineServesAccount("confirmed", "") || !MachineServesAccount("ready", apiv3.QuotaReadReadFailed) {
		t.Error("a machine that only fails to read still serves the account")
	}
	if MachineServesAccount("excluded", "") || MachineServesAccount("ready", apiv3.QuotaReadAuthFailed) {
		t.Error("an excluded or signed-out machine does not serve the account")
	}
}

func TestAccountServiceOnMachine(t *testing.T) {
	choices := func(state string) ToolDecisions {
		return ToolDecisionsOf([]InventoryChoice{{Kind: "tool", Key: "alpha", State: state}})
	}
	for name, tc := range map[string]struct {
		tools     []string
		decisions ToolDecisions
		want      MachineService
	}{
		"confirmed":          {[]string{"alpha"}, choices("confirmed"), MachineServes},
		"detected":           {[]string{"alpha"}, choices("detected"), MachineAwaitsTool},
		"never decided":      {[]string{"beta"}, choices("confirmed"), MachineAwaitsTool},
		"excluded":           {[]string{"alpha"}, choices("excluded"), MachineCannot},
		"one confirmed":      {[]string{"beta", "alpha"}, choices("confirmed"), MachineServes},
		"no tool choice":     {[]string{"alpha"}, ToolDecisionsOf(nil), MachineServes},
		"no declared tools":  {nil, choices("confirmed"), MachineServes},
		"excluded, detected": {[]string{"alpha", "beta"}, choices("excluded"), MachineAwaitsTool},
	} {
		if got := AccountServiceOnMachine("confirmed", "", tc.tools, tc.decisions); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	if got := AccountServiceOnMachine("excluded", "", []string{"alpha"}, choices("detected")); got != MachineCannot {
		t.Errorf("account excluded on the machine: %q", got)
	}
}

func TestAccountAvailabilityToolUnconfirmed(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	used := 10.0
	old := []AvailabilityWindow{{Scope: "main", Share: &used, MeasuredAt: now, Source: "connector"}}
	for name, tc := range map[string]struct {
		facts AccountAvailabilityInput
		want  AvailabilityReason
	}{
		"waiting":                 {AccountAvailabilityInput{AwaitsTool: true}, AvailabilityToolUnconfirmed},
		"waiting with old window": {AccountAvailabilityInput{AwaitsTool: true, Windows: old}, AvailabilityToolUnconfirmed},
		"all excluded":            {AccountAvailabilityInput{}, AvailabilityUnconnected},
		"another machine serves":  {AccountAvailabilityInput{Connected: true, AwaitsTool: true}, AvailabilityUnmeasured},
		"suspended wins":          {AccountAvailabilityInput{Suspended: true, AwaitsTool: true}, AvailabilitySuspended},
	} {
		tc.facts.Now = now
		got, _ := AccountAvailability(tc.facts)
		if got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	if AvailabilityToolUnconfirmed.Available() || !AvailabilityToolUnconfirmed.Excluded() {
		t.Error("tool_unconfirmed is neither available nor counted")
	}
}
