package operations

// Taking an announcement opens the 1-1 thread between the volunteer and the
// announcer; the output of `agora prendre` names it.

import (
	"encoding/json"
	"odea/connector/internal/grammar"
	"testing"

	"odea/shared/apiv3"
)

func takenResponse(t *testing.T, thread string) apiv3.TakeAnnouncementResponse {
	t.Helper()
	var resp apiv3.TakeAnnouncementResponse
	err := json.Unmarshal([]byte(`{"request_id": 9, "thread_id": 4, "liaison_thread_id": `+thread+
		`, "announcement": {"team": {"id": 7, "name": "Recette"}, "state": "taken"}}`), &resp)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestTakeNamesOneToOneThread(t *testing.T) {
	got := TakenLine("9", takenResponse(t, "12"), "prise par toi")
	want := "ok announcement #9 · team announcement Recette — prise par toi · thread 4 · 1-1 thread #12"
	if got != want {
		t.Fatalf("%q, attendu %q", got, want)
	}
}

func TestTakeWithoutOneToOneThread(t *testing.T) {
	got := TakenLine("9", takenResponse(t, "null"), "prise par toi")
	want := "ok announcement #9 · team announcement Recette — prise par toi · thread 4"
	if got != want {
		t.Fatalf("%q, attendu %q", got, want)
	}
}

func TestTakeAndReleaseLegacyLineAndV3Fallback(t *testing.T) {
	t.Run("take legacy announcement.line", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"request_id":9,"thread_id":4,"liaison_thread_id":12,"announcement":{"team":{"id":7,"name":"Recette"},"line":"prise par toi"}}`), nil
		})
		out, err := g.take(A{"message": grammar.Int64(9)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "ok announcement #9 · team announcement Recette — prise par toi · thread 4 · 1-1 thread #12"
		if out.Text != want {
			t.Fatalf("got %q, want %q", out.Text, want)
		}
	})

	t.Run("take v3 taken_by fallback", func(t *testing.T) {
		g := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"request_id":9,"thread_id":4,"liaison_thread_id":null,"announcement":{"state":"taken","taken_by":"bob@m","taken_at":"2026-12-01T10:00:00Z","team":{"id":7,"name":"Recette"},"mine":true}}`), nil
		})
		out, err := g.take(A{"message": grammar.Int64(9)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := "ok announcement #9 · team announcement Recette — taken by bob@m · thread 4"
		if out.Text != want {
			t.Fatalf("got %q, want %q", out.Text, want)
		}
	})

	t.Run("release legacy line and v3 active fallback", func(t *testing.T) {
		gLegacy := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"request_id":9,"thread_id":4,"announcement":{"team":{"id":7,"name":"Recette"},"line":"available"}}`), nil
		})
		outLegacy, err := gLegacy.release(A{"message": grammar.Int64(9)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if outLegacy.Text != "ok announcement #9 released · team announcement Recette — available" {
			t.Fatalf("got %q", outLegacy.Text)
		}

		gV3 := testOps(t, func(method, path string, body any) (any, error) {
			return json.RawMessage(`{"request_id":9,"thread_id":4,"announcement":{"state":"active","released_at":null,"team":{"id":7,"name":"Recette"},"mine":false}}`), nil
		})
		outV3, err := gV3.release(A{"message": grammar.Int64(9)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if outV3.Text != "ok announcement #9 released · team announcement Recette — available" {
			t.Fatalf("got %q", outV3.Text)
		}
	})
}
