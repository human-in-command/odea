// Thread wake-up operations: wakeup, WakeupLine, wakes, removeWake.
package operations

import (
	"strconv"

	"odea/shared/apiv3"
)

// -- wake-ups --

// wakeup: set a wake-up. The words (durations, times, Paris dates) leave as
// they are: the server parses them (a single rule, its refusals name the
// field) — the connector reads none of them. Checked here before sending: one first due time and only one, and
// the end of a periodic wake-up.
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
		// "each <days>" is said with the time, --to, and nothing else for the
		// first due time.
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
	if a.String("until") != "" && a.Any("times") != nil {
		return Output{}, usage("one end, not two: --until or --times",
			"--until 18:00 (a date) or --times 8 (a number of occurrences)")
	}
	if repeated && a.String("until") == "" && a.Any("times") == nil {
		return Output{}, usage("a periodic wake-up has an end",
			"--until 18:00, 09/10, 3h or 2d, or --times 8: as far as needed")
	}
	if !repeated && a.Any("times") != nil {
		return Output{}, usage("--times asks for a repetition",
			"add --every 20m or --each lun --to 09:00, or remove --times")
	}
	if a.String("until") != "" {
		body.Until = a.String("until")
	}
	if a.Any("times") != nil {
		body.Times = strictArgInt64Ptr(a.Any("times"))
	}
	r, raw, err := sendingMessagingTyped[apiv3.CreateWakeupResponse](g, "POST", "/api/v3/threads/"+a.String("thread")+"/wakeups", body)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok " + r.Line, Raw: raw}, nil
}

// WakeupLine: a wake-up in one line (`odea wakes`).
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
	l += " · " + r.Cadence + " · " + strconv.Itoa(r.Times) + "/" + strconv.Itoa(r.MaxTimes) + " done"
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
	r, raw, err := getMessagingTyped[apiv3.ListWakeupsResponse](g, path)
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
	rawResp, err := g.call("DELETE", "/api/v3/threads/"+a.String("thread")+"/wakeups/"+a.String("n"), nil)
	if err != nil {
		return Output{}, err
	}
	_, raw, err := decodeMessagingReply[apiv3.DeleteWakeupResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	return Output{Text: "ok wake-up " + a.String("n") + " of thread " + a.String("thread") + " removed", Raw: raw}, nil
}
