package structures

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

var (
	alice   = domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	bob     = domain.Actor{Kind: domain.ActorOperator, UserID: 2}
	helper  = domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: 40}
	testNow = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return testNow }

type memoryTx struct {
	ports.TxManager
	store *memoryStore
}

func (tx memoryTx) WithinTx(ctx context.Context, run func(context.Context) error) error {
	before := *tx.store
	before.records, before.crews, before.changes = slices.Clone(before.records), slices.Clone(before.crews), slices.Clone(before.changes)
	before.versions, before.told = maps.Clone(before.versions), maps.Clone(before.told)
	for structureID, versions := range before.versions {
		before.versions[structureID] = slices.Clone(versions)
	}
	tx.store.isWriting = true
	err := run(ctx)
	tx.store.isWriting = false
	if err != nil {
		before.locked = tx.store.locked
		*tx.store = before
	}
	return err
}

type memoryStore struct {
	awaited         domain.AttentionFacts
	unreadAttention error
	isReadable      bool
	threadStore
	waitStore
	occupantStore
	records  []domain.StructureRecord
	versions map[int64][]domain.StructureVersion
	titles   map[int64]string
	locked   int
	crews    []domain.CrewAtWork
	changes  []domain.StructureChangeRecord
	caller   domain.StructureCaller
	seated   map[domain.SeatKey][]int64
	kept     []domain.SeatKey
	told     map[int64]string
	loads    map[domain.SeatKey][]domain.SeatHolderLoad
	weighed  []domain.SeatKey
	closed   bool
	unread   error
	sessions map[int64]int64
	places   map[int64]heldPlace
	liaisons []int64

	ports.EventBus
	isWriting bool
	signals   []string
}

func (store *memoryStore) CreateStructure(_ context.Context, record domain.StructureRecord, first domain.StructureVersion) (int64, error) {
	record.ID, record.LastVersion = int64(len(store.records)+1), 1
	first.StructureID, first.Number = record.ID, 1
	store.records = append(store.records, record)
	store.versions[record.ID] = []domain.StructureVersion{first}
	return record.ID, nil
}

func (store *memoryStore) LockStructure(ctx context.Context, ownerUserID, structureID int64) error {
	store.locked++
	_, err := store.GetStructure(ctx, ownerUserID, structureID)
	return err
}

func (store *memoryStore) GetStructure(_ context.Context, ownerUserID, structureID int64) (domain.StructureRecord, error) {
	for _, record := range store.records {
		if record.ID == structureID && record.OwnerUserID == ownerUserID {
			return store.withRequests(record), nil
		}
	}
	return domain.StructureRecord{}, domain.ErrNotFound
}

func (store *memoryStore) withRequests(record domain.StructureRecord) domain.StructureRecord {
	isHeld := func(number int) bool {
		return slices.ContainsFunc(store.changes, func(change domain.StructureChangeRecord) bool {
			return change.StructureID == record.ID && change.Version == number && change.Gesture == domain.CrewChangeEditDraft && change.State != domain.StructureChangeApplied
		})
	}
	for record.LastOpen = record.LastVersion; record.LastOpen > 0 && isHeld(record.LastOpen); {
		record.LastOpen--
	}
	for _, change := range store.changes {
		if change.StructureID == record.ID && change.Gesture == domain.CrewChangeValidate && change.Version == record.FollowedVersion() {
			record.IsHeldBack = change.State != domain.StructureChangeApplied
		}
	}
	return record
}

func (store *memoryStore) ListStructures(_ context.Context, ownerUserID int64) ([]domain.StructureRecord, error) {
	return slices.DeleteFunc(slices.Clone(store.records), func(record domain.StructureRecord) bool {
		return record.OwnerUserID != ownerUserID
	}), nil
}

func (store *memoryStore) SaveStructureLayout(ctx context.Context, ownerUserID, structureID int64, layout domain.StructureLayout) error {
	if _, err := store.GetStructure(ctx, ownerUserID, structureID); err != nil {
		return err
	}
	store.records[structureID-1].Layout = layout
	return nil
}

func (store *memoryStore) SetStructureArchived(ctx context.Context, ownerUserID, structureID int64, archivedAt *time.Time) error {
	if _, err := store.GetStructure(ctx, ownerUserID, structureID); err != nil {
		return err
	}
	store.records[structureID-1].ArchivedAt = archivedAt
	return nil
}

func (store *memoryStore) AddStructureVersion(_ context.Context, _ int64, version domain.StructureVersion) (int, error) {
	record := &store.records[version.StructureID-1]
	record.LastVersion++
	version.Number = record.LastVersion
	store.versions[record.ID] = append(store.versions[record.ID], version)
	return version.Number, nil
}

func (store *memoryStore) GetStructureVersion(_ context.Context, _, structureID int64, number int) (domain.StructureVersion, error) {
	if number < 1 || number > len(store.versions[structureID]) {
		return domain.StructureVersion{}, domain.ErrNotFound
	}
	return store.versions[structureID][number-1], nil
}

func (store *memoryStore) ListStructureHistory(ctx context.Context, ownerUserID, structureID int64) ([]domain.StructureHistoryEntry, error) {
	if _, err := store.GetStructure(ctx, ownerUserID, structureID); err != nil {
		return nil, err
	}
	return make([]domain.StructureHistoryEntry, len(store.versions[structureID])), nil
}

func (store *memoryStore) ValidateStructureVersion(_ context.Context, _, structureID int64, number int, now time.Time) error {
	store.versions[structureID][number-1].ValidatedAt = &now
	store.records[structureID-1].LastValidated = number
	return nil
}

func (store *memoryStore) ReadableDocumentTitles(_ context.Context, _ int64, documentIDs []int64) (map[int64]string, error) {
	titles := map[int64]string{}
	for _, documentID := range documentIDs {
		if title, readable := store.titles[documentID]; readable {
			titles[documentID] = title
		}
	}
	return titles, nil
}

func (store *memoryStore) ListDocumentThreads(_ context.Context, documentIDs []int64) (map[int64][]int64, error) {
	threads := map[int64][]int64{}
	for _, documentID := range documentIDs {
		threads[documentID] = []int64{300, 300 + documentID}
	}
	return threads, nil
}

func (store *memoryStore) ThreadReadAccess(_ context.Context, actor domain.Actor, threadID int64) (domain.ThreadReadAccess, error) {
	if actor != helper || threadID != 307 {
		return domain.NoThreadReadAccess(), nil
	}
	if store.closed {
		return domain.ThreadReadAccess{Level: domain.ThreadReadFree}, nil
	}
	return domain.ThreadReadAccess{Level: domain.ThreadReadParticipant}, nil
}

func newBench() (*Service, *memoryStore) {
	store := &memoryStore{versions: map[int64][]domain.StructureVersion{}, titles: map[int64]string{7: "House rules"}, told: map[int64]string{}, sessions: map[int64]int64{}, places: map[int64]heldPlace{}, threadStore: threadStore{named: map[int64]map[domain.PlanDocumentKey]int64{}}}
	store.caller.Sessions = []int64{helper.SessionID}
	agreements := &agreementStore{memoryStore: store}
	return NewService(memoryTx{store: store}, Stores{
		Structures: store, Versions: store, Documents: store, ThreadAccess: store, Crews: store, Locks: store, Seats: store, Loads: store, Changes: store, Callers: store, Owners: store, Threads: store, ThreadEntries: store, ThreadLinks: store, CrewDocuments: store,
		PlanWakeups: store, Waiting: store, ReadyWaits: store, Places: store, Work: store, ThreadChanges: store, Occupants: store, Releases: store, RemovalPreview: store,
		Agreements: agreements, Relays: agreements, Attention: store, Works: agreements, Readable: store,
	}, store, fixedClock{}), store
}

func supportDraft() Draft {
	return Draft{
		Name: "Support", Purpose: "Answers customers", Documents: map[domain.PlanDocumentKey]int64{"rules": 7}, Reason: "First draft",
		Plan: domain.StructurePlan{
			Seats: []domain.Seat{{
				Key: "desk", Name: "Front desk", Levels: domain.SeatLevels{Highest: domain.CognitiveLevelExpert},
				HeldBy: domain.PlanCount{AtMost: 1}, AnswerWithin: domain.SeatAnswerWithinDefault, SessionsEnd: domain.SeatSessionEndsWhenStopped,
			}},
			Threads: []domain.PlanThread{{
				Key: "daily", Name: "Day to day", Goal: "Follow the work",
				Participants: []domain.PlanParticipant{
					{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
					{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent, WokenByAll: true},
				},
				Documents: []domain.PlanDocumentKey{"rules"},
				End:       domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever},
			}},
		},
	}
}

func wantRefusal(t *testing.T, moment string, err error, code apiv3.RefusalCode) {
	t.Helper()
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != code {
		t.Errorf("%s: %v, want %s", moment, err, code)
	}
}

func TestADraftIsCreatedSavedAndValidated(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	created, err := service.Create(ctx, helper, supportDraft(), domain.StructureLayout{Seats: map[domain.SeatKey]domain.SheetPosition{"desk": {X: 1}}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Version.Number != 1 || created.Missing != nil || created.Version.Documents["rules"] != 7 || created.DocumentTitles[7] != "House rules" ||
		*created.Version.AuthorSessionID != helper.SessionID || !created.Version.CreatedAt.Equal(testNow) {
		t.Errorf("created = %+v", created)
	}

	unfinished := supportDraft()
	unfinished.Purpose = ""
	saved, err := service.Save(ctx, alice, 1, 1, unfinished, false)
	if err != nil || saved.Version.Number != 2 || saved.Missing == nil || saved.Version.AuthorSessionID != nil {
		t.Errorf("unfinished = %+v, %v", saved, err)
	}
	_, err = service.Save(ctx, alice, 1, 1, supportDraft(), false)
	wantRefusal(t, "save on an older version", err, apiv3.CodeStaleVersion)
	_, err = service.Save(ctx, alice, 1, 2, unfinished, false)
	wantRefusal(t, "save without a change", err, apiv3.CodeStructureUnchanged)
	_, err = service.Validate(ctx, alice, 1, 2, 0, Decision{})
	wantRefusal(t, "validate an unfinished draft", err, apiv3.CodeInvalidField)
	_, err = service.Validate(ctx, helper, 1, 1, 0, Decision{})
	wantRefusal(t, "an agent validates without a reason", err, apiv3.CodeInvalidField)
	if store.records[0].LastValidated != 0 {
		t.Error("a refused validation was written")
	}

	if _, err = service.Save(ctx, alice, 1, 2, supportDraft(), false); err != nil {
		t.Fatalf("save a finished draft: %v", err)
	}
	store.locked = 0
	validated, err := service.Validate(ctx, alice, 1, 3, 0, Decision{})
	if err != nil || validated.Record.State() != domain.StructureVersionValidated || validated.Missing != nil || store.locked != 1 {
		t.Errorf("validated = %+v, %v, locked %d times", validated, err, store.locked)
	}
	_, err = service.Validate(ctx, alice, 1, 3, 0, Decision{})
	wantRefusal(t, "validate on an older reading", err, apiv3.CodeStaleVersion)
}

func TestADraftIsRefusedBeforeItIsStored(t *testing.T) {
	for name, spoil := range map[string]func(*Draft, *domain.StructureLayout){
		"no name":             func(draft *Draft, _ *domain.StructureLayout) { draft.Name = "" },
		"unknown key":         func(draft *Draft, _ *domain.StructureLayout) { draft.Documents["charter"] = 7 },
		"unreadable document": func(draft *Draft, _ *domain.StructureLayout) { draft.Documents["rules"] = 8 },
		"long reason": func(draft *Draft, _ *domain.StructureLayout) {
			draft.Reason = string(make([]byte, domain.StructureReasonMax+1))
		},
		"malformed position": func(_ *Draft, layout *domain.StructureLayout) {
			layout.Seats = map[domain.SeatKey]domain.SheetPosition{"Front desk": {}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			service, store := newBench()
			draft, layout := supportDraft(), domain.StructureLayout{}
			spoil(&draft, &layout)
			_, err := service.Create(context.Background(), alice, draft, layout)
			wantRefusal(t, "create", err, apiv3.CodeInvalidField)
			if len(store.records) != 0 {
				t.Error("the draft was stored")
			}
		})
	}
}

func TestACopyKeepsThePlanWithoutItsDocuments(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	layout := domain.StructureLayout{Seats: map[domain.SeatKey]domain.SheetPosition{"desk": {X: 5}, "gone": {X: 6}}}
	if _, err := service.Create(ctx, alice, supportDraft(), layout); err != nil {
		t.Fatalf("create: %v", err)
	}
	copied, err := service.Duplicate(ctx, alice, 1, "Second shop")
	if err != nil {
		t.Fatalf("duplicate: %v", err)
	}
	if copied.Record.ID != 2 || copied.Version.Name != "Second shop" || copied.Version.Purpose != "Answers customers" || copied.Version.Reason != "" ||
		len(copied.Version.Plan.Seats) != 1 || len(copied.Version.Documents) != 0 || len(copied.Record.Layout.Seats) != 1 || copied.Record.Layout.Seats["desk"].X != 5 {
		t.Errorf("copy = %+v", copied)
	}
	if len(store.versions[1][0].Documents) != 1 {
		t.Error("the copied structure lost its document")
	}
}

func TestTheStructureOfAnotherUserIsNotFound(t *testing.T) {
	service, _ := newBench()
	ctx := context.Background()
	if _, err := service.Create(ctx, alice, supportDraft(), domain.StructureLayout{}); err != nil {
		t.Fatalf("create: %v", err)
	}
	changed := supportDraft()
	changed.Purpose = "Takes over"
	for name, call := range map[string]func() error{
		"read":      func() error { _, err := service.Read(ctx, bob, 1); return err },
		"version":   func() error { _, err := service.ReadVersion(ctx, bob, 1, 1); return err },
		"history":   func() error { _, err := service.History(ctx, bob, 1); return err },
		"save":      func() error { _, err := service.Save(ctx, bob, 1, 1, changed, false); return err },
		"layout":    func() error { return service.SaveLayout(ctx, bob, 1, domain.StructureLayout{}) },
		"duplicate": func() error { _, err := service.Duplicate(ctx, bob, 1, "Mine"); return err },
		"validate":  func() error { _, err := service.Validate(ctx, bob, 1, 1, 0, Decision{}); return err },
	} {
		if err := call(); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: %v, want not found", name, err)
		}
	}
	if listed, err := service.List(ctx, bob, false); err != nil || len(listed) != 0 {
		t.Errorf("list = %+v, %v", listed, err)
	}
	if _, err := service.List(ctx, domain.Actor{Kind: domain.ActorMachine, UserID: 1}, false); err == nil {
		t.Error("a machine reads the structures")
	}
}
