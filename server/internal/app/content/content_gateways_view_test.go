package content

import (
	"context"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type guestPaginationRepo struct {
	rows     []contentports.GatewayMessageRow
	gateways []domain.GatewayRecord
	calls    int
}

func (r *guestPaginationRepo) ListGatewayMessages(_ context.Context, _ int64, sinceMsgID *int64, afterID int64, limit int) ([]contentports.GatewayMessageRow, error) {
	r.calls++
	minID := afterID
	if sinceMsgID != nil && *sinceMsgID > minID {
		minID = *sinceMsgID
	}
	out := make([]contentports.GatewayMessageRow, 0, limit)
	for _, row := range r.rows {
		if row.Message.ID <= minID {
			continue
		}
		out = append(out, row)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (r *guestPaginationRepo) GatewayFileInReadableMessage(context.Context, int64, int64, *int64) (bool, error) {
	return false, nil
}

func (r *guestPaginationRepo) ListGatewayFileDeckIDs(context.Context, int64, int64) ([]int64, error) {
	return nil, nil
}

func (r *guestPaginationRepo) GatewayReplyTargetReadable(_ context.Context, _, _ int64, _ *int64) (bool, error) {
	return false, nil
}

func (r *guestPaginationRepo) ResolveThreadHumanAgentIDs(_ context.Context, _ domain.ThreadSummary, _ time.Time) ([]int64, error) {
	return nil, nil
}

func (r *guestPaginationRepo) AppendThreadRequest(_ context.Context, _ domain.ThreadSummary, _ int64, _, _ string, _ []byte, _ *int, _ []int64, _ time.Time) (int64, error) {
	return 0, nil
}

func (r *guestPaginationRepo) ListGateways(_ context.Context, _ int64) ([]domain.GatewayRecord, error) {
	return r.gateways, nil
}

func (r *guestPaginationRepo) GetGatewayByCodeHash(_ context.Context, _ string) (domain.GatewayRecord, error) {
	return domain.GatewayRecord{}, nil
}

func (r *guestPaginationRepo) ListManagedGateways(_ context.Context, _ int64) ([]domain.ManagedGateway, error) {
	return nil, nil
}

func (r *guestPaginationRepo) GetGatewayByID(_ context.Context, _ int64) (domain.GatewayRecord, error) {
	return domain.GatewayRecord{}, nil
}

func (r *guestPaginationRepo) ActivateGateway(_ context.Context, _ int64, _ string, _ time.Time) (domain.GatewayRecord, error) {
	return domain.GatewayRecord{}, nil
}

func (r *guestPaginationRepo) TouchGateway(_ context.Context, _ int64, _ time.Time) error {
	return nil
}

func guestVisibleMessageRow(id int64) contentports.GatewayMessageRow {
	return contentports.GatewayMessageRow{
		Message: domain.GatewayMessage{
			ID:           id,
			Kind:         domain.MessageKindMessage,
			Content:      fmt.Sprintf("msg-%d", id),
			Author:       "Agent",
			AuthorKind:   "agent",
			AuthorHandle: "agent",
		},
	}
}

func guestHiddenSystemRow(id int64) contentports.GatewayMessageRow {
	return contentports.GatewayMessageRow{
		Message: domain.GatewayMessage{
			ID:         id,
			Kind:       domain.MessageKindSystem,
			Content:    "Thread opened",
			Author:     "Odea",
			AuthorKind: "system",
		},
		Event: "opened",
	}
}

func TestReadGuestLinesFillsPagePastHiddenSystemLines(t *testing.T) {
	t.Parallel()
	gw := guestTestGateway()

	t.Run("fills full page when hidden system lines precede and interleave visible messages", func(t *testing.T) {
		t.Parallel()
		rows := []contentports.GatewayMessageRow{
			guestHiddenSystemRow(1),
		}
		const totalVisible = apiv3.PageLimitDefault + 2
		for i := 1; i <= totalVisible; i++ {
			id := int64(i + 1)
			if i == 25 {
				rows = append(rows, guestHiddenSystemRow(id))
				continue
			}
			rows = append(rows, guestVisibleMessageRow(id))
		}
		// Add one extra visible message so totalVisible visible messages exist.
		lastRowID := int64(totalVisible + 2)
		rows = append(rows, guestVisibleMessageRow(lastRowID))

		repo := &guestPaginationRepo{rows: rows}
		svc := NewService(nil, Stores{GatewayMessages: repo, GatewayRuntime: repo}, nil, nil, domain.SecretKeyRing{})

		page1, lastID1, more1, err := svc.readGuestLines(context.Background(), gw, 0)
		if err != nil {
			t.Fatalf("page 1 error: %v", err)
		}
		if len(page1) != apiv3.PageLimitDefault {
			t.Fatalf("page 1 len = %d, want %d", len(page1), apiv3.PageLimitDefault)
		}
		if !more1 {
			t.Fatalf("page 1 more = false, want true")
		}
		if lastID1 != page1[len(page1)-1].ID {
			t.Fatalf("page 1 lastID = %d, want %d", lastID1, page1[len(page1)-1].ID)
		}

		page2, lastID2, more2, err := svc.readGuestLines(context.Background(), gw, lastID1)
		if err != nil {
			t.Fatalf("page 2 error: %v", err)
		}
		if len(page2) != 2 {
			t.Fatalf("page 2 len = %d, want 2", len(page2))
		}
		if more2 {
			t.Fatalf("page 2 more = true, want false")
		}
		if lastID2 != lastRowID {
			t.Fatalf("page 2 lastID = %d, want %d", lastID2, lastRowID)
		}

		seen := make(map[int64]bool, totalVisible)
		for _, m := range append(page1, page2...) {
			if seen[m.ID] {
				t.Fatalf("duplicate message ID %d across pages", m.ID)
			}
			seen[m.ID] = true
		}
		if len(seen) != totalVisible {
			t.Fatalf("total unique visible messages = %d, want %d", len(seen), totalVisible)
		}
	})

	t.Run("exact page after hidden line sets more to false", func(t *testing.T) {
		t.Parallel()
		rows := []contentports.GatewayMessageRow{
			guestHiddenSystemRow(1),
		}
		for i := 1; i <= apiv3.PageLimitDefault; i++ {
			rows = append(rows, guestVisibleMessageRow(int64(i+1)))
		}
		repo := &guestPaginationRepo{rows: rows}
		svc := NewService(nil, Stores{GatewayMessages: repo, GatewayRuntime: repo}, nil, nil, domain.SecretKeyRing{})

		page, lastID, more, err := svc.readGuestLines(context.Background(), gw, 0)
		if err != nil {
			t.Fatalf("readGuestLines error: %v", err)
		}
		if len(page) != apiv3.PageLimitDefault {
			t.Fatalf("len = %d, want %d", len(page), apiv3.PageLimitDefault)
		}
		if more {
			t.Fatalf("more = true, want false")
		}
		if lastID != int64(apiv3.PageLimitDefault+1) {
			t.Fatalf("lastID = %d, want %d", lastID, apiv3.PageLimitDefault+1)
		}
	})

	t.Run("stops at pagesMax when all rows are hidden and keeps more true", func(t *testing.T) {
		t.Parallel()
		const hiddenCount = 20*apiv3.PageLimitDefault + 5
		rows := make([]contentports.GatewayMessageRow, 0, hiddenCount)
		for i := 1; i <= hiddenCount; i++ {
			rows = append(rows, guestHiddenSystemRow(int64(i)))
		}
		repo := &guestPaginationRepo{rows: rows}
		svc := NewService(nil, Stores{GatewayMessages: repo, GatewayRuntime: repo}, nil, nil, domain.SecretKeyRing{})

		page, lastID, more, err := svc.readGuestLines(context.Background(), gw, 0)
		if err != nil {
			t.Fatalf("readGuestLines error: %v", err)
		}
		if len(page) != 0 {
			t.Fatalf("len = %d, want 0", len(page))
		}
		if !more {
			t.Fatalf("more = false, want true")
		}
		if lastID != int64(20*apiv3.PageLimitDefault) {
			t.Fatalf("lastID = %d, want %d", lastID, 20*apiv3.PageLimitDefault)
		}
		if repo.calls != 20 {
			t.Fatalf("ListGatewayMessages calls = %d, want 20", repo.calls)
		}
	})
}
