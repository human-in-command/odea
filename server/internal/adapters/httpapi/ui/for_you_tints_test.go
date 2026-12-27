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
	handler := NewHandler(Deps{ListSessionTakeovers: func(_ context.Context, userID int64, codes []string) ([]domain.SessionTakeover, error) {
		reader, asked = userID, codes
		return []domain.SessionTakeover{{SuccessorCode: "bbbbb", PreviousCode: "aaaaa", PreviousRepo: "odea"}}, nil
	}})
	code := "bbbbb"
	got := handler.forYouTints(context.Background(), 7, []ForYouQuestionJSON{{AuthorSessionCode: &code}, {}})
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
	if none := handler.forYouTints(context.Background(), 1, []ForYouQuestionJSON{{}}); none != nil {
		t.Fatalf("tints without an author = %+v, want nil", none)
	}
}
