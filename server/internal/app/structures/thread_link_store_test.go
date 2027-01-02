package structures

import (
	"context"
	"slices"
	"time"

	"odea/server/internal/domain"
)

type linkStore struct {
	threads map[int64]domain.ThreadToLink
	people  []domain.ThreadLinkPerson
	locked  []int64
	written []int64
}

func (store *threadStore) LockThreadToLink(ctx context.Context, ownerUserID, threadID int64) error {
	store.links.locked = append(store.links.locked, threadID)
	if threadID <= int64(len(store.opened)) {
		return nil
	}
	_, err := store.FindThreadToLink(ctx, ownerUserID, threadID)
	return err
}

func (store *threadStore) FindThreadToLink(_ context.Context, ownerUserID, threadID int64) (domain.ThreadToLink, error) {
	found, known := store.links.threads[threadID]
	if !known || *found.Thread.OwnerUserID != ownerUserID {
		return domain.ThreadToLink{}, domain.ErrNotFound
	}
	return found, nil
}

func (store *threadStore) ListThreadLinkPeople(context.Context, int64, int64) ([]domain.ThreadLinkPerson, error) {
	return store.links.people, nil
}

func (store *threadStore) FindReplacedThread(_ context.Context, threadID int64) (domain.ReplacedThread, error) {
	opened := store.opened[threadID-1]
	return domain.ReplacedThread{
		ID: threadID, Subject: opened.thread.Subject, Closes: opened.origin.LinkedAt == nil && !slices.Contains(store.links.written, threadID),
	}, nil
}

func (store *threadStore) LinkThread(ctx context.Context, link domain.ThreadLink, now time.Time) error {
	if link.Replaced != nil {
		if err := store.LeaveStandingThreads(ctx, []int64{link.Replaced.ID}, now); err != nil {
			return err
		}
		store.opened[link.Replaced.ID-1].isClosed = link.Replaced.Closes
		if link.Replaced.Closes {
			for idx := range store.wakeups {
				if store.wakeups[idx].ThreadID == link.Replaced.ID && store.wakeups[idx].State == string(domain.WakeupStateActive) {
					finished := now
					store.wakeups[idx].State = string(domain.WakeupStateStopped)
					store.wakeups[idx].NextFireAt = nil
					store.wakeups[idx].EndReason = "thread_closed"
					store.wakeups[idx].FinishedAt = &finished
				}
			}
		}
	}
	origin := domain.CrewThreadOrigin{
		ThreadID: int64(len(store.opened) + 1), CrewID: link.CrewID, StructureID: link.StructureID, Version: link.Version,
		Kind: domain.StructureObjectThread, Key: link.Key, IsKept: true, LinkedAt: &now,
	}
	store.opened = append(store.opened, &openedThread{origin: origin, thread: store.links.threads[link.ThreadID].Thread, approved: link.Readers, reserved: link.IsReservedToOwner})
	found := store.links.threads[link.ThreadID]
	found.HasCrew = true
	store.links.threads[link.ThreadID] = found
	return nil
}

func (store *threadStore) KeepDetachedReaders(context.Context, int64, int64, []domain.SeatKey) error {
	return nil
}

func (store *threadStore) KeepThreadReaders(_ context.Context, threadID int64, readers []domain.ThreadReader) error {
	opened := store.opened[threadID-1]
	opened.approved = slices.DeleteFunc(slices.Clone(opened.approved), func(reader domain.ThreadReader) bool { return !slices.Contains(readers, reader) })
	return nil
}
