package operations

import (
	"encoding/json"
	"errors"
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

type recordedCall struct {
	method, path string
	body         any
}

func fakeOperations(rep any, err error) (*Operations, *[]recordedCall) {
	seenSet := &[]recordedCall{}
	g := &Operations{raw: rawOf(v3fake.Call(nil, func(m, c string, body any) (any, error) {
		*seenSet = append(*seenSet, recordedCall{m, c, body})
		if m == "GET" && len(*seenSet) > 1 && (*seenSet)[0].method != "GET" {
			return nil, nil
		}
		return rep, err
	}))}
	return g, seenSet
}

func jsonBody(v any) string { return pyjson.Dumps(v, -1) }

func TestPeriodicWake(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.WakeupCreated("réveil 1 posé dans le fil 88 : toutes les 20 min"), nil)
	output, err := g.wakeup(A{"thread": grammar.Int64(88), "text": grammar.Str("regarder le run"), "in": grammar.Str("20m"),
		"every": grammar.Str("20m"), "until": grammar.Str("3h")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok réveil 1 posé dans le fil 88 : toutes les 20 min" {
		t.Errorf("sortie : %q", output.Text)
	}
	if len(*seenSet) != 1 || (*seenSet)[0].method != "POST" || (*seenSet)[0].path != "/api/v3/threads/88/wakeups" {
		t.Fatalf("appels : %+v", *seenSet)
	}
	want := `{"body": "regarder le run", "in": "20m", "every_interval": "20m", "until": "3h"}`
	if got := jsonBody((*seenSet)[0].body); got != want {
		t.Errorf("corps\n got %s\nwant %s", got, want)
	}
}

func TestSingleWake(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.WakeupCreated("x"), nil)
	if _, err := g.wakeup(A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "at": grammar.Str("09/10 14:00")}, nil); err != nil {
		t.Fatal(err)
	}
	if got := jsonBody((*seenSet)[0].body); got != `{"body": "t", "at": "09/10 14:00"}` {
		t.Errorf("corps : %s", got)
	}
}

func TestWakeEveryWeekday(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.WakeupCreated("x"), nil)
	if _, err := g.wakeup(A{"thread": grammar.Int64(88), "text": grammar.Str("point hebdo"), "to": grammar.Str("09:00"),
		"each": grammar.Str("lun,jeu"), "times": grammar.Int64(8)}, nil); err != nil {
		t.Fatal(err)
	}
	want := `{"body": "point hebdo", "to": "09:00", "every": "lun,jeu", "times": 8}`
	if got := jsonBody((*seenSet)[0].body); got != want {
		t.Errorf("corps\n got %s\nwant %s", got, want)
	}
}

func TestWakeEveryWithTimes(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.WakeupCreated("x"), nil)
	if _, err := g.wakeup(A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"), "every": grammar.Str("5m"),
		"times": grammar.Int64(3)}, nil); err != nil {
		t.Fatal(err)
	}
	want := `{"body": "t", "in": "5m", "every_interval": "5m", "times": 3}`
	if got := jsonBody((*seenSet)[0].body); got != want {
		t.Errorf("corps\n got %s\nwant %s", got, want)
	}
}

func TestWakeLocalRefusals(t *testing.T) {
	for _, c := range []struct {
		name string
		args A
		said string
	}{
		{"sans echeance", A{"thread": grammar.Int64(88), "text": grammar.Str("t")}, "first due time"},
		{"deux echeances", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"), "to": grammar.Str("14:00")}, "first due time"},
		{"periodique sans fin", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"), "every": grammar.Str("5m")}, "has an end"},
		{"chaque sans fin", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "to": grammar.Str("09:00"), "each": grammar.Str("lun")}, "has an end"},
		{"chaque sans heure", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "each": grammar.Str("lun"), "times": grammar.Int64(2)}, "--to"},
		{"chaque avec dans", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"), "each": grammar.Str("lun"), "times": grammar.Int64(2)}, "--to"},
		{"chaque et toutes", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "to": grammar.Str("09:00"), "each": grammar.Str("lun"), "every": grammar.Str("5m"), "times": grammar.Int64(2)}, "exclude each other"},
		{"deux fins", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"), "every": grammar.Str("5m"), "times": grammar.Int64(2), "until": grammar.Str("3h")}, "one end, not two"},
		{"fois sans repetition", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"), "times": grammar.Int64(2)}, "repetition"},
		{"seat and self", A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"), "seat": grammar.StrList("desk"), "self": grammar.Bool(true)}, "--seat and --self exclude each other"},
	} {
		t.Run(c.name, func(t *testing.T) {
			g, seenSet := fakeOperations(nil, nil)
			_, err := g.wakeup(c.args, nil)
			var rl *local.LocalRefusal
			if !errors.As(err, &rl) || rl.Code != "usage" || !strings.Contains(rl.Why, c.said) {
				t.Errorf("%v", err)
			}
			if len(*seenSet) != 0 {
				t.Errorf("parti quand même : %+v", *seenSet)
			}
		})
	}
}

func TestWakeAgoraRefusal(t *testing.T) {
	refusal := api.NewRefusal(422, wireBody{"error": "invalid_field", "why": "le : échéance déjà passée"})
	g, _ := fakeOperations(nil, refusal)
	_, err := g.wakeup(A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "at": grammar.Str("01/10/2026 10:00")}, nil)
	var r *api.Refusal
	if !errors.As(err, &r) || r.ErrorName != "invalid_field" {
		t.Errorf("%v", err)
	}
}

func TestWakesList(t *testing.T) {
	active := v3fake.Wakeup(1, apiv3.WakeupStateActive, "regarder le run")
	active.NextLabel = strptr("20:40")
	active.Cadence = "toutes les 20 min, de 20:20 à 23:00 (9 occurrences au plus)"
	active.Times, active.MaxTimes = 2, 9
	active.SetBy = strptr("forge@host")
	done := v3fake.Wakeup(2, apiv3.WakeupStateWithdrawn, "t")
	done.WithdrawnBy = strptr("pal@host")
	done.EndReason = strptr("retire")
	done.Cadence = "une fois, à 21:00"
	done.MaxTimes = 1
	g, seenSet := fakeOperations(v3fake.WakeupList(active, done), nil)
	output, err := g.wakes(A{"thread": grammar.Int64(88), "all": grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if (*seenSet)[0].path != "/api/v3/threads/88/wakeups?all=true" || (*seenSet)[0].method != "GET" {
		t.Errorf("appel : %+v", (*seenSet)[0])
	}
	want := "#1 · next 20:40 · toutes les 20 min, de 20:20 à 23:00 (9 occurrences au plus) · 2/9 done · set by forge@host : regarder le run\n" +
		"#2 withdrawn (retire) · une fois, à 21:00 · 0/1 done · withdrawn by pal@host : t"
	if output.Text != want {
		t.Errorf("sortie\n got %q\nwant %q", output.Text, want)
	}
	g, _ = fakeOperations(v3fake.WakeupList(), nil)
	output, _ = g.wakes(A{"thread": grammar.Int64(88)}, nil)
	if output.Text != "no active wake-up in thread 88" {
		t.Errorf("vide : %q", output.Text)
	}
}

func TestWakeRemove(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.WakeupRemoved(3), nil)
	output, err := g.removeWake(A{"thread": grammar.Int64(88), "n": grammar.Int64(3)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if (*seenSet)[0].method != "DELETE" || (*seenSet)[0].path != "/api/v3/threads/88/wakeups/3" {
		t.Errorf("appel : %+v", (*seenSet)[0])
	}
	if output.Text != "ok wake-up 3 of thread 88 removed" {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestWakePauseAndResume(t *testing.T) {
	ops, seenSet := fakeOperations(json.RawMessage(`{"wakeup":{"id":4,"thread_id":88,"number":3,"state":"active","paused":true}}`), nil)
	output, err := ops.pauseWake(A{"thread": grammar.Int64(88), "n": grammar.Int64(3)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if (*seenSet)[0].method != "POST" || (*seenSet)[0].path != "/api/v3/threads/88/wakeups/3/pause" {
		t.Errorf("pause call: %+v", (*seenSet)[0])
	}
	if output.Text != "ok wake-up 3 of thread 88 paused" {
		t.Errorf("pause output: %q", output.Text)
	}

	ops, seenSet = fakeOperations(json.RawMessage(`{"wakeup":{"id":4,"thread_id":88,"number":3,"state":"active"}}`), nil)
	output, err = ops.resumeWake(A{"thread": grammar.Int64(88), "n": grammar.Int64(3)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if (*seenSet)[0].method != "POST" || (*seenSet)[0].path != "/api/v3/threads/88/wakeups/3/resume" {
		t.Errorf("resume call: %+v", (*seenSet)[0])
	}
	if output.Text != "ok wake-up 3 of thread 88 resumed" {
		t.Errorf("resume output: %q", output.Text)
	}

	ops, _ = fakeOperations(json.RawMessage(`{"wakeup":{"id":4,"thread_id":88,"number":3,"state":"active"},"missed_report_message_id":777}`), nil)
	output, err = ops.resumeWake(A{"thread": grammar.Int64(88), "n": grammar.Int64(3)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if output.Text != "ok wake-up 3 of thread 88 resumed (missed report message #777)" {
		t.Errorf("resume with missed report output: %q", output.Text)
	}
}

func TestWakeTargetsAndEndlessLine(t *testing.T) {
	ops, seenSet := fakeOperations(v3fake.WakeupCreated("wake-up 1 set in thread 88: once"), nil)
	if _, err := ops.wakeup(A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"),
		"seat": grammar.StrList("desk", "billing")}, nil); err != nil {
		t.Fatal(err)
	}
	if got := jsonBody((*seenSet)[0].body); got != `{"body": "t", "in": "5m", "seats": ["desk", "billing"]}` {
		t.Errorf("seats body = %s", got)
	}

	ops, seenSet = fakeOperations(v3fake.WakeupCreated("wake-up 2 set in thread 88: once"), nil)
	if _, err := ops.wakeup(A{"thread": grammar.Int64(88), "text": grammar.Str("t"), "in": grammar.Str("5m"),
		"self": grammar.Bool(true)}, nil); err != nil {
		t.Fatal(err)
	}
	if got := jsonBody((*seenSet)[0].body); got != `{"body": "t", "in": "5m", "self": true}` {
		t.Errorf("self body = %s", got)
	}

	planWk := v3fake.Wakeup(3, apiv3.WakeupStateActive, "check billing")
	planWk.NextLabel = strptr("09:00")
	planWk.Cadence = "every weekday (Mon-Fri) at 09:00 (while the thread is open)"
	planWk.Times, planWk.MaxTimes = 0, 0
	planWk.Seats = []string{"billing"}
	selfWk := v3fake.Wakeup(4, apiv3.WakeupStateActive, "check build")
	selfWk.NextLabel = strptr("09:30")
	selfWk.Cadence = "every 30 min, from 09:00 (while the thread is open)"
	selfWk.Times, selfWk.MaxTimes = 2, 0
	selfWk.Self = true
	ops, _ = fakeOperations(v3fake.WakeupList(planWk, selfWk), nil)
	output, err := ops.wakes(A{"thread": grammar.Int64(88)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "#3 · next 09:00 · every weekday (Mon-Fri) at 09:00 (while the thread is open) · seats billing : check billing\n" +
		"#4 · next 09:30 · every 30 min, from 09:00 (while the thread is open) · 2 done · self : check build"
	if output.Text != want {
		t.Errorf("targeted wakes:\n got %q\nwant %q", output.Text, want)
	}
}
