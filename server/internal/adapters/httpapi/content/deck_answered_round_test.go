package content_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
)

func TestAnsweredDeckRoundNeverMoves(t *testing.T) {
	type answered struct {
		e             *wave4aEnv
		base, deck    string
		first, second int64
	}
	setup := func(t *testing.T) answered {
		t.Helper()
		e := newWave4aEnv(t)
		ctx := context.Background()
		deckID := e.seedDeck(t, "Colours", "decide", "ready", "human")
		add := func(in contentapp.AddBlockInput) domain.Block {
			t.Helper()
			in.Type = "text"
			b, err := e.content.AddBlock(ctx, e.operator, e.threadID, deckID, in)
			if err != nil {
				t.Fatalf("add %q: %v", in.Content, err)
			}
			return b
		}
		first := add(contentapp.AddBlockInput{Content: "One", Choices: domain.DefaultDeckChoices()})
		second := add(contentapp.AddBlockInput{Content: "Two", Choices: domain.DefaultDeckChoices()})
		add(contentapp.AddBlockInput{Content: "More on two", Panel: &second.ID})
		a := answered{
			e: e, base: fmt.Sprintf("/api/v3/ui/threads/%d", e.threadID),
			deck: fmt.Sprintf("/decks/%d", deckID), first: first.ID, second: second.ID,
		}
		block := fmt.Sprintf("/blocks/%d", second.ID)
		for _, call := range []struct {
			path string
			body map[string]any
		}{
			{block + "/remarks", map[string]any{"body": "Keep this one"}},
			{block + "/status", map[string]any{"status": "kept", "version": second.Version}},
			{a.deck + "/feedback", map[string]any{"action": "send"}},
		} {
			if code, out := e.do(t, http.MethodPost, a.base+call.path, call.body); code >= 300 {
				t.Fatalf("%s: %d %v", call.path, code, out)
			}
		}
		return a
	}
	read := func(t *testing.T, a answered, query string) string {
		t.Helper()
		code, body := a.e.do(t, http.MethodGet, a.base+a.deck+query, nil)
		if code != http.StatusOK {
			t.Fatalf("read %q: %d %v", query, code, body)
		}
		var out strings.Builder
		fmt.Fprint(&out, body["title"], body["question"], body["nature"])
		blocks, _ := body["blocks"].([]any)
		for _, x := range blocks {
			b, _ := x.(map[string]any)
			fmt.Fprint(&out, "\n", b["id"], b["position"], b["version"], b["content"], b["status"], b["choices"], b["panel"])
			remarks, _ := b["remarks"].([]any)
			for _, r := range remarks {
				m, _ := r.(map[string]any)
				fmt.Fprint(&out, " / ", m["body"])
			}
		}
		return out.String()
	}
	post := func(t *testing.T, a answered, path string, body map[string]any) map[string]any {
		t.Helper()
		code, out := a.e.do(t, http.MethodPost, a.base+path, body)
		if code >= 300 {
			t.Fatalf("%s: %d %v", path, code, out)
		}
		return out
	}
	archive := func(t *testing.T, a answered) {
		post(t, a, fmt.Sprintf("/blocks/%d/archive", a.second), nil)
	}
	edit := func(t *testing.T, a answered) {
		t.Helper()
		content := "One again"
		if err := a.e.content.EditBlock(context.Background(), a.e.operator, contentapp.EditBlockInput{
			ThreadID: a.e.threadID, BlockID: a.first, Version: 1, Content: &content,
		}); err != nil {
			t.Fatalf("edit: %v", err)
		}
	}
	for name, gestures := range map[string][]func(*testing.T, answered){
		"archive only":      {archive},
		"edit then archive": {edit, archive},
		"archive then edit": {archive, edit},
		"move only": {func(t *testing.T, a answered) {
			post(t, a, fmt.Sprintf("/blocks/%d/move", a.second), map[string]any{"after": 0, "version": 2})
		}},
		"question only": {func(t *testing.T, a answered) {
			code, out := a.e.do(t, http.MethodPatch, a.base+a.deck, map[string]any{"question": "Which shape?"})
			if code != http.StatusOK {
				t.Fatalf("question: %d %v", code, out)
			}
		}},
		"ready only": {},
	} {
		t.Run(name, func(t *testing.T) {
			a := setup(t)
			want := read(t, a, "")
			for _, gesture := range gestures {
				gesture(t, a)
			}
			if len(gestures) > 0 {
				if got := read(t, a, ""); got != want {
					t.Fatalf("the reader's view moved before delivery:\n%s\nwant\n%s", got, want)
				}
			}
			if out := post(t, a, a.deck+"/ready", nil); out["round"] != float64(2) {
				t.Fatalf("ready opens round 2: %v", out)
			}
			if got := read(t, a, "?round=1"); got != want {
				t.Fatalf("round 1 moved after delivery:\n%s\nwant\n%s", got, want)
			}
		})
	}
}
