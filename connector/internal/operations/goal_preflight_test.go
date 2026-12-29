package operations

import (
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

func TestThreadsAndThreadShowGoalAndAge(t *testing.T) {
	g, _ := responses(
		object(t, `{
			"items": [
				{"id": 2613, "tier": "fresh", "subject": "Odea", "state": "open",
				 "participants_count": 2, "goal": "Amélioration continue",
				 "goal_stale": false, "goal_date": "24/11"},
				{"id": 259, "tier": "fresh", "subject": "Assistant", "state": "open",
				 "participants_count": 2, "goal": "But initial",
				 "goal_stale": true, "goal_date": "12/10"}
			],
			"total": 2
		}`),
		object(t, `{
			"id": 259, "subject": "Assistant", "state": "open", "tier": "fresh",
			"created_by": {"handle": "emma@odea"}, "created_at": "2026-10-12T13:59:00Z",
			"goal": "But initial", "goal_stale": true, "goal_date": "12/10",
			"participants": [], "me": {"participant": true}
		}`),
	)

	sFils, err := g.threads(A{"all": grammar.Bool(false), "visible": grammar.Bool(false)}, nil)
	if err != nil || sFils.Code != grammar.OK {
		t.Fatalf("fils : err=%v code=%d sortie=%s", err, sFils.Code, sFils.Text)
	}
	if !strings.Contains(sFils.Text, "  goal : Amélioration continue") {
		t.Errorf("but frais manquant dans fils :\n%s", sFils.Text)
	}
	if !strings.Contains(sFils.Text, "  goal (set on 12/10 — scope changed? odea goal 259 \"…\" or --confirm) : But initial") {
		t.Errorf("but ancien manquant dans fils :\n%s", sFils.Text)
	}

	sFil, err := g.thread(A{"thread": grammar.Int64(259)}, nil)
	if err != nil || sFil.Code != grammar.OK {
		t.Fatalf("fil : err=%v code=%d sortie=%s", err, sFil.Code, sFil.Text)
	}
	if !strings.Contains(sFil.Text, "Goal (set on 12/10 — scope changed? odea goal 259 \"…\" or --confirm) : But initial") {
		t.Errorf("but ancien manquant dans fil :\n%s", sFil.Text)
	}
}

func TestGoalAndOpenDisplayHintWhenReturned(t *testing.T) {
	const sampleHint = "The thread goal is meant to be a stable compass, not a running status log."

	t.Run("odea goal displays hint when present", func(t *testing.T) {
		g, _ := responses(v3fake.JSON(apiv3.ThreadGoalResultResponse{ID: 42,
			Goal: "In progress: ABC-12, ABC-13", Hint: sampleHint}))
		out, err := g.goal(A{"thread": grammar.Int64(42), "goal": grammar.Str("In progress: ABC-12, ABC-13")}, nil)
		if err != nil || out.Code != grammar.OK {
			t.Fatalf("goal: err=%v code=%d out=%s", err, out.Code, out.Text)
		}
		if !strings.Contains(out.Text, "ok goal of thread 42:") {
			t.Errorf("missing ok line:\n%s", out.Text)
		}
		if !strings.Contains(out.Text, "  hint: "+sampleHint) {
			t.Errorf("missing hint line:\n%s", out.Text)
		}
	})

	t.Run("odea goal omits hint when absent", func(t *testing.T) {
		g, _ := responses(v3fake.JSON(apiv3.ThreadGoalResultResponse{ID: 42, Goal: "Implement login flow"}))
		out, err := g.goal(A{"thread": grammar.Int64(42), "goal": grammar.Str("Implement login flow")}, nil)
		if err != nil || out.Code != grammar.OK {
			t.Fatalf("goal: err=%v code=%d out=%s", err, out.Code, out.Text)
		}
		if strings.Contains(out.Text, "hint:") {
			t.Errorf("unexpected hint line:\n%s", out.Text)
		}
	})

	t.Run("odea open displays hint when present", func(t *testing.T) {
		goal, hint := "Done: auth; next: billing", sampleHint
		g, _ := responses(v3fake.JSON(apiv3.Thread{ID: 77, Subject: "Release tracking", Goal: &goal, Hint: &hint}))
		out, err := g.open(A{"subject": grammar.Str("Release tracking"), "goal": grammar.Str("Done: auth; next: billing"), "with": grammar.List()}, nil)
		if err != nil || out.Code != grammar.OK {
			t.Fatalf("open: err=%v code=%d out=%s", err, out.Code, out.Text)
		}
		if !strings.Contains(out.Text, `ok thread "Release tracking" (#77)`) {
			t.Errorf("missing ok line:\n%s", out.Text)
		}
		if !strings.Contains(out.Text, "  hint: "+sampleHint) {
			t.Errorf("missing hint line:\n%s", out.Text)
		}
	})
}

func TestLaunchConfirm(t *testing.T) {
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	req, err := gr.Parse([]string{
		"lancer", "--nouveau-fil", "Mission", "--poste", "host",
		"--niveau", "standard", "--depot", "agora", "--role", "Ouvrier", "--confirmer",
	})
	if err != nil || !req.Args.Bool("confirm") {
		t.Fatalf("analyse --confirmer : %+v / %v", req, err)
	}

	thread, briefID := int64(500), int64(1001)
	g, seenSet := responses(v3fake.JSON(apiv3.LaunchResult{ID: 99, ThreadID: &thread, BriefMessageID: &briefID}))
	brief := "Brief confirmé"
	s, err := g.launch(A(req.Args), &brief)
	if err != nil || s.Code != grammar.OK {
		t.Fatalf("lancer : err=%v code=%d sortie=%s", err, s.Code, s.Text)
	}
	if c := sentBody(t, seenSet); c.Get("confirm") != true {
		t.Fatalf("attendu confirmer=true, reçu %+v", c)
	}
}

func TestGoalConfirmFlag(t *testing.T) {
	gr, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("parses --confirm and calls POST /goal/confirm", func(t *testing.T) {
		req, err := gr.Parse([]string{"goal", "42", "--confirm"})
		if err != nil {
			t.Fatalf("parse goal --confirm: %v", err)
		}
		if !req.Args.Bool("confirm") || req.Args.Has("goal") {
			t.Fatalf("unexpected parsed args: %+v", req.Args)
		}
		var calls []recordedCall
		g := &Operations{call: func(m, p string, body any) (any, error) {
			calls = append(calls, recordedCall{method: m, path: p, body: body})
			return pyjson.O(
				"id", int64(42),
				"goal", "Deliver stable release",
				"confirmed", true,
			), nil
		}}
		g.raw = rawOf(g.call)
		out, err := g.goal(A(req.Args), nil)
		if err != nil || out.Code != grammar.OK {
			t.Fatalf("goal --confirm: err=%v code=%d out=%s", err, out.Code, out.Text)
		}
		if len(calls) != 1 || calls[0].method != "POST" || calls[0].path != "/api/v3/threads/42/goal/confirm" {
			t.Fatalf("unexpected request: %+v", calls)
		}
		want := `ok goal of thread 42 confirmed: "Deliver stable release"`
		if out.Text != want {
			t.Fatalf("out.Text = %q, want %q", out.Text, want)
		}
	})

	t.Run("accepts French alias but --confirmer", func(t *testing.T) {
		req, err := gr.Parse([]string{"but", "42", "--confirmer"})
		if err != nil {
			t.Fatalf("parse but --confirmer: %v", err)
		}
		if req.Command != "goal" || !req.Args.Bool("confirm") {
			t.Fatalf("unexpected parsed request: %+v", req)
		}
	})

	t.Run("rejects combining goal text with --confirm", func(t *testing.T) {
		req, err := gr.Parse([]string{"goal", "42", "New goal", "--confirm"})
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		g := &Operations{call: func(string, string, any) (any, error) {
			t.Fatal("unexpected HTTP call")
			return nil, nil
		}}
		if _, err := g.goal(A(req.Args), nil); err == nil {
			t.Fatal("expected usage error when combining goal text and --confirm")
		}
	})

	t.Run("rejects missing goal text without --confirm", func(t *testing.T) {
		req, err := gr.Parse([]string{"goal", "42"})
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		g := &Operations{call: func(string, string, any) (any, error) {
			t.Fatal("unexpected HTTP call")
			return nil, nil
		}}
		if _, err := g.goal(A(req.Args), nil); err == nil {
			t.Fatal("expected usage error when neither goal text nor --confirm is provided")
		}
	})

	t.Run("prints confirmed when resubmitting the unchanged goal", func(t *testing.T) {
		var calls []recordedCall
		g := &Operations{call: func(m, p string, body any) (any, error) {
			calls = append(calls, recordedCall{method: m, path: p, body: body})
			return v3fake.JSON(apiv3.ThreadGoalResultResponse{ID: 42, Goal: "Deliver stable release", Confirmed: true}), nil
		}}
		g.raw = rawOf(g.call)
		out, err := g.goal(A{"thread": grammar.Int64(42), "goal": grammar.Str("Deliver stable release")}, nil)
		if err != nil || out.Code != grammar.OK {
			t.Fatalf("goal same: err=%v code=%d out=%s", err, out.Code, out.Text)
		}
		if len(calls) != 1 || calls[0].method != "PUT" || calls[0].path != "/api/v3/threads/42/goal" {
			t.Fatalf("unexpected request: %+v", calls)
		}
		want := `ok goal of thread 42 confirmed: "Deliver stable release"`
		if out.Text != want {
			t.Fatalf("out.Text = %q, want %q", out.Text, want)
		}
	})
}
