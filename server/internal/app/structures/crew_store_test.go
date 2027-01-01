package structures

import (
	"context"
	"maps"
	"slices"
	"time"

	"odea/server/internal/domain"
)

func (store *memoryStore) CreateCrew(_ context.Context, _ int64, crew domain.Crew) (int64, error) {
	crew.ID = int64(len(store.crews) + 1)
	store.crews = append(store.crews, domain.CrewAtWork{Crew: crew, Held: map[domain.SeatKey]int{}})
	return crew.ID, nil
}

func (store *memoryStore) LockCrew(ctx context.Context, ownerUserID, crewID int64) (domain.CrewAtWork, error) {
	for _, crew := range store.crews {
		if crew.ID == crewID && crew.RemovedAt == nil {
			_, err := store.GetStructure(ctx, ownerUserID, crew.StructureID)
			return crew, err
		}
	}
	return domain.CrewAtWork{}, domain.ErrNotFound
}

func (store *memoryStore) GetCrew(ctx context.Context, ownerUserID, crewID int64) (domain.Crew, error) {
	crew, err := store.LockCrew(ctx, ownerUserID, crewID)
	return crew.Crew, err
}

func (store *memoryStore) ListStructureCrews(_ context.Context, _, structureID int64) ([]domain.CrewAtWork, error) {
	return slices.DeleteFunc(slices.Clone(store.crews), func(crew domain.CrewAtWork) bool {
		return crew.StructureID != structureID || crew.RemovedAt != nil
	}), nil
}

func (store *memoryStore) LockStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error) {
	return store.ListStructureCrews(ctx, ownerUserID, structureID)
}

func (store *memoryStore) LockRepositoryCrews(_ context.Context, _, repositoryID int64) (int, error) {
	already := 0
	for _, crew := range store.crews {
		if crew.RemovedAt == nil && crew.RepositoryID != nil && *crew.RepositoryID == repositoryID {
			already++
		}
	}
	return already, nil
}

func (store *memoryStore) UpdateCrew(_ context.Context, crew domain.Crew) error {
	store.crews[crew.ID-1].Crew = crew
	return nil
}

func (store *memoryStore) ListSeatSessions(context.Context, int64) (map[domain.SeatKey][]int64, error) {
	return maps.Clone(store.seated), nil
}

func (store *memoryStore) ListSeatHolders(context.Context, int64) (map[domain.SeatKey][]string, error) {
	return map[domain.SeatKey][]string{}, nil
}

func (store *memoryStore) GetOwnerHuman(context.Context, int64) (domain.WelcomeAskHuman, error) {
	name := "Alice"
	return domain.WelcomeAskHuman{Name: &name}, nil
}

func (store *memoryStore) EndOtherSeatHolds(_ context.Context, _ int64, kept []domain.SeatKey, _ time.Time) (map[domain.SeatKey][]int64, error) {
	store.kept = kept
	freed := maps.Clone(store.seated)
	maps.DeleteFunc(freed, func(seat domain.SeatKey, _ []int64) bool { return slices.Contains(kept, seat) })
	store.seated = maps.Clone(store.seated)
	maps.DeleteFunc(store.seated, func(seat domain.SeatKey, _ []int64) bool { return !slices.Contains(kept, seat) })
	return freed, nil
}

func (store *memoryStore) TellSession(_ context.Context, sessionID int64, line string, _ time.Time) error {
	store.told[sessionID] += line + "\n"
	return nil
}

func (store *memoryStore) GetStructureCaller(context.Context, int64, int64) (domain.StructureCaller, error) {
	return store.caller, nil
}

func (store *memoryStore) RecordStructureChange(_ context.Context, _ int64, change domain.StructureChangeRecord) error {
	store.changes = append(store.changes, change)
	return nil
}

func (store *memoryStore) ListStructureChanges(context.Context, int64, int64) ([]domain.StructureChangeRecord, error) {
	return slices.Clone(store.changes), nil
}

func (store *memoryStore) ListSeatLoads(_ context.Context, _ int64, seats []domain.SeatKey) (map[domain.SeatKey][]domain.SeatHolderLoad, error) {
	store.weighed = seats
	return store.loads, nil
}
