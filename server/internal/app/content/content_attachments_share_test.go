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

type shareFake struct {
	personalThreads
	contentports.ThreadAgentRepository
	contentports.ThreadMessageRepository
	contentports.AttachmentRepository
	att          domain.Attachment
	attErr       error
	hiddenThread int64
	text         string
	sharedOn     int64
}

func (f *shareFake) IsUserThreadMember(_ context.Context, threadID, _ int64) (bool, error) {
	return threadID != f.hiddenThread, nil
}

func (f *shareFake) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 4, nil
}

func (f *shareFake) GetAttachment(context.Context, int64, int64) (domain.Attachment, error) {
	return f.att, f.attErr
}

func (f *shareFake) AppendThreadMessage(
	_ context.Context, _ domain.ThreadSummary, _ string, _, _, _, _ *int64,
	text string, _ *int64, _ *string, _ json.RawMessage, _ time.Time,
) (int64, error) {
	f.text = text
	return 90, nil
}

func (f *shareFake) ShareAttachment(_ context.Context, messageID, _ int64) error {
	f.sharedOn = messageID
	return nil
}

func (f *shareFake) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (f *shareFake) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

func TestShareAttachment(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	live := domain.Attachment{ID: 20, ThreadID: 10, Name: "a.png", SizeBytes: 3, ContentType: "image/png"}
	archived := live
	archived.ArchivedAt = &now
	share := func(f *shareFake, destination, source int64, attID ...int64) (int64, error) {
		f.personalThreads = personalThreads{ownerUserID: 1}
		stores := Stores{Threads: f, ThreadAgents: f, ThreadMessages: f, Attachments: f, AttachmentShare: f}
		svc := NewService(f, stores, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
		id := int64(20)
		if len(attID) > 0 {
			id = attID[0]
		}
		_, msgID, err := svc.ShareAttachment(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, destination, source, id)
		return msgID, err
	}

	t.Run("links the file to a new message", func(t *testing.T) {
		t.Parallel()
		f := &shareFake{att: live}
		msgID, err := share(f, 11, 10)
		if err != nil || msgID != 90 || f.sharedOn != 90 {
			t.Fatalf("msg=%d shared=%d err=%v", msgID, f.sharedOn, err)
		}
		if f.text != "Shared from thread #10: a.png (3 B, image/png)" {
			t.Fatalf("text = %q", f.text)
		}
	})

	for name, f := range map[string]*shareFake{
		"unreadable source": {att: live, hiddenThread: 10},
		"unknown file":      {attErr: domain.ErrNotFound},
		"archived file":     {att: archived},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := share(f, 11, 10)
			var refusal *domain.Refusal
			want := domain.AttachmentShareSourceRefusal()
			if !errors.As(err, &refusal) || refusal.Code != want.Code || refusal.Why != want.Why || f.sharedOn != 0 {
				t.Fatalf("expected the uniform refusal, got %v (shared=%d)", err, f.sharedOn)
			}
		})
	}

	t.Run("non-positive identifiers are invalid", func(t *testing.T) {
		t.Parallel()
		for _, ids := range [][2]int64{{0, 20}, {-1, 20}, {10, 0}} {
			f := &shareFake{att: live}
			_, err := share(f, 11, ids[0], ids[1])
			var refusal *domain.Refusal
			if !errors.As(err, &refusal) || refusal.Code != domain.AttachmentShareIDRefusal().Code || f.sharedOn != 0 {
				t.Fatalf("ids %v: expected invalid input, got %v", ids, err)
			}
		}
	})

	t.Run("own thread is refused", func(t *testing.T) {
		t.Parallel()
		f := &shareFake{att: live}
		if _, err := share(f, 10, 12); err == nil || f.sharedOn != 0 {
			t.Fatalf("expected a refusal, got %v", err)
		}
	})
}
