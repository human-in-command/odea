package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
	"odea/server/internal/testgolden"
	"odea/shared/apiv3"
)

var uploadKeyRandom = regexp.MustCompile(`[0-9a-f]{32}`)

type uploadGoldenFake struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.ThreadMessageRepository
	contentports.AttachmentRepository
	ports.ObjectStore
	calls  []string
	fail   map[string]error
	state  apiv3.ThreadState
	stored int64
}

func (f *uploadGoldenFake) log(name, args string) error {
	f.calls = append(f.calls, strings.TrimSpace(name+" "+uploadKeyRandom.ReplaceAllString(args, "<random>")))
	return f.fail[name]
}

func (f *uploadGoldenFake) Now() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }

func (f *uploadGoldenFake) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	_ = f.log("tx.begin", "")
	if err := fn(ctx); err != nil {
		_ = f.log("tx.rollback", "")
		return err
	}
	return f.log("tx.commit", "")
}

func (f *uploadGoldenFake) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return f.WithinTx(ctx, fn)
}

func (f *uploadGoldenFake) GetThreadSummary(_ context.Context, id int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: id, State: string(f.state)}, f.log("GetThreadSummary", fmt.Sprint(id))
}

func (f *uploadGoldenFake) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, f.log("IsUserThreadMember", "")
}

func (f *uploadGoldenFake) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 4, f.log("EnsureHumanAgent", "")
}

func (f *uploadGoldenFake) AppendThreadMessage(
	_ context.Context, thread domain.ThreadSummary, kind string, author, session, _, _ *int64,
	text string, _ *int64, _ *string, _ json.RawMessage, _ time.Time,
) (int64, error) {
	return 90, f.log("AppendThreadMessage", fmt.Sprintf("thread=%d kind=%s author=%d session=%t %q", thread.ID, kind, *author, session != nil, text))
}

func (f *uploadGoldenFake) CreateAttachment(_ context.Context, a domain.Attachment, _ time.Time) (domain.Attachment, error) {
	msg := int64(0)
	if a.MessageID != nil {
		msg = *a.MessageID
	}
	a.ID = 50
	return a, f.log("CreateAttachment", fmt.Sprintf("thread=%d msg=%d name=%s type=%s size=%d sha=%.8s key=%s by=%d",
		a.ThreadID, msg, a.Name, a.ContentType, a.SizeBytes, a.SHA256, a.ObjectKey, a.CreatedBy))
}

func (f *uploadGoldenFake) Put(_ context.Context, key, contentType string, size int64, body io.Reader) (ports.ObjectMeta, error) {
	h := sha256.New()
	n, err := io.Copy(h, body)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	if f.stored != 0 {
		n = f.stored
	}
	meta := ports.ObjectMeta{Key: key, SizeBytes: n, SHA256: fmt.Sprintf("%x", h.Sum(nil))}
	return meta, f.log("Put", fmt.Sprintf("%s type=%s declared=%d read=%d sha=%.8s", key, contentType, size, n, meta.SHA256))
}

func (f *uploadGoldenFake) PutEncrypted(_ context.Context, key string, size int64, body io.Reader) (ports.ObjectMeta, error) {
	h := sha256.New()
	n, err := io.Copy(h, body)
	if err != nil {
		return ports.ObjectMeta{}, err
	}
	meta := ports.ObjectMeta{Key: key, SizeBytes: n, SHA256: fmt.Sprintf("%x", h.Sum(nil)), Encrypted: true}
	return meta, f.log("PutEncrypted", fmt.Sprintf("%s declared=%d read=%d sha=%.8s", key, size, n, meta.SHA256))
}

func (f *uploadGoldenFake) Delete(_ context.Context, key string) error {
	return f.log("Delete", key)
}

func TestUploadAttachmentGolden(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	large := strings.Repeat("a", 200)
	data := func(name, content string) UploadAttachmentInput {
		return UploadAttachmentInput{Name: name, Data: []byte(content), ContentType: "text/html"}
	}
	stream := func(name string, body io.Reader, size int64) UploadAttachmentInput {
		return UploadAttachmentInput{Name: name, Body: body, Size: size}
	}
	cases := []struct {
		name  string
		in    UploadAttachmentInput
		state apiv3.ThreadState
		fail  map[string]error
		size  int64
		store bool
	}{
		{name: "no object store", in: data("a.txt", "x"), store: true},
		{name: "closed thread before content", in: data("", ""), state: "closed"},
		{name: "declared too large before reading", in: stream("", iotest.ErrReader(boom), apiv3.AttachmentMaxBytes+1)},
		{name: "header read fails", in: stream("a.txt", iotest.ErrReader(boom), -1)},
		{name: "empty before name", in: data("", "")},
		{name: "empty stream", in: stream("", strings.NewReader(""), -1)},
		{name: "bad name", in: data("", "x")},
		{name: "buffered", in: data("Note.TXT", "hello")},
		{name: "long extension dropped", in: data("a.abcdefghijkl", "hello")},
		{name: "short stream", in: stream("a.txt", strings.NewReader("hi"), -1)},
		{name: "long stream", in: stream("a.txt", strings.NewReader(large), 200)},
		{name: "put fails", in: data("a.txt", "hello"), fail: map[string]error{"Put": boom}},
		{name: "stored too large", in: data("a.txt", "hello"), size: apiv3.AttachmentMaxBytes + 1},
		{name: "without carrier", in: UploadAttachmentInput{Name: "a.bin", Data: []byte{0, 1, 2}, SkipCarrierMessage: true}},
		{name: "carrier fails", in: data("a.txt", "hello"), fail: map[string]error{"AppendThreadMessage": boom}},
		{name: "metadata fails", in: data("a.txt", "hello"), fail: map[string]error{"CreateAttachment": boom}},
		{name: "commit fails", in: data("a.txt", "hello"), fail: map[string]error{"tx.commit": boom}},
	}
	type result struct {
		Case    string
		Outcome []string
		Calls   []string
	}
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "alice"}
	var got []result
	for _, c := range cases {
		f := &uploadGoldenFake{fail: c.fail, state: c.state, stored: c.size}
		var objects ports.ObjectStore = f
		if c.store {
			objects = nil
		}
		svc := NewService(f, Stores{Threads: f, ThreadAgents: f, ThreadMessages: f, Attachments: f}, objects, f, domain.SecretKeyRing{})
		att, err := svc.UploadAttachment(context.Background(), actor, 10, c.in)
		out := []string{}
		var ref *domain.Refusal
		switch {
		case errors.As(err, &ref):
			out = append(out, fmt.Sprintf("status %d code %s", ref.HTTPStatus(), ref.Code),
				"why "+ref.Why, "what "+ref.WhatToDo, fmt.Sprintf("kind %v fields %v", ref.Kind, ref.Fields))
		case err != nil:
			out = append(out, "error "+err.Error())
		default:
			out = append(out, fmt.Sprintf("ok id=%d name=%s size=%d", att.ID, att.Name, att.SizeBytes))
		}
		got = append(got, result{c.name, out, f.calls})
	}
	testgolden.Assert(t, "attachment_upload", got)
}

func TestUploadAttachmentNeverStoresPastTheCeiling(t *testing.T) {
	t.Parallel()
	f := &uploadGoldenFake{}
	svc := NewService(f, Stores{Threads: f, ThreadAgents: f, ThreadMessages: f, Attachments: f}, f, f, domain.SecretKeyRing{})
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "alice"}
	body := io.LimitReader(zeroBytes{}, apiv3.AttachmentMaxBytes+1000)
	_, err := svc.UploadAttachment(context.Background(), actor, 10, UploadAttachmentInput{Name: "a.bin", Body: body, Size: -1})
	if err == nil {
		t.Fatal("an upload past the ceiling was accepted")
	}
	if !bytes.Contains([]byte(strings.Join(f.calls, "\n")), []byte("Delete threads/10/")) {
		t.Fatalf("the refused object was not deleted: %v", f.calls)
	}
}

type zeroBytes struct{}

func (zeroBytes) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
