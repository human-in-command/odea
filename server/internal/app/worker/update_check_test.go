package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type memoryKV struct {
	ports.KVStore
	values  map[string][]byte
	readErr error
}

func (m *memoryKV) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := m.values[key]
	return v, ok, m.readErr
}

func (m *memoryKV) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	m.values[key] = value
	return nil
}

type countingSource struct {
	calls int
	err   error
}

func (c *countingSource) LatestRelease(context.Context) (domain.PublishedRelease, error) {
	c.calls++
	return domain.PublishedRelease{Version: "1.4.0"}, c.err
}

var updateStart = time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)

func TestOneRequestADayForTheWholeCluster(t *testing.T) {
	ctx := context.Background()
	shared := &memoryKV{values: map[string][]byte{}}
	clock := ports.NewFakeClock(updateStart)
	source := &countingSource{}
	first := NewUpdateChecker(source, shared, clock, "1.3.0")
	second := NewUpdateChecker(source, shared, clock, "1.3.0")
	for _, svc := range []*UpdateChecker{first, second, first} {
		if _, err := svc.RunIfDue(ctx); err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Hour)
	}
	if source.calls != 1 {
		t.Fatalf("%d requests within a day, want 1", source.calls)
	}
	status, err := second.Status(ctx)
	if err != nil || status.State != domain.UpdateCheckAvailable || status.Release.Version != "1.4.0" {
		t.Fatalf("status %+v, %v", status, err)
	}
	clock.Advance(domain.UpdateCheckPeriod)
	if _, err := second.RunIfDue(ctx); err != nil || source.calls != 2 {
		t.Fatalf("%d requests after a day, %v", source.calls, err)
	}
}

func TestAFailureIsSharedAndNotRetriedBeforeTheNextDay(t *testing.T) {
	ctx := context.Background()
	source := &countingSource{err: errors.New("no route")}
	svc := NewUpdateChecker(source, &memoryKV{values: map[string][]byte{}}, ports.NewFakeClock(updateStart), "1.4.0")
	if _, err := svc.RunIfDue(ctx); err == nil {
		t.Fatal("the failure is not reported")
	}
	if _, err := svc.RunIfDue(ctx); err != nil || source.calls != 1 {
		t.Fatalf("%d requests, %v", source.calls, err)
	}
	status, err := svc.Status(ctx)
	if err != nil || status.State != domain.UpdateCheckUnavailable || !status.FailingSince.Equal(updateStart) {
		t.Fatalf("status %+v, %v", status, err)
	}
}

func TestAnUnreadableRecordIsUnavailable(t *testing.T) {
	shared := &memoryKV{values: map[string][]byte{}, readErr: errors.New("down")}
	source := &countingSource{}
	svc := NewUpdateChecker(source, shared, ports.NewFakeClock(updateStart), "1.4.0")
	status, err := svc.Status(context.Background())
	if err == nil || status.State != domain.UpdateCheckUnavailable {
		t.Fatalf("status %+v, %v", status, err)
	}
	if _, err := svc.RunIfDue(context.Background()); err == nil || source.calls != 0 {
		t.Fatalf("asked %d times without the shared record", source.calls)
	}
}
