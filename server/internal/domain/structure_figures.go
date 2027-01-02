package domain

import (
	"slices"
	"time"

	"odea/shared/apiv3"
)

type StructureFigures struct {
	Days  int
	Total SeatFigures
	Seats []SeatFigures
}

const (
	FigureDaysWeek  = 7
	FigureDaysMonth = 30
)

const figureMedianAtLeast = 5

func CheckFigureDays(days int) *Refusal {
	if days == FigureDaysWeek || days == FigureDaysMonth {
		return nil
	}
	return InvalidInput(apiv3.CodeInvalidField, "days must be 7 or 30.", "Pass days=7 or days=30.",
		apiv3.FieldProblem{Name: "days", Problem: "must be 7 or 30"})
}

func FigurePeriod(days int) time.Duration { return time.Duration(days) * 24 * time.Hour }

func CountStructureFigures(plan StructurePlan, events []FigureEvent, days int, now time.Time) StructureFigures {
	events = slices.SortedStableFunc(slices.Values(events), func(former, later FigureEvent) int { return former.At.Compare(later.At) })
	figures := StructureFigures{Days: days, Total: countSeatFigures(events, days, now)}
	bySeat := map[SeatKey][]FigureEvent{}
	for _, event := range events {
		bySeat[event.Seat] = append(bySeat[event.Seat], event)
	}
	for _, seat := range plan.Seats {
		counted := countSeatFigures(bySeat[seat.Key], days, now)
		counted.Key, counted.Name = seat.Key, seat.Name
		figures.Seats = append(figures.Seats, counted)
	}
	return figures
}

func countSeatFigures(events []FigureEvent, days int, now time.Time) SeatFigures {
	var figures SeatFigures
	var currentWaits, previousWaits []time.Duration
	since := now.Add(-FigurePeriod(days))
	former := since.Add(-FigurePeriod(days))
	counted := map[FigureEvent]bool{}
	for _, event := range events {
		once := FigureEvent{Kind: event.Kind, Record: event.Record}
		if counted[once] {
			continue
		}
		switch event.Kind {
		case FigureAgent:
			figures.Agents++
			counted[once] = true
			continue
		case FigureWaiting:
			figures.Waiting++
			counted[once] = true
			continue
		case FigureRequest, FigureAnswer, FigureLaunch, FigureRefusal:
		}
		period, waits := &figures.Current, &currentWaits
		if event.At.Before(since) {
			period, waits = &figures.Previous, &previousWaits
		}
		if event.At.Before(former) || event.At.After(now) {
			continue
		}
		counted[once] = true
		switch event.Kind {
		case FigureRequest:
			period.Requests++
		case FigureAnswer:
			period.Answers++
			*waits = append(*waits, max(event.Waited, 0))
		case FigureLaunch:
			period.Launches++
		case FigureRefusal:
			period.Refusals++
		case FigureAgent, FigureWaiting:
		}
	}
	figures.Current.MedianAnswerSeconds = medianSeconds(currentWaits)
	figures.Previous.MedianAnswerSeconds = medianSeconds(previousWaits)
	return figures
}

func medianSeconds(waits []time.Duration) *int64 {
	if len(waits) < figureMedianAtLeast {
		return nil
	}
	slices.Sort(waits)
	middle := len(waits) / 2
	median := waits[middle]
	if len(waits)%2 == 0 {
		median = (waits[middle-1] + median) / 2
	}
	seconds := int64(median / time.Second)
	return &seconds
}

func UnblockedGestures() []string {
	var kinds []string
	for _, kind := range AllStructureGestureKinds() {
		if !kind.canStop() {
			kinds = append(kinds, string(kind))
		}
	}
	return kinds
}
