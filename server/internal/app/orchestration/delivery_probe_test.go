package orchestration

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type probeRepoStub struct {
	orchestrationports.DeliveryRepository
	orchestrationports.DeliveryStateRepository
	states   map[int64]domain.DeliverySessionState
	items    map[int64][]domain.DeliveryItem
	pending  map[int64]bool
	probeErr error

	probes  [][]orchestrationports.DeliveryProbe
	fetched []int64
}

func (r *probeRepoStub) GetDeliverySessionStates(context.Context, []int64) (map[int64]domain.DeliverySessionState, error) {
	return r.states, nil
}

func (r *probeRepoStub) ListSessionsMaybePending(_ context.Context, probes []orchestrationports.DeliveryProbe) (map[int64]bool, error) {
	r.probes = append(r.probes, probes)
	return r.pending, r.probeErr
}

func (r *probeRepoStub) FetchUndeliveredItems(_ context.Context, st domain.DeliverySessionState, _, _ int64, _ int) ([]domain.DeliveryItem, error) {
	r.fetched = append(r.fetched, st.SessionID)
	return slices.Clone(r.items[st.SessionID]), nil
}

// newProbeStub holds sessions 1 to 3 that can be served, then one of each kind
// that cannot: ended (4), held (5), claimed by another (6), gone (7).
func newProbeStub() (*probeRepoStub, []connectorDeliveryValidSession, []int64) {
	at := time.Unix(1700000000, 0)
	open := func(id int64) domain.DeliverySessionState {
		return domain.DeliverySessionState{SessionID: id, AgentID: 100 + id, Deliverer: "connector"}
	}
	ended, held, other := open(4), open(5), open(6)
	ended.EndedAt, held.HeldAt, other.Deliverer = &at, &at, "other"
	repo := &probeRepoStub{
		states: map[int64]domain.DeliverySessionState{1: open(1), 2: open(2), 3: open(3), 4: ended, 5: held, 6: other},
		items: map[int64][]domain.DeliveryItem{
			2: {{Kind: "message", MessageID: 12}},
			3: {{Kind: "breadcrumb", BreadcrumbID: 7}},
		},
	}
	var valid []connectorDeliveryValidSession
	var ids []int64
	for id := int64(1); id <= 7; id++ {
		valid = append(valid, connectorDeliveryValidSession{
			state:    domain.DeliverySessionState{SessionID: id},
			afterMsg: 10 * id, afterBC: id,
		})
		ids = append(ids, id)
	}
	return repo, valid, ids
}

func collectProbed(t *testing.T, repo *probeRepoStub, valid []connectorDeliveryValidSession, ids []int64, log *bytes.Buffer) ([]ConnectorWaitSessionPage, bool) {
	t.Helper()
	svc := NewService(nil, Stores{Delivery: repo, DeliveryState: repo}, nil, nil, nil, nil, nil)
	if log != nil {
		svc.SetLogger(slog.New(slog.NewTextHandler(log, nil)))
	}
	pages, hasItems, err := svc.collectConnectorDeliveryPages(context.Background(), domain.Actor{UserID: 1}, valid, ids, 50)
	if err != nil {
		t.Fatalf("collect pages: %v", err)
	}
	return pages, hasItems
}

// Only servable sessions are probed, each with its own cursors, and only those
// the probe names are read. The pages are those of a read of every session.
func TestDeliveryProbeReadsOnlyPendingSessions(t *testing.T) {
	t.Parallel()
	repo, valid, ids := newProbeStub()
	repo.pending = map[int64]bool{2: true, 3: true}
	pages, hasItems := collectProbed(t, repo, valid, ids, nil)

	want := []orchestrationports.DeliveryProbe{
		{SessionID: 1, AgentID: 101, AfterMsgID: 10, AfterBCID: 1},
		{SessionID: 2, AgentID: 102, AfterMsgID: 20, AfterBCID: 2},
		{SessionID: 3, AgentID: 103, AfterMsgID: 30, AfterBCID: 3},
	}
	if len(repo.probes) != 1 || !reflect.DeepEqual(repo.probes[0], want) {
		t.Fatalf("probes = %+v, want %+v", repo.probes, want)
	}
	if !slices.Equal(repo.fetched, []int64{2, 3}) || !hasItems {
		t.Fatalf("fetched = %v, hasItems = %v", repo.fetched, hasItems)
	}

	everything, allValid, allIDs := newProbeStub()
	everything.pending = map[int64]bool{1: true, 2: true, 3: true}
	allPages, _ := collectProbed(t, everything, allValid, allIDs, nil)
	if !reflect.DeepEqual(pages, allPages) || len(pages) != 2 {
		t.Fatalf("pages = %+v, reading every session gives %+v", pages, allPages)
	}
}

func TestDeliveryProbeWithNothingPendingReadsNoSession(t *testing.T) {
	t.Parallel()
	repo, valid, ids := newProbeStub()
	pages, hasItems := collectProbed(t, repo, valid, ids, nil)
	if len(repo.probes) != 1 || len(repo.fetched) != 0 || len(pages) != 0 || hasItems {
		t.Fatalf("probes = %d, fetched = %v, pages = %+v", len(repo.probes), repo.fetched, pages)
	}
}

func TestDeliveryProbeFailureReadsEverySessionAndLogs(t *testing.T) {
	t.Parallel()
	repo, valid, ids := newProbeStub()
	repo.probeErr = errors.New("probe down")
	var log bytes.Buffer
	pages, hasItems := collectProbed(t, repo, valid, ids, &log)
	if !slices.Equal(repo.fetched, []int64{1, 2, 3}) || len(pages) != 2 || !hasItems {
		t.Fatalf("fetched = %v, pages = %+v", repo.fetched, pages)
	}
	if !strings.Contains(log.String(), "delivery probe failed") || !strings.Contains(log.String(), "probe down") {
		t.Fatalf("log = %q", log.String())
	}
}
