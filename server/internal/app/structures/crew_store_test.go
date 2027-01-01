package structures

import (
	"context"
	"maps"
	"slices"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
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

func (store *memoryStore) GetCrewAtWork(ctx context.Context, ownerUserID, crewID int64) (domain.CrewAtWork, error) {
	return store.LockCrew(ctx, ownerUserID, crewID)
}

func (store *memoryStore) GetCrew(ctx context.Context, ownerUserID, crewID int64) (domain.Crew, error) {
	crew, err := store.LockCrew(ctx, ownerUserID, crewID)
	return crew.Crew, err
}

func (store *memoryStore) ListStructureCrews(_ context.Context, _, structureID int64) ([]domain.CrewAtWork, error) {
	if store.unread != nil && !store.isWriting {
		return nil, store.unread
	}
	return slices.DeleteFunc(slices.Clone(store.crews), func(crew domain.CrewAtWork) bool {
		return crew.StructureID != structureID || crew.RemovedAt != nil
	}), nil
}

func (store *memoryStore) ListCrewsHeadingTo(ctx context.Context, _, structureID int64) ([]domain.CrewAtWork, error) {
	heads := map[int64]int64{}
	for _, crew := range store.crews {
		heads[crew.ID] = crew.StructureID
	}
	waiting, err := store.ListWaitingChanges(ctx)
	for _, change := range waiting {
		heads[change.CrewID] = change.StructureID
		if change.Gesture == domain.CrewChangeRemove {
			heads[change.CrewID] = 0
		}
	}
	return slices.DeleteFunc(slices.Clone(store.crews), func(crew domain.CrewAtWork) bool {
		return heads[crew.ID] != structureID || crew.RemovedAt != nil
	}), err
}

func (store *memoryStore) LockStructureCrews(ctx context.Context, ownerUserID, structureID int64) ([]domain.CrewAtWork, error) {
	return store.ListCrewsHeadingTo(ctx, ownerUserID, structureID)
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

func (store *memoryStore) RecordStructureChange(_ context.Context, _ int64, change domain.StructureChangeRecord) (int64, error) {
	change.ID = int64(len(store.changes) + 1)
	store.changes = append(store.changes, change)
	return change.ID, nil
}

func (store *memoryStore) CloseStructureChange(_ context.Context, _ int64, change domain.StructureChangeRecord, _ time.Time) error {
	kept := &store.changes[change.ID-1]
	if kept.State != domain.StructureChangePending {
		return domain.ErrConflict
	}
	kept.State, kept.Answer = change.State, change.Answer
	if change.State == domain.StructureChangeApplied {
		kept.Crews = change.Crews
	}
	return nil
}

func (store *memoryStore) GetStructureChange(ctx context.Context, ownerUserID, changeID int64) (domain.StructureChangeRecord, error) {
	if changeID < 1 || changeID > int64(len(store.changes)) {
		return domain.StructureChangeRecord{}, domain.ErrNotFound
	}
	_, err := store.GetStructure(ctx, ownerUserID, store.changes[changeID-1].StructureID)
	return store.changes[changeID-1], err
}

func (store *memoryStore) GetLastVersionChange(_ context.Context, _, structureID int64, number int) (domain.StructureChangeRecord, error) {
	for _, change := range slices.Backward(store.changes) {
		if change.StructureID == structureID && change.Version == number && (change.Gesture == domain.CrewChangeEditDraft || change.Gesture == domain.CrewChangeValidate) {
			return change, nil
		}
	}
	return domain.StructureChangeRecord{}, domain.ErrNotFound
}

func (store *memoryStore) Publish(_ context.Context, channel string, event ports.Event) error {
	if store.isWriting {
		channel = "before the commit"
	}
	store.signals = append(store.signals, channel+" "+event.Type)
	return nil
}

func (store *memoryStore) ListStructureChanges(context.Context, int64, int64) ([]domain.StructureChangeRecord, error) {
	return slices.Clone(store.changes), nil
}

func (store *memoryStore) ListSeatLoads(_ context.Context, _ int64, seats []domain.SeatKey) (map[domain.SeatKey][]domain.SeatHolderLoad, error) {
	store.weighed = seats
	return store.loads, nil
}

func (store *memoryStore) ListPendingStructureChanges(ctx context.Context, ownerUserID int64, structureIDs, crewIDs []int64) ([]domain.StructureChangeRecord, error) {
	return slices.DeleteFunc(slices.Clone(store.changes), func(change domain.StructureChangeRecord) bool {
		if _, err := store.GetStructure(ctx, ownerUserID, change.StructureID); err != nil || change.State != domain.StructureChangePending {
			return true
		}
		isEvery := structureIDs == nil && crewIDs == nil
		return !isEvery && !slices.Contains(structureIDs, change.StructureID) &&
			!slices.ContainsFunc(change.Crews, func(asked domain.StructureChangeCrew) bool { return slices.Contains(crewIDs, asked.CrewID) })
	}), nil
}
