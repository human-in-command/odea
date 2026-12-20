package app

import (
	"context"
	"reflect"
	"testing"

	"odea/server/internal/ports"
)

type stubThreadViewRepo struct {
	ports.MessagingRepository
	names map[string]string
	codes []string
}

func (s *stubThreadViewRepo) ListAnnouncementsForMessages(context.Context, []int64) ([]ports.AnnouncementRow, error) {
	return nil, nil
}
func (s *stubThreadViewRepo) LookupThreadTeams(context.Context, []int64) (map[int64]ports.ThreadTeamMeta, error) {
	return nil, nil
}
func (s *stubThreadViewRepo) ListThreadSessionNames(_ context.Context, _ int64, codes []string) (map[string]string, error) {
	s.codes = codes
	return s.names, nil
}
func (s *stubThreadViewRepo) ListThreadWakeupsRaw(context.Context, int64) ([]ports.RawThreadWakeup, error) {
	return nil, nil
}

func TestListThreadSessionNamesParity(t *testing.T) {
	t.Parallel()
	repo := &stubThreadViewRepo{
		names: map[string]string{
			"a@m#code1": "Night watch",
			"b@m#code2": "Ignored ref",
		},
	}
	svc := NewMessagingService(nil, repo, nil, nil, nil)
	got, err := svc.ListThreadSessionNames(context.Background(), 42, map[string]string{
		"a@m#code1": "code1",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := map[string]string{"a@m#code1": "Night watch"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	if len(repo.codes) != 1 || repo.codes[0] != "code1" {
		t.Fatalf("codes = %v, want [code1]", repo.codes)
	}
}
