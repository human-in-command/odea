package ui

import (
	"context"
	"reflect"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestForYouTintsReadTheChainsOfTheQuestionAuthors(t *testing.T) {
	t.Parallel()
	var asked []string
	var reader int64
	handler := NewHandler(Deps{
		ListSessionTakeovers: func(_ context.Context, userID int64, codes []string) ([]domain.SessionTakeover, error) {
			reader, asked = userID, codes
			return []domain.SessionTakeover{{SuccessorCode: "bbbbb", PreviousCode: "aaaaa", PreviousRepo: "odea"}}, nil
		},
		ListSessionShades: func(_ context.Context, userID int64, _ []string) (map[string]int, error) {
			return map[string]int{"bbbbb": int(userID)}, nil
		},
	})
	code := "bbbbb"
	got := handler.cardTints(context.Background(), 7, questionAuthors([]ForYouQuestionJSON{{AuthorSessionCode: &code}, {}}))
	if !reflect.DeepEqual(asked, []string{"bbbbb"}) {
		t.Fatalf("asked = %v, want [bbbbb]", asked)
	}
	if reader != 7 {
		t.Fatalf("read for user %d, want the viewer 7", reader)
	}
	want := map[string]apiv3.SessionTakeover{"bbbbb": {From: "aaaaa", Repo: "odea"}}
	if got == nil || !reflect.DeepEqual(got.Takeovers, want) {
		t.Fatalf("tints = %+v, want takeovers %+v", got, want)
	}
	if got.Shades["bbbbb"] != 7 {
		t.Fatalf("shades = %v, want those read for the viewer 7", got.Shades)
	}
	if got.Slots["odea"] != domain.RepoColorSlotFromKey("odea") {
		t.Fatalf("slots = %v, want the repository of the handoff", got.Slots)
	}
	if none := handler.cardTints(context.Background(), 1, questionAuthors([]ForYouQuestionJSON{{}})); none != nil {
		t.Fatalf("tints without an author = %+v, want nil", none)
	}
}

func TestHistoryCardsTakeTheRegisteredColorOfTheirProject(t *testing.T) {
	t.Parallel()
	repo := "org/Odea"
	tints := &apiv3.ThreadTints{Slots: map[string]int{"odea": 7}, Colors: map[string]string{"odea": "#336699"}}
	questions := []ForYouQuestionJSON{{AuthorRepo: &repo}}
	applyQuestionColors(tints, questions)
	if q := questions[0]; q.ColorSlot == nil || *q.ColorSlot != 7 || q.ColorHex != "#336699" {
		t.Fatalf("color = (%v, %q), want (7, #336699)", q.ColorSlot, q.ColorHex)
	}
}
