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
	structuresports.CrewRepository
	structuresports.CrewLockRepository
	structuresports.CrewSeatRepository
	structuresports.ChangeRepository
	structuresports.CallerRepository
	structuresports.OwnerRepository
	quietThreads
	record  domain.StructureRecord
	version domain.StructureVersion
	moved   domain.StructureLayout
	crews   []domain.CrewAtWork
	changes []domain.StructureChangeRecord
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

func (store *oneStructure) LockStructure(context.Context, int64, int64) error { return nil }

func (store *oneStructure) CreateCrew(_ context.Context, _ int64, crew domain.Crew) (int64, error) {
	crew.ID = 8
	store.crews = append(store.crews, domain.CrewAtWork{Crew: crew, Held: map[domain.SeatKey]int{"desk": 2}})
	return crew.ID, nil
}

func (store *oneStructure) ListStructureCrews(context.Context, int64, int64) ([]domain.CrewAtWork, error) {
	return store.crews, nil
}

func (store *oneStructure) RecordStructureChange(_ context.Context, _ int64, change domain.StructureChangeRecord) error {
	change.ID = 3
	change.Crews[0].CrewName = "Shop"
	store.changes = append(store.changes, change)
	return nil
}

func (store *oneStructure) ListStructureChanges(context.Context, int64, int64) ([]domain.StructureChangeRecord, error) {
	return store.changes, nil
}

func (store *oneStructure) ReadableDocumentTitles(context.Context, int64, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}

func call(store *oneStructure, actor domain.Actor, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Register(mux, structuresapp.NewService(directTx{}, structuresapp.Stores{
		Structures: store, Versions: store, Documents: store, Crews: store, Locks: store, Seats: store, Changes: store, Callers: store, Owners: store, Threads: store, ThreadEntries: store, CrewDocuments: store, Agreements: noAgreements{}, Attention: store, Works: store, Readable: store,
	}, fixedClock{}), nil)
	req := httptest.NewRequest(method, "/api/v3/ui"+path, strings.NewReader(body))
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
	created := call(store, owner, http.MethodPost, "/structures", `{`+draftText+`,"layout":{"seats":{"desk":{"x":4,"y":2}}}}`)
	const want = `{"id":5,"version":1,"state":"draft","structure":{"name":"Support","purpose":"",` +
		`"plan":{"seats":[{"key":"desk","name":"Front desk","levels":{"highest":"expert"},"held_by":"unlimited","questions_owner":false,"answer_within":"2h","sessions_end":"when_stopped"}]},` +
		`"layout":{"seats":{"desk":{"x":4,"y":2}}}},"documents":{},` +
		`"missing":{"why":"What the structure is for is empty, too long or on several lines.","what_to_do":"Say it on one line, 300 characters at most.",` +
		`"resource":"structure","fields":[{"name":"purpose","problem":"What the structure is for is empty, too long or on several lines."}],"plan_problem":{"code":"structure_purpose"}},"crews":[]}`
	if got := strings.TrimSpace(created.Body.String()); created.Code != http.StatusCreated || got != want {
		t.Errorf("created = %d %s\nwant %s", created.Code, got, want)
	}
	if read := call(store, owner, http.MethodGet, "/structures/5", ""); read.Code != http.StatusOK || read.Body.String() != created.Body.String() {
		t.Errorf("read = %d %s", read.Code, read.Body)
	}
	if moved := call(store, owner, http.MethodPut, "/structures/5/layout", `{"threads":{"daily":{"x":1,"y":1}}}`); moved.Code != http.StatusNoContent || store.moved.Threads["daily"].X != 1 {
		t.Errorf("moved = %d, %+v", moved.Code, store.moved)
	}
}

func TestTheHistoryLeavesOutTheOwnerAsAuthor(t *testing.T) {
	got := call(&oneStructure{}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodGet, "/structures/5/versions", "")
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
		{http.MethodGet, "/structures"}, {http.MethodPost, "/structures"}, {http.MethodGet, "/structures/5"}, {http.MethodPut, "/structures/5/layout"}, {http.MethodPost, "/structures/5/duplicate"},
		{http.MethodGet, "/structures/5/versions"}, {http.MethodPost, "/structures/5/versions"}, {http.MethodGet, "/structures/5/versions/1"}, {http.MethodPost, "/structures/5/versions/1/validate"},
		{http.MethodGet, "/structures/5/versions/2/comparison?from_version=1"}, {http.MethodGet, "/structures/5/changes"}, {http.MethodPost, "/structures/5/crews"},
		{http.MethodPost, "/crews/8/replace"}, {http.MethodPost, "/crews/8/remove"}, {http.MethodPost, "/crews/8/mode"}, {http.MethodPut, "/crews/8/documents"},
	} {
		if got := call(&oneStructure{}, agent, route.method, route.path, "{}"); got.Code != http.StatusForbidden {
			t.Errorf("%s %s by an agent = %d %s", route.method, route.path, got.Code, got.Body)
		}
	}
}

func TestAnUnknownFieldOfThePlanIsRefused(t *testing.T) {
	store := &oneStructure{}
	got := call(store, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodPost, "/structures", `{"name":"Support","plan":{"seats":[],"colour":"red"}}`)
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "colour") || store.record.ID != 0 {
		t.Errorf("created = %d %s", got.Code, got.Body)
	}
}

func TestAnInstalledCrewIsShownWithItsHistory(t *testing.T) {
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	plan := domain.StructurePlan{
		Seats: []domain.Seat{{
			Key: "desk", Name: "Front desk", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert},
			HeldBy: domain.PlanCount{AtMost: 2}, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped,
		}},
		Threads: []domain.PlanThread{{
			Key: "daily", Name: "Day to day", Goal: "Follow the work",
			Participants: []domain.PlanParticipant{
				{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
				{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent, WokenByAll: true},
			},
			End: domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
		}},
	}
	store := &oneStructure{
		record:  domain.StructureRecord{ID: 5, OwnerUserID: 1, LastVersion: 1},
		version: domain.StructureVersion{StructureID: 5, Number: 1, Name: "Support", Purpose: "Answers customers", Plan: plan},
	}
	installed := call(store, owner, http.MethodPost, "/structures/5/crews", `{"name":"Shop","version":1,"mode":"block","reason":"Opening"}`)
	const crews = `"crews":[{"id":8,"name":"Shop","version":1,"mode":"block","holders":{"desk":2}}]`
	if installed.Code != http.StatusCreated || !strings.Contains(installed.Body.String(), crews) {
		t.Errorf("installed = %d %s", installed.Code, installed.Body)
	}
	const want = `{"changes":[{"id":3,"gesture":"install","structure_id":5,"version":1,"created_at":"2027-01-04T09:00:00Z","reason":"Opening",` +
		`"crews":[{"id":8,"name":"Shop","mode":"block"}]}]}`
	if got := call(store, owner, http.MethodGet, "/structures/5/changes", ""); got.Code != http.StatusOK || strings.TrimSpace(got.Body.String()) != want {
		t.Errorf("changes = %d %s\nwant %s", got.Code, got.Body, want)
	}
	same := call(store, owner, http.MethodGet, "/structures/5/versions/1/comparison?from_version=1", "")
	if same.Code != http.StatusOK || strings.TrimSpace(same.Body.String()) != `{"effect":"none","changes":[],"ready":[]}` {
		t.Errorf("comparison = %d %s", same.Code, same.Body)
	}
	if got := call(store, owner, http.MethodGet, "/structures/5/versions/1/comparison", ""); got.Code != http.StatusUnprocessableEntity {
		t.Errorf("a comparison with nothing = %d %s", got.Code, got.Body)
	}
}

func TestNamingTheDocumentsOfACrewNeedsThem(t *testing.T) {
	got := call(&oneStructure{}, domain.Actor{Kind: domain.ActorOperator, UserID: 1}, http.MethodPut, "/crews/8/documents", "{}")
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "empty object") {
		t.Errorf("no documents = %d %s", got.Code, got.Body)
	}
}

func (store *oneStructure) ReadAttentionFacts(context.Context, int64, int64, time.Time) (domain.AttentionFacts, error) {
	return domain.AttentionFacts{}, nil
}

func (store *oneStructure) ReadCrewWork(context.Context, int64, domain.AskedGesture) (domain.CrewWork, bool, error) {
	return domain.CrewWork{}, false, nil
}

func (store *oneStructure) LoadThread(context.Context, int64) (domain.Thread, error) {
	return domain.Thread{}, nil
}

func (store *oneStructure) CanReadThread(context.Context, domain.Actor, int64) (bool, error) {
	return true, nil
}

type noAgreements struct {
	structuresports.AgreementRepository
}

func (noAgreements) ListPendingAgreements(context.Context, int64) ([]domain.CrewAgreement, error) {
	return nil, nil
}
