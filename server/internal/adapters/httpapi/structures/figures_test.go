package structures

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func (store *oneStructure) ListFigureEvents(context.Context, int64, int64, time.Time, time.Time) ([]domain.FigureEvent, error) {
	return []domain.FigureEvent{{Kind: domain.FigureRequest, Seat: "desk", Record: "1", At: fixedClock{}.Now()}}, nil
}

func TestTheOwnerReadsTheFiguresOfAStructure(t *testing.T) {
	store := &oneStructure{}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	created := call(store, owner, http.MethodPost, "/structures", `{`+draftText+`}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("created = %d %s", created.Code, created.Body)
	}
	const line = `"agents":0,"waiting_requests":0,"current":{"requests":1,"answers":0,"launches":0,"refusals":0},` +
		`"previous":{"requests":0,"answers":0,"launches":0,"refusals":0}`
	const want = `{"days":7,"total":{` + line + `},"seats":[{"key":"desk","name":"Front desk",` + line + `}]}`
	got := call(store, owner, http.MethodGet, "/structures/5/figures", "")
	if body := strings.TrimSpace(got.Body.String()); got.Code != http.StatusOK || body != want {
		t.Errorf("figures = %d %s\nwant %s", got.Code, body, want)
	}
	for _, days := range []string{"0", "14"} {
		if refused := call(store, owner, http.MethodGet, "/structures/5/figures?days="+days, ""); refused.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s days = %d %s", days, refused.Code, refused.Body)
		}
	}
}
