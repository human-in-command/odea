package domain

import (
	"errors"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

var loadNow = time.Date(2026, 12, 22, 20, 13, 30, 0, time.UTC)

func loadMinute(at string) apiv3.MachineLoadMinute {
	return apiv3.MachineLoadMinute{Minute: at}
}

func loadF64(v float64) *float64 { return &v }
func loadI64(v int64) *int64     { return &v }
func loadInt(v int) *int         { return &v }

func mustRefuse(t *testing.T, err error, why string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want a refusal mentioning %q, got none", why)
	}
	var ref *Refusal
	if !errors.As(err, &ref) || ref.HTTPStatus() != 400 {
		t.Fatalf("want a 400 refusal, got %v", err)
	}
	if !strings.Contains(ref.Why, why) {
		t.Fatalf("refusal why = %q, want it to mention %q", ref.Why, why)
	}
	if ref.WhatToDo == "" {
		t.Fatalf("refusal carries no what_to_do")
	}
}

func TestParseMachineLoadBatchAcceptsAWholeMinute(t *testing.T) {
	samples, err := ParseMachineLoadBatch(loadNow, []apiv3.MachineLoadMinute{{
		Minute:           "2026-12-22T20:13:00Z",
		CPUPercent:       loadF64(12.5),
		CPUPercentMax:    loadF64(40),
		CPUCount:         loadInt(8),
		MemoryUsedBytes:  loadI64(1 << 30),
		MemoryTotalBytes: loadI64(4 << 30),
		GPUs: []apiv3.MachineLoadGPU{{
			Index: 0, Name: "RTX", Percent: loadF64(3), MemoryUsedBytes: loadI64(10), MemoryTotalBytes: loadI64(100),
		}},
	}})
	if err != nil {
		t.Fatalf("unexpected refusal: %v", err)
	}
	if len(samples) != 1 || !samples[0].Minute.Equal(time.Date(2026, 12, 22, 20, 13, 0, 0, time.UTC)) {
		t.Fatalf("samples = %+v", samples)
	}
	if samples[0].CPUPercent == nil || *samples[0].CPUPercent != 12.5 || len(samples[0].GPUs) != 1 {
		t.Fatalf("figures not copied: %+v", samples[0])
	}
}

func TestParseMachineLoadBatchKeepsAbsentFiguresAbsent(t *testing.T) {
	samples, err := ParseMachineLoadBatch(loadNow, []apiv3.MachineLoadMinute{loadMinute("2026-12-22T20:13:00Z")})
	if err != nil {
		t.Fatalf("unexpected refusal: %v", err)
	}
	s := samples[0]
	if s.CPUPercent != nil || s.CPUCount != nil || s.MemoryUsedBytes != nil || s.MemoryTotalBytes != nil || s.GPUs != nil {
		t.Fatalf("an unread figure must stay nil, got %+v", s)
	}
}

func TestParseMachineLoadBatchRefusesTheWholeBatch(t *testing.T) {
	cases := map[string]struct {
		minutes []apiv3.MachineLoadMinute
		why     string
	}{
		"future minute": {
			[]apiv3.MachineLoadMinute{loadMinute("2026-12-22T20:13:00Z"), loadMinute("2026-12-22T20:20:00Z")},
			"later than the server clock",
		},
		"not a minute start": {
			[]apiv3.MachineLoadMinute{loadMinute("2026-12-22T20:12:05Z")}, "not the start of a minute",
		},
		"not a time": {
			[]apiv3.MachineLoadMinute{loadMinute("yesterday")}, "not an RFC 3339 time",
		},
		"cpu outside 0 to 100": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", CPUPercent: loadF64(101)}}, "outside 0 to 100",
		},
		"nan percent": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", CPUPercentMax: loadF64(nanValue())}}, "outside 0 to 100",
		},
		"cpu_count zero": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", CPUCount: loadInt(0)}}, "cpu_count",
		},
		"memory used above total": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", MemoryUsedBytes: loadI64(5), MemoryTotalBytes: loadI64(4)}},
			"more memory than its total",
		},
		"memory total zero": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", MemoryTotalBytes: loadI64(0)}}, "must be above 0",
		},
		"gpu name with a control character": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", GPUs: []apiv3.MachineLoadGPU{{Name: "RTX\n"}}}},
			"control character",
		},
		"gpu name too long": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", GPUs: []apiv3.MachineLoadGPU{{Name: strings.Repeat("g", 65)}}}},
			"longer than 64",
		},
		"too many gpus": {
			[]apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", GPUs: gpus(apiv3.MachineLoadGPUMax + 1)}}, "the most is 32",
		},
		"minute repeated in the batch": {
			[]apiv3.MachineLoadMinute{loadMinute("2026-12-22T20:12:00Z"), loadMinute("2026-12-22T20:12:00Z")}, "repeated",
		},
		"too many minutes": {
			minutesFrom(apiv3.MachineLoadBatchMax + 1), "from 1 to 60",
		},
		"empty batch": {
			nil, "from 1 to 60",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			samples, err := ParseMachineLoadBatch(loadNow, tc.minutes)
			mustRefuse(t, err, tc.why)
			if samples != nil {
				t.Fatalf("a refused batch must store nothing, got %d minutes", len(samples))
			}
		})
	}
}

func TestParseMachineLoadBatchAcceptsTheSkewAndTheBounds(t *testing.T) {
	// Two minutes of skew are tolerated; the batch limit is 60 minutes.
	if _, err := ParseMachineLoadBatch(loadNow, []apiv3.MachineLoadMinute{loadMinute("2026-12-22T20:15:00Z")}); err != nil {
		t.Fatalf("a minute two minutes ahead must be accepted: %v", err)
	}
	if _, err := ParseMachineLoadBatch(loadNow, minutesFrom(apiv3.MachineLoadBatchMax)); err != nil {
		t.Fatalf("a batch of %d minutes must be accepted: %v", apiv3.MachineLoadBatchMax, err)
	}
	if _, err := ParseMachineLoadBatch(loadNow, []apiv3.MachineLoadMinute{{Minute: "2026-12-22T20:12:00Z", GPUs: gpus(apiv3.MachineLoadGPUMax)}}); err != nil {
		t.Fatalf("%d GPUs must be accepted: %v", apiv3.MachineLoadGPUMax, err)
	}
}

func TestBuildMachineLoadIsNilWhenNeverMeasured(t *testing.T) {
	if got := BuildMachineLoad(loadNow, nil); got != nil {
		t.Fatalf("a machine that never reported must have no load, got %+v", got)
	}
}

func TestBuildMachineLoadStaleCarriesNoFigures(t *testing.T) {
	old := sample("2026-12-22T20:07:00Z", loadF64(50), loadI64(10))
	got := BuildMachineLoad(loadNow, []MachineLoadSample{old})
	if got == nil || got.State != apiv3.MachineLoadStale {
		t.Fatalf("a load older than 5 minutes is stale, got %+v", got)
	}
	if got.Last != nil || got.Mean10m != nil {
		t.Fatalf("a stale load carries no figures: %+v", got)
	}
}

func TestBuildMachineLoadStaleLimitCountsFromTheEndOfTheMinute(t *testing.T) {
	// The minute 20:07 is complete at 20:08; five minutes later it is still fresh,
	// one second after that it is stale.
	minute := sample("2026-12-22T20:07:00Z", loadF64(50), nil)
	atLimit := BuildMachineLoad(time.Date(2026, 12, 22, 20, 13, 0, 0, time.UTC), []MachineLoadSample{minute})
	if atLimit == nil || atLimit.State != apiv3.MachineLoadFresh {
		t.Fatalf("at exactly five minutes after the end of the minute the load is fresh, got %+v", atLimit)
	}
	past := BuildMachineLoad(time.Date(2026, 12, 22, 20, 13, 1, 0, time.UTC), []MachineLoadSample{minute})
	if past == nil || past.State != apiv3.MachineLoadStale || past.Last != nil {
		t.Fatalf("one second past the limit the load is stale without figures, got %+v", past)
	}
}

func TestBuildMachineLoadMeanUsesOnlyTheMinutesThatCarryTheValue(t *testing.T) {
	samples := []MachineLoadSample{
		sample("2026-12-22T20:13:00Z", loadF64(30), nil),        // last minute, no memory
		sample("2026-12-22T20:12:00Z", loadF64(10), loadI64(1)), // memory 1
		sample("2026-12-22T20:03:00Z", loadF64(90), loadI64(9)), // outside the 10 minute window
		sample("2026-12-22T20:02:00Z", nil, loadI64(3)),         // outside the window too
		sample("2026-12-22T20:11:00Z", nil, loadI64(3)),         // cpu absent: not in the cpu mean
	}
	got := BuildMachineLoad(loadNow, samples)
	if got == nil || got.State != apiv3.MachineLoadFresh {
		t.Fatalf("want a fresh load, got %+v", got)
	}
	if got.Last == nil || got.Last.Minute != "2026-12-22T20:13:00Z" || got.Last.CPUPercent == nil {
		t.Fatalf("last minute = %+v", got.Last)
	}
	if got.Mean10m == nil || got.Mean10m.CPUPercent == nil || *got.Mean10m.CPUPercent != 20 {
		t.Fatalf("cpu mean over 30 and 10 = 20, got %+v", got.Mean10m)
	}
	// Memory: 1 (20:12) and 3 (20:11) only; the window's 20:13 has no memory.
	if got.Mean10m.MemoryUsedBytes == nil || *got.Mean10m.MemoryUsedBytes != 2 {
		t.Fatalf("memory mean over 1 and 3 = 2, got %+v", got.Mean10m)
	}
}

func TestBuildMachineLoadMeanAbsentWhenNoValueInWindow(t *testing.T) {
	got := BuildMachineLoad(loadNow, []MachineLoadSample{sample("2026-12-22T20:13:00Z", nil, nil)})
	if got == nil || got.State != apiv3.MachineLoadFresh {
		t.Fatalf("want a fresh load, got %+v", got)
	}
	if got.Mean10m != nil {
		t.Fatalf("no value in the window means no mean, got %+v", got.Mean10m)
	}
}

func sample(minute string, cpu *float64, mem *int64) MachineLoadSample {
	at, _ := time.Parse(time.RFC3339, minute)
	return MachineLoadSample{Minute: at, CPUPercent: cpu, MemoryUsedBytes: mem}
}

func gpus(n int) []apiv3.MachineLoadGPU {
	out := make([]apiv3.MachineLoadGPU, n)
	for k := range out {
		out[k] = apiv3.MachineLoadGPU{Index: k, Name: "gpu"}
	}
	return out
}

// minutesFrom returns n distinct whole minutes ending at loadNow's minute.
func minutesFrom(n int) []apiv3.MachineLoadMinute {
	base := time.Date(2026, 12, 22, 20, 13, 0, 0, time.UTC)
	out := make([]apiv3.MachineLoadMinute, n)
	for k := range out {
		out[k] = loadMinute(base.Add(-time.Duration(k) * time.Minute).Format(time.RFC3339))
	}
	return out
}

func nanValue() float64 {
	zero := 0.0
	return zero / zero
}
