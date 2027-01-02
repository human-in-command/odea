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
)

func (store *oneStructure) ListStructures(context.Context, int64) ([]domain.StructureRecord, error) {
	return []domain.StructureRecord{store.record}, nil
}

func (store *oneStructure) LockStructureCrews(context.Context, int64, int64) ([]domain.CrewAtWork, error) {
	return store.crews, nil
}

func (store *oneStructure) GetStructureCaller(context.Context, int64, int64) (domain.StructureCaller, error) {
	return domain.StructureCaller{Sessions: []int64{9}, CrewID: store.ofCrew, Seat: store.ofSeat}, nil
}

func (store *oneStructure) GetOwnerHuman(context.Context, int64) (domain.WelcomeAskHuman, error) {
	return domain.WelcomeAskHuman{}, nil
}

func (store *oneStructure) SetStructureArchived(_ context.Context, _, _ int64, archivedAt *time.Time) error {
	store.record.ArchivedAt = archivedAt
	return nil
}

func callAsAgent(store *oneStructure, method, path, body string) *httptest.ResponseRecorder {
	return callAs(store, domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 9}, method, path, body)
}

func callAs(store *oneStructure, actor domain.Actor, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Register(mux, structuresapp.NewService(directTx{}, structuresapp.Stores{
		Structures: store, Versions: store, Documents: store, Crews: store, Locks: store, Seats: store, Loads: store, Changes: store, Callers: store, Owners: store,
		Threads: store, ThreadEntries: store, CrewDocuments: store, Waiting: store, Places: store, Work: store, ThreadChanges: store, Occupants: store, Releases: store,
		Agreements: noAgreements{}, Attention: store, Works: store, Readable: store,
	}, nil, fixedClock{}), &httpx.ReadModel{Clock: fixedClock{}}, nil)
	req := httptest.NewRequest(method, "/api/v3"+path, strings.NewReader(body))
	resp := httptest.NewRecorder()
	mux.ServeHTTP(resp, req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor)))
	return resp
}

func TestAnAgentWritesAndReadsAStructure(t *testing.T) {
	store := &oneStructure{}
	created := callAsAgent(store, http.MethodPost, "/structures", `{"structure":{`+draftText+`,"layout":{"seats":{"desk":{"x":4,"y":2}}}},"reason":"Start"}`)
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), "is saved as a draft") || store.record.Layout.Seats["desk"].X != 4 || store.version.Reason != "Start" {
		t.Fatalf("created = %d %s", created.Code, created.Body)
	}
	read := callAsAgent(store, http.MethodGet, "/structures/5?version=1", "")
	const plan = `"structure":{"name":"Support","purpose":"","plan":{"seats":[{"key":"desk"`
	if got := read.Body.String(); read.Code != http.StatusOK || !strings.Contains(got, plan) || strings.Contains(got, `"layout"`) || !strings.Contains(got, `"hidden_crews":0`) {
		t.Errorf("read = %d %s", read.Code, got)
	}
	if listed := callAsAgent(store, http.MethodGet, "/structures", ""); listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"text":"#5 `) {
		t.Errorf("listed = %d %s", listed.Code, listed.Body)
	}
	same := callAsAgent(store, http.MethodPost, "/structures/5/versions", `{"structure":{`+draftText+`},"base_version":1,"reason":"Same"}`)
	if same.Code != http.StatusConflict || !strings.Contains(same.Body.String(), "structure_unchanged") {
		t.Errorf("sent back = %d %s", same.Code, same.Body)
	}
	for _, path := range []string{"/structures/5?version=x", "/structures/none"} {
		if got := callAsAgent(store, http.MethodGet, path, ""); got.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d %s", path, got.Code, got.Body)
		}
	}
}

func TestAnAgentAsksForAValidation(t *testing.T) {
	store := &oneStructure{}
	const withOwner = `],"threads":[{"key":"owner","name":"With the owner","goal":"Report.","end":{"kind":"never"},"participants":[` +
		`{"party":"owner","entry":"present","woken_by_all":true},{"party":"seat","seat":"desk","entry":"present","woken_by_all":true}]}]}`
	ready := strings.Replace(strings.Replace(draftText, `"purpose":""`, `"purpose":"Answers customers"`, 1), "]}", withOwner, 1)
	callAsAgent(store, http.MethodPost, "/structures", `{"structure":{`+ready+`}}`)
	store.crews = []domain.CrewAtWork{{Crew: domain.Crew{ID: 8, StructureID: 5, Version: 1, Name: "Shop", Mode: domain.CrewObserves}}}
	asked := callAsAgent(store, http.MethodPost, "/structures/5/versions/1/validate", `{"reason":"It held two weeks"}`)
	if got := asked.Body.String(); asked.Code != http.StatusCreated || !strings.Contains(got, `"version":1,"state":"pending"`) || !strings.Contains(got, `"text":"Asked, and the owner decides: request #`) {
		t.Errorf("asked = %d %s", asked.Code, got)
	}
	if bare := callAsAgent(store, http.MethodPost, "/structures/5/versions/1/validate", `{}`); bare.Code != http.StatusUnprocessableEntity {
		t.Errorf("asked without a reason = %d %s", bare.Code, bare.Body)
	}
}

func TestAnAgentAsksToArchiveAStructure(t *testing.T) {
	store := &oneStructure{}
	callAsAgent(store, http.MethodPost, "/structures", `{"structure":{`+draftText+`}}`)
	if bare := callAsAgent(store, http.MethodPost, "/structures/5/archive", `{}`); bare.Code != http.StatusUnprocessableEntity {
		t.Errorf("asked without a reason = %d %s", bare.Code, bare.Body)
	}
	asked := callAsAgent(store, http.MethodPost, "/structures/5/archive", `{"reason":"Nobody follows it"}`)
	if got := asked.Body.String(); asked.Code != http.StatusCreated || !strings.Contains(got, `"gesture":"archive"`) || !strings.Contains(got, "The structure stays in use until they agree.") {
		t.Errorf("asked = %d %s", asked.Code, got)
	}
	if store.record.ArchivedAt != nil {
		t.Error("the structure is archived before the owner answered")
	}
	owner := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	if done := callAs(store, owner, http.MethodPost, "/structures/5/archive", `{}`); done.Code != http.StatusCreated || store.record.ArchivedAt == nil {
		t.Errorf("archived by the owner without a reason = %d %s", done.Code, done.Body)
	}
}
