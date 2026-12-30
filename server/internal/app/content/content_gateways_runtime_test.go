package content

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type gatewayRuntimeStubTx struct{}

func (gatewayRuntimeStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (gatewayRuntimeStubTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type gatewayRuntimeStubRepo struct {
	contentports.GatewayRuntimeRepository
	contentports.ThreadScopeRepository
	contentports.ThreadMessageRepository
	contentports.GatewayMessageRepository
	gw           domain.GatewayRecord
	thread       domain.ThreadSummary
	replyOK      bool
	replyErr     error
	inserted     bool
	insertedWith *int64
}

func (r *gatewayRuntimeStubRepo) GetGatewayByID(_ context.Context, _ int64) (domain.GatewayRecord, error) {
	return r.gw, nil
}

func (r *gatewayRuntimeStubRepo) GetThreadSummary(_ context.Context, _ int64) (domain.ThreadSummary, error) {
	return r.thread, nil
}

func (r *gatewayRuntimeStubRepo) GatewayFileInReadableMessage(context.Context, int64, int64, *int64) (bool, error) {
	return false, nil
}

func (r *gatewayRuntimeStubRepo) ListGatewayFileDeckIDs(context.Context, int64, int64) ([]int64, error) {
	return nil, nil
}

func (r *gatewayRuntimeStubRepo) GatewayReplyTargetReadable(_ context.Context, _, _ int64, _ *int64) (bool, error) {
	if r.replyErr != nil {
		return false, r.replyErr
	}
	return r.replyOK, nil
}

func (r *gatewayRuntimeStubRepo) AppendThreadMessageWithReply(
	_ context.Context,
	_ domain.ThreadSummary,
	_ string,
	_ *int64,
	_ *int64,
	_ *int64,
	_ *int64,
	_ string,
	replyTo *int64,
	_ *int64,
	_ *string,
	_ json.RawMessage,
	_ time.Time,
) (int64, error) {
	r.inserted = true
	r.insertedWith = replyTo
	return 501, nil
}

func (r *gatewayRuntimeStubRepo) AppendThreadMessage(
	_ context.Context,
	_ domain.ThreadSummary,
	_ string,
	_ *int64,
	_ *int64,
	_ *int64,
	_ *int64,
	_ string,
	_ *int64,
	_ *string,
	_ json.RawMessage,
	_ time.Time,
) (int64, error) {
	r.inserted = true
	return 501, nil
}

func (r *gatewayRuntimeStubRepo) TouchGateway(_ context.Context, _ int64, _ time.Time) error {
	return nil
}

func newGatewayRuntimeTestService(repo *gatewayRuntimeStubRepo, clk ports.Clock) *Service {
	return NewService(gatewayRuntimeStubTx{}, Stores{
		GatewayRuntime:  repo,
		Threads:         repo,
		ThreadMessages:  repo,
		GatewayMessages: repo,
	}, nil, clk, domain.SecretKeyRing{})
}

func TestPostGatewayMessageReplyToGuards(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	since := int64(100)
	gwActor := domain.Actor{Kind: domain.ActorGateway, GatewayID: 1}
	baseGW := domain.GatewayRecord{
		ID:             1,
		ThreadID:       10,
		AgentID:        50,
		Name:           "Visitor",
		Permissions:    domain.GatewayPermissionReadWrite,
		ExpiresAt:      now.Add(time.Hour),
		SinceMessageID: &since,
	}

	t.Run("non-positive or pre-history reply_to returns 404 without inserting", func(t *testing.T) {
		t.Parallel()
		for _, badID := range []int64{0, -5, 99, 100} {
			repo := &gatewayRuntimeStubRepo{
				gw:     baseGW,
				thread: domain.ThreadSummary{ID: 10, State: "open"},
			}
			svc := newGatewayRuntimeTestService(repo, clk)
			_, _, err := svc.PostGatewayMessage(context.Background(), gwActor, "hello", &badID)
			var ref *domain.Refusal
			if !errors.As(err, &ref) || ref.Status != 404 || ref.Code != "unknown_reply_to" || repo.inserted {
				t.Fatalf("reply_to=%d: expected 404 unknown_reply_to without insert, got err=%v inserted=%v", badID, err, repo.inserted)
			}
		}
	})

	t.Run("cross-thread or missing reply_to returns 404 without inserting", func(t *testing.T) {
		t.Parallel()
		replyID := int64(250)
		repo := &gatewayRuntimeStubRepo{
			gw:      baseGW,
			thread:  domain.ThreadSummary{ID: 10, State: "open"},
			replyOK: false,
		}
		svc := newGatewayRuntimeTestService(repo, clk)
		_, _, err := svc.PostGatewayMessage(context.Background(), gwActor, "hello", &replyID)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 404 || ref.Code != "unknown_reply_to" || repo.inserted {
			t.Fatalf("expected 404 unknown_reply_to without insert, got err=%v inserted=%v", err, repo.inserted)
		}
	})

	t.Run("repository error fails closed without inserting", func(t *testing.T) {
		t.Parallel()
		replyID := int64(250)
		repo := &gatewayRuntimeStubRepo{
			gw:       baseGW,
			thread:   domain.ThreadSummary{ID: 10, State: "open"},
			replyErr: errors.New("db offline"),
		}
		svc := newGatewayRuntimeTestService(repo, clk)
		_, _, err := svc.PostGatewayMessage(context.Background(), gwActor, "hello", &replyID)
		if err == nil || repo.inserted {
			t.Fatalf("expected error without insert, got err=%v inserted=%v", err, repo.inserted)
		}
	})

	t.Run("readable reply_to in thread past since_msg_id succeeds", func(t *testing.T) {
		t.Parallel()
		replyID := int64(250)
		repo := &gatewayRuntimeStubRepo{
			gw:      baseGW,
			thread:  domain.ThreadSummary{ID: 10, State: "open"},
			replyOK: true,
		}
		svc := newGatewayRuntimeTestService(repo, clk)
		id, _, err := svc.PostGatewayMessage(context.Background(), gwActor, "hello", &replyID)
		if err != nil || id != 501 || !repo.inserted || repo.insertedWith == nil || *repo.insertedWith != 250 {
			t.Fatalf("expected success with reply_to=250, got id=%d err=%v insertedWith=%v", id, err, repo.insertedWith)
		}
	})
}
