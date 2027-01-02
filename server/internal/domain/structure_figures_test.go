package domain

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestTheFiguresCompareAPeriodWithTheOneBefore(t *testing.T) {
	now := time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC)
	plan := StructurePlan{Seats: []Seat{{Key: "desk", Name: "Front desk"}, {Key: "night", Name: "Night desk"}}}
	recent, former, older := now.Add(-time.Hour), now.Add(-8*24*time.Hour), now.Add(-15*24*time.Hour)
	events := []FigureEvent{
		{Kind: FigureRequest, Seat: "desk", Record: "1", At: recent},
		{Kind: FigureRequest, Seat: "night", Record: "1", At: recent},
		{Kind: FigureRequest, Seat: "desk", Record: "2", At: former},
		{Kind: FigureRequest, Seat: "desk", Record: "3", At: older},
		{Kind: FigureLaunch, Seat: "gone", Record: "4", At: recent},
		{Kind: FigureRefusal, Seat: "", Record: "5", At: recent},
		{Kind: FigureAgent, Seat: "desk", Record: "6"},
		{Kind: FigureWaiting, Seat: "desk", Record: "1"},
	}
	events = append(events,
		FigureEvent{Kind: FigureRequest, Seat: "night", Record: "7", At: recent},
		FigureEvent{Kind: FigureRequest, Seat: "desk", Record: "7", At: former},
	)
	for index, minutes := range []int{50, 10, 30, 20, 40, 60} {
		events = append(events, FigureEvent{Kind: FigureAnswer, Seat: "desk", Record: strconv.Itoa(index), At: recent, Waited: time.Duration(minutes) * time.Minute})
	}
	for index := range 4 {
		events = append(events, FigureEvent{Kind: FigureAnswer, Seat: "night", Record: "n" + strconv.Itoa(index), At: recent, Waited: time.Minute})
	}

	figures := CountStructureFigures(plan, events, FigureDaysWeek, now)
	desk, night := figures.Seats[0], figures.Seats[1]
	if desk.Name != "Front desk" || desk.Agents != 1 || desk.Waiting != 1 || desk.Current.Requests != 1 || desk.Previous.Requests != 2 {
		t.Errorf("the desk: %+v", desk)
	}
	if desk.Current.MedianAnswerSeconds == nil || *desk.Current.MedianAnswerSeconds != 35*60 {
		t.Errorf("the desk's median: %v", desk.Current.MedianAnswerSeconds)
	}
	if night.Current.Answers != 4 || night.Current.MedianAnswerSeconds != nil {
		t.Errorf("under five answers: %+v", night.Current)
	}
	total := figures.Total.Current
	if total.Requests != 1 || total.Answers != 10 || total.Launches != 1 || total.Refusals != 1 {
		t.Errorf("the structure: %+v", total)
	}
	if CheckFigureDays(FigureDaysMonth) != nil || CheckFigureDays(14) == nil {
		t.Error("only 7 and 30 days are offered")
	}
	if got := UnblockedGestures(); !slices.Equal(got, []string{"reply", "alert_above"}) {
		t.Errorf("unblocked gestures = %v", got)
	}
}
