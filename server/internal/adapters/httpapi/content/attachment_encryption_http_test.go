package content

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/adapters/s3"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type httpEncAttStubRepo struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.ThreadMessageRepository
	mu          sync.Mutex
	nextID      int64
	nextMsgID   int64
	attachments map[int64]domain.Attachment
}

func (r *httpEncAttStubRepo) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *httpEncAttStubRepo) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

func (r *httpEncAttStubRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: threadID, State: "open", Scope: "personal"}, nil
}

func (r *httpEncAttStubRepo) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *httpEncAttStubRepo) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 7, nil
}

func (r *httpEncAttStubRepo) AppendThreadMessage(context.Context, domain.ThreadSummary, string, *int64, *int64, *int64, *int64, string, *int64, *string, json.RawMessage, time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextMsgID++
	return r.nextMsgID, nil
}

func (r *httpEncAttStubRepo) AppendThreadSystemMessage(context.Context, domain.ThreadSummary, *int64, *int64, string, string, json.RawMessage, time.Time) (int64, error) {
	return 0, nil
}

func (r *httpEncAttStubRepo) CreateAttachment(_ context.Context, att domain.Attachment, now time.Time) (domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.nextID
	r.nextID++
	att.ID = id
	att.CreatedAt = now
	r.attachments[id] = att
	return att, nil
}

func (r *httpEncAttStubRepo) GetAttachment(_ context.Context, threadID, attID int64) (domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	att, ok := r.attachments[attID]
	if !ok || att.ThreadID != threadID {
		return domain.Attachment{}, domain.ErrNotFound
	}
	return att, nil
}

func (r *httpEncAttStubRepo) ListAttachments(_ context.Context, threadID int64, _ bool, _ int) ([]domain.Attachment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Attachment
	for id := int64(1); id < r.nextID; id++ {
		if att, ok := r.attachments[id]; ok && att.ThreadID == threadID {
			out = append(out, att)
		}
	}
	return out, nil
}

func (r *httpEncAttStubRepo) ListHumanSelfAgentIDs(context.Context, int64) (map[int64]struct{}, error) {
	return nil, nil
}

func (r *httpEncAttStubRepo) ListDeckInboxRows(context.Context, int64, *int64, []int64, domain.DeckInboxScope) ([]contentports.DeckInboxQueryRow, error) {
	return nil, nil
}

func (r *httpEncAttStubRepo) ListDeckToReviewBlocks(context.Context, []int64) ([]contentports.DeckToReviewBlockRow, error) {
	return nil, nil
}

func (r *httpEncAttStubRepo) ListDeckNewsRefs(context.Context, int64, []int64) ([]contentports.DeckNewsRef, error) {
	return nil, nil
}

func (r *httpEncAttStubRepo) ListDeckPreviewBlocks(context.Context, []int64) ([]contentports.DeckPreviewBlockRow, error) {
	return nil, nil
}

func (r *httpEncAttStubRepo) ListAttachmentParentDecks(context.Context, []int64) (map[int64]contentports.AttachmentDeckInfo, error) {
	return map[int64]contentports.AttachmentDeckInfo{}, nil
}

func TestHTTPEncryptedAttachmentRangeThumbnailAndPreview(t *testing.T) {
	t.Parallel()
	ring, err := domain.NewSecretKeyRingFromHex("v1", strings.Repeat("5a", 32))
	if err != nil {
		t.Fatalf("ring: %v", err)
	}
	repo := &httpEncAttStubRepo{
		nextID:      1,
		nextMsgID:   10,
		attachments: make(map[int64]domain.Attachment),
	}
	objStore := s3.NewMemoryObjectStore()
	clk := ports.NewFakeClock(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))
	svc := contentapp.NewService(repo, contentapp.Stores{
		Threads:        repo,
		ThreadAgents:   repo,
		ThreadMessages: repo,
		Attachments:    repo,
		UIDocReads:     repo,
	}, objStore, clk, ring)
	svc.SetContentEncryption(domain.ContentEncryptionOn)

	mux := http.NewServeMux()
	h := NewHandler(Deps{
		Clock:                      clk,
		Logger:                     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DBReady:                    true,
		ThumbCache:                 httpx.NewThumbnailCache(4<<20, 32),
		Content:                    svc,
		LoadVisibleThread:          func(context.Context, int64, int64) (domain.ThreadSummary, error) { return domain.ThreadSummary{}, nil },
		EnsureHumanAgent:           func(context.Context, domain.Actor) (int64, string, error) { return 7, "alice", nil },
		LookupHumanDisplayName:     func(context.Context, int64) string { return "Alice" },
		PublishThreadMessageWakeup: func(context.Context, int64, int64, string) {},
		WakeHibernatedThread:       func(context.Context, int64) {},
		WakeHibernatedLine:         func(context.Context, int64, int64) {},
		ListGuestMessageMeta:       func(context.Context, []int64) ([]GuestMessageMetaRow, error) { return nil, nil },
		LoadDeckReaders:            func(context.Context, int64, []int64) (map[int64]domain.DeckReader, error) { return nil, nil },
	})
	h.registerDocumentAndAttachmentRoutes(mux)

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "alice"}
	withActor := func(req *http.Request) *http.Request {
		return req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	}

	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for y := 0; y < 240; y++ {
		for x := 0; x < 320; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	pngBytes := pngBuf.Bytes()

	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, err := mw.CreateFormFile("file", "secret-chart.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(pngBytes); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	upReq := withActor(httptest.NewRequest(http.MethodPost, "/api/v3/threads/12/attachments", &mp))
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upRec := httptest.NewRecorder()
	mux.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, body = %s", upRec.Code, upRec.Body.String())
	}
	var upResp attachmentUploadResponse
	if err := json.Unmarshal(upRec.Body.Bytes(), &upResp); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	if upResp.Attachment.Name != "secret-chart.png" || upResp.Attachment.Size != int64(len(pngBytes)) {
		t.Fatalf("unexpected upload response: %+v", upResp.Attachment)
	}

	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, withActor(httptest.NewRequest(http.MethodGet, "/api/v3/threads/12/attachments", nil)))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d", listRec.Code)
	}
	var listResp attachmentListResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listResp.Items) != 1 || listResp.Items[0].Name != "secret-chart.png" {
		t.Fatalf("list items = %+v", listResp.Items)
	}

	dlRec := httptest.NewRecorder()
	mux.ServeHTTP(dlRec, withActor(httptest.NewRequest(http.MethodGet, "/api/v3/threads/12/attachments/1", nil)))
	if dlRec.Code != http.StatusOK || !bytes.Equal(dlRec.Body.Bytes(), pngBytes) {
		t.Fatalf("download status=%d len=%d want=%d", dlRec.Code, dlRec.Body.Len(), len(pngBytes))
	}

	rangeReq := withActor(httptest.NewRequest(http.MethodGet, "/api/v3/threads/12/attachments/1", nil))
	rangeReq.Header.Set("Range", "bytes=10-49")
	rangeRec := httptest.NewRecorder()
	mux.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("range status = %d, want 206", rangeRec.Code)
	}
	if !bytes.Equal(rangeRec.Body.Bytes(), pngBytes[10:50]) {
		t.Fatalf("range bytes mismatch")
	}

	thumbRec := httptest.NewRecorder()
	mux.ServeHTTP(thumbRec, withActor(httptest.NewRequest(http.MethodGet, "/api/v3/threads/12/attachments/1/thumbnail?size=s", nil)))
	if thumbRec.Code != http.StatusOK {
		t.Fatalf("thumbnail status = %d, body = %s", thumbRec.Code, thumbRec.Body.String())
	}
	if _, _, err := image.Decode(bytes.NewReader(thumbRec.Body.Bytes())); err != nil {
		t.Fatalf("thumbnail decode: %v", err)
	}

	prevRec := httptest.NewRecorder()
	mux.ServeHTTP(prevRec, withActor(httptest.NewRequest(http.MethodGet, "/api/v3/threads/12/attachments/1/preview", nil)))
	if prevRec.Code != http.StatusOK {
		t.Fatalf("preview status = %d, body = %s", prevRec.Code, prevRec.Body.String())
	}
	var prev attachmentPreviewImageResponse
	if err := json.Unmarshal(prevRec.Body.Bytes(), &prev); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if prev.State != "ready" || prev.Width != 320 || prev.Height != 240 || prev.Name != "secret-chart.png" {
		t.Fatalf("preview = %+v", prev)
	}
}
