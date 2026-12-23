package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type browseParamsStore struct {
	uiports.UIBrowseRepository
	written []string
}

func (s *browseParamsStore) CreateBrowseAction(_ context.Context, _ int64, _, _ string, parameters []byte, _ time.Time) (int64, error) {
	s.written = append(s.written, string(parameters))
	return 1, nil
}

// The golden bytes of the folder browse action's parameters (#1785).
func TestBrowseParamsGolden(t *testing.T) {
	store := &browseParamsStore{}
	h := NewHandler(Deps{UI: ui.NewService(ui.Stores{Browse: store}, nil, "test"), Clock: ports.RealClock{}})
	path := " /srv "
	for _, body := range []machineBrowseRequest{{Path: &path, Reread: true}, {}} {
		if _, err := h.requestBrowseAction(context.Background(), domain.Actor{}, body, "devbox", browseTarget{instTool: "claude-code"}); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		`{"machine":"devbox","path":"/srv","reread":true,"tool":"claude-code"}`,
		`{"machine":"devbox","path":null,"reread":false,"tool":"claude-code"}`,
	}
	for i := range want {
		if store.written[i] != want[i] {
			t.Errorf("parameters changed:\n got  %s\n want %s", store.written[i], want[i])
		}
	}
}
