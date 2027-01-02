package operations

import (
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// The server parses the words (durations, times, Paris dates), so the connector reads none of them.
// Before sending, it checks only the due-time count and the end of a periodic wake-up.
func (g *Operations) wakeup(a A, _ *string) (Output, error) {
	body := wakeupCreateRequest{Body: a.String("text")}
	every := a.String("each") != ""
	n := 0
	if v := a.String("in"); v != "" {
		body.In = v
		n++
	}
	if v := a.String("to"); v != "" {
		body.To = v
		n++
	}
	if v := a.String("at"); v != "" {
		body.At = v
		n++
	}
	if every {
		if a.String("to") == "" || n != 1 {
			return Output{}, usage("\"each\" goes with the time: --to 09:00, without --in nor --at",
				"--each lun,jeu --to 09:00 --times 8 ("+g.tzLocation().String()+" time)")
		}
		if a.String("every") != "" {
			return Output{}, usage("--every and --each exclude each other",
				"every N minutes or hours, or each day of the week at a time")
		}
		body.Every = a.String("each")
	} else if n != 1 {
		return Output{}, usage("a first due time is needed, and only one",
			"--in 30m, --to 14:00 or --at \"09/10 14:00\" ("+g.tzLocation().String()+" time)")
	}
	repeated := every || a.String("every") != ""
	if a.String("every") != "" {
		body.EveryInterval = a.String("every")
	}
	if a.String("until") != "" && a.Has("times") {
		return Output{}, usage("one end, not two: --until or --times",
			"--until 18:00 (a date) or --times 8 (a number of occurrences)")
	}
	if repeated && a.String("until") == "" && !a.Has("times") {
		return Output{}, usage("a periodic wake-up has an end",
			"--until 18:00, 09/10, 3h or 2d, or --times 8: as far as needed")
	}
	if !repeated && a.Has("times") {
		return Output{}, usage("--times asks for a repetition",
			"add --every 20m or --each lun --to 09:00, or remove --times")
	}
	if a.String("until") != "" {
		body.Until = a.String("until")
	}
	if n, ok := a.Int64("times"); ok {
		body.Times = &n
	}
	seats := argStrings(a, "seat")
	self := a.Bool("self")
	if len(seats) > 0 && self {
		return Output{}, usage("--seat and --self exclude each other",
			"name --seat <key>, or pass --self for this session, or the one that takes over from it")
	}
	if len(seats) > 0 {
		body.Seats = seats
	}
	body.Self = self
	r, raw, err := answered[apiv3.CreateWakeupResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/wakeups", body)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok " + r.Line, Raw: raw}, nil
}

func WakeupLine(r apiv3.Wakeup) string {
	l := "#" + strconv.Itoa(r.Number)
	if r.State == apiv3.WakeupStateActive {
		nextLabel := ""
		if r.NextLabel != nil {
			nextLabel = *r.NextLabel
		}
		l += " · next " + nextLabel
	} else {
		l += " " + string(r.State)
		if r.EndReason != nil && *r.EndReason != "" {
			l += " (" + *r.EndReason + ")"
		}
	}
	l += " · " + r.Cadence
	if r.MaxTimes > 0 {
		l += " · " + strconv.Itoa(r.Times) + "/" + strconv.Itoa(r.MaxTimes) + " done"
	} else if r.Times > 0 {
		l += " · " + strconv.Itoa(r.Times) + " done"
	}
	if len(r.Seats) > 0 {
		l += " · seats " + strings.Join(r.Seats, ", ")
	} else if r.Self {
		l += " · self"
	}
	if r.SetBy != nil && *r.SetBy != "" {
		l += " · set by " + *r.SetBy
	}
	if r.WithdrawnBy != nil && *r.WithdrawnBy != "" {
		l += " · withdrawn by " + *r.WithdrawnBy
	}
	return l + " : " + OneLine(r.Body, 300)
}

func (g *Operations) wakes(a A, _ *string) (Output, error) {
	path := "/api/v3/threads/" + a.String("thread") + "/wakeups"
	if a.Bool("all") {
		path += Q(Param{"all", "true"})
	}
	r, raw, err := answered[apiv3.ListWakeupsResponse](g, "GET", path, nil)
	if err != nil {
		return Output{}, err
	}
	lines := make([]string, 0, len(r.Items))
	for _, x := range r.Items {
		lines = append(lines, WakeupLine(x))
	}
	t := attached(lines)
	if t == "" {
		t = "no active wake-up in thread " + a.String("thread")
	}
	return Output{Text: t, Raw: raw}, nil
}

func (g *Operations) removeWake(a A, _ *string) (Output, error) {
	_, raw, err := answered[apiv3.DeleteWakeupResponse](g, "DELETE", "/api/v3/threads/"+a.String("thread")+"/wakeups/"+a.String("n"), nil)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok wake-up " + a.String("n") + " of thread " + a.String("thread") + " removed", Raw: raw}, nil
}

func (g *Operations) pauseWake(args A, _ *string) (Output, error) {
	_, raw, err := answered[apiv3.PauseWakeupResponse](g, "POST", "/api/v3/threads/"+args.String("thread")+"/wakeups/"+args.String("n")+"/pause", nil)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok wake-up " + args.String("n") + " of thread " + args.String("thread") + " paused", Raw: raw}, nil
}

func (g *Operations) resumeWake(args A, _ *string) (Output, error) {
	resp, raw, err := answered[apiv3.PauseWakeupResponse](g, "POST", "/api/v3/threads/"+args.String("thread")+"/wakeups/"+args.String("n")+"/resume", nil)
	if err != nil {
		return Output{}, err
	}
	text := "ok wake-up " + args.String("n") + " of thread " + args.String("thread") + " resumed"
	if resp.MissedReportMessageID != nil {
		text += " (missed report message #" + strconv.FormatInt(*resp.MissedReportMessageID, 10) + ")"
	}
	return Output{Text: text, Raw: raw}, nil
}
