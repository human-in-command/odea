package structures

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	structuresports "odea/server/internal/ports/structures"
)

const draftText = `"name":"Support","purpose":"","plan":{"seats":[{"key":"desk","name":"Front desk","levels":{"highest":"expert"},` +
	`"held_by":"unlimited","questions_owner":false,"sessions_end":"when_stopped"}]}`

var written = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return written }

type directTx struct{ ports.TxManager }

func (directTx) WithinTx(ctx context.Context, run func(context.Context) error) error { return run(ctx) }

type oneStructure struct {
	structuresports.StructureRepository
	structuresports.VersionRepository
	record  domain.StructureRecord
	version domain.StructureVersion
	moved   domain.StructureLayout
}

func (store *oneStructure) CreateStructure(_ context.Context, record domain.StructureRecord, first domain.StructureVersion) (int64, error) {
	store.record, store.version = record, first
	store.record.ID, store.record.LastVersion, store.version.Number = 5, 1, 1
	return 5, nil
}

func (store *oneStructure) GetStructure(_ context.Context, ownerUserID, structureID int64) (domain.StructureRecord, error) {
	if store.record.ID != structureID || store.record.OwnerUserID != ownerUserID {
		return domain.StructureRecord{}, domain.ErrNotFound
	}
	return store.record, nil
}

func (store *oneStructure) GetStructureVersion(context.Context, int64, int64, int) (domain.StructureVersion, error) {
	return store.version, nil
}

func (store *oneStructure) SaveStructureLayout(_ context.Context, _, _ int64, layout domain.StructureLayout) error {
	store.moved = layout
	return nil
}

func (store *oneStructure) ListStructureHistory(context.Context, int64, int64) ([]domain.StructureHistoryEntry, error) {
	return []domain.StructureHistoryEntry{
		{Number: 2, State: domain.StructureVersionDraft, CreatedAt: written, Reason: "Sort", Author: &domain.StructureAuthor{SessionID: 9, SessionCode: "aaaaa", Agent: "helper@host"}},
		{Number: 1, State: domain.StructureVersionValidated, CreatedAt: written, ValidatedAt: &written},
	}, nil
}

func (store *oneStructure) ReadableDocumentTitles(context.Context, int64, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}

func call(store *oneStructure, actor domain.Actor, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Register(mux, structuresapp.NewService(directTx{}, store, store, store, fixedClock{}), nil)
	req := httptest.NewRequest(method, "/api/v3/ui/structures"+path, strings.NewReader(body))
	resp := httptest.NewRecorder()
	mux.ServeHTTP(resp, req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor)))
	return resp
}

func TestRegisterNeedsAMuxAndAService(t *testing.T) {
	if Register(nil, &structuresapp.Service{}, nil) != nil || Register(http.NewServeMux(), nil, nil) != nil {
		t.Error("routes are mounted without a mux or a service")
	}
}

func TestAnUnfinishedDraftIsAnsweredWithWhatItLacks(t *testing.T) {
	store := &oneStructure{}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	created := call(store, owner, http.MethodPost, "", `{`+draftText+`,"layout":{"seats":{"desk":{"x":4,"y":2}}}}`)
	const want = `{"id":5,"version":1,"state":"draft","structure":{"name":"Support","purpose":"",` +
		`"plan":{"seats":[{"key":"desk","name":"Front desk","levels":{"highest":"expert"},"held_by":"unlimited","questions_owner":false,"answer_within":"2h","sessions_end":"when_stopped"}]},` +
		`"layout":{"seats":{"desk":{"x":4,"y":2}}}},"documents":{},` +
		`"missing":{"why":"What the structure is for is empty, too long or on several lines.","what_to_do":"Say it on one line, 300 characters at most.",` +
		`"resource":"structure","fields":[{"name":"purpose","problem":"What the structure is for is empty, too long or on several lines."}]},"crews":[]}`
	if got := strings.TrimSpace(created.Body.String()); created.Code != http.StatusCreated || got != want {
		t.Errorf("created = %d %s\nwant %s", created.Code, got, want)
	}
	if read := call(store, owner, http.MethodGet, "/5", ""); read.Code != http.StatusOK || read.Body.String() != created.Body.String() {
		t.Errorf("read = %d %s", read.Code, read.Body)
	}
	if moved := call(store, owner, http.MethodPut, "/5/layout", `{"threads":{"daily":{"x":1,"y":1}}}`); moved.Code != http.StatusNoContent || store.moved.Threads["daily"].X != 1 {
		t.Errorf("moved = %d, %+v", moved.Code, store.moved)
	}
}

func TestTheHistoryLeavesOutTheOwnerAsAuthor(t *testing.T) {
	got := call(&oneStructure{}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodGet, "/5/versions", "")
	const want = `{"versions":[{"number":2,"state":"draft","created_at":"2027-01-04T09:00:00Z","reason":"Sort",` +
		`"author":{"session_id":9,"session_code":"aaaaa","agent":"helper@host"}},` +
		`{"number":1,"state":"validated","created_at":"2027-01-04T09:00:00Z","validated_at":"2027-01-04T09:00:00Z"}]}`
	if body := strings.TrimSpace(got.Body.String()); got.Code != http.StatusOK || body != want {
		t.Errorf("history = %d %s\nwant %s", got.Code, body, want)
	}
}

func TestEveryRouteIsForTheOwnerAlone(t *testing.T) {
	agent := domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodPost, ""}, {http.MethodGet, "/5"}, {http.MethodPut, "/5/layout"}, {http.MethodPost, "/5/duplicate"},
		{http.MethodGet, "/5/versions"}, {http.MethodPost, "/5/versions"}, {http.MethodGet, "/5/versions/1"}, {http.MethodPost, "/5/versions/1/validate"},
	} {
		if got := call(&oneStructure{}, agent, route.method, route.path, "{}"); got.Code != http.StatusForbidden {
			t.Errorf("%s %s by an agent = %d %s", route.method, route.path, got.Code, got.Body)
		}
	}
}

func TestAnUnknownFieldOfThePlanIsRefused(t *testing.T) {
	store := &oneStructure{}
	got := call(store, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodPost, "", `{"name":"Support","plan":{"seats":[],"colour":"red"}}`)
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "colour") || store.record.ID != 0 {
		t.Errorf("created = %d %s", got.Code, got.Body)
	}
}
