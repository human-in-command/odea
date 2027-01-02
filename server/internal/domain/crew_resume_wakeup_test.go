package domain

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCrewResumeWakeupTargets(t *testing.T) {
	t.Parallel()
	plan := StructurePlan{
		Seats: []Seat{
			{Key: "top"},
			{Key: "lead", Above: "top"},
			{Key: "worker", Above: "lead"},
			{Key: "qa", Above: "top"},
		},
	}

	t.Run("top seat held wakes only top seat", func(t *testing.T) {
		sessions := map[SeatKey][]int64{
			"top":    {10},
			"lead":   {20},
			"worker": {30},
		}
		got := CrewResumeWakeupTargets(plan, sessions, 0)
		if !slices.Equal(got, []int64{10}) {
			t.Fatalf("targets = %v, want [10]", got)
		}
	})

	t.Run("top seat empty wakes highest held seats only", func(t *testing.T) {
		sessions := map[SeatKey][]int64{
			"lead":   {20, 20},
			"worker": {30},
			"qa":     {40},
		}
		got := CrewResumeWakeupTargets(plan, sessions, 0)
		if !slices.Equal(got, []int64{20, 40}) {
			t.Fatalf("targets = %v, want [20 40]", got)
		}
	})

	t.Run("excludes calling session including top seat", func(t *testing.T) {
		sessions := map[SeatKey][]int64{
			"top":  {10},
			"lead": {20},
		}
		got := CrewResumeWakeupTargets(plan, sessions, 10)
		if len(got) != 0 {
			t.Fatalf("expected 0 targets when top seat excludes itself, got %v", got)
		}
	})
}

func TestCrewResumeWakeupLine(t *testing.T) {
	t.Parallel()
	line := CrewResumeWakeupLine("Core")
	want := `Crew "Core" has resumed. Continue any work held by the pause; if nothing was waiting, stay quiet.`
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}

	longLine := CrewResumeWakeupLine(strings.Repeat("Alpha\nBeta ", 20))
	if strings.ContainsAny(longLine, "\r\n") {
		t.Fatalf("expected single-line message, got %q", longLine)
	}
	if n := utf8.RuneCountInString(longLine); n > 200 {
		t.Fatalf("line length = %d runes, want <= 200", n)
	}
}
