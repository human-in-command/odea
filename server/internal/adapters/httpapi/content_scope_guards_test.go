package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	contentapp "odea/server/internal/app/content"
	messagingapp "odea/server/internal/app/messaging"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	contentports "odea/server/internal/ports/content"
	messagingports "odea/server/internal/ports/messaging"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testhttp"
)

type sseTargetsStubUIRepo struct {
	uiports.UIEventsRepository
	ownerID *int64
	teamID  *int64
}

func (r *sseTargetsStubUIRepo) GetThreadEventTargets(_ context.Context, _ int64) (*int64, *int64, error) {
	return r.ownerID, r.teamID, nil
}

func (r *sseTargetsStubUIRepo) ListThreadParticipantEventTargets(_ context.Context, _ int64) ([]uiports.UIThreadParticipantEventTarget, error) {
	return nil, nil
}

func TestPublishUIEventSkipsTeamChannelWhenNil(t *testing.T) {
	t.Parallel()
	owner := int64(3)
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	bus := testhttp.NewMemEventBus()

	uiRepo := &sseTargetsStubUIRepo{ownerID: &owner, teamID: nil}
	rt := &Router{deps: Dependencies{
		Clock:    clk,
		UI:       uiapp.NewService(uiapp.Stores{Events: uiRepo}, clk, "test"),
		EventBus: bus,
	}}

	subTeam, err := bus.Subscribe(context.Background(), httpx.UITeamEventChannel(9))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = subTeam.Close() }()
	subUser, err := bus.Subscribe(context.Background(), httpx.UIUserEventChannel(3))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = subUser.Close() }()

	rt.publishUIEvent(context.Background(), 42, domain.LiveMessagePosted{ThreadID: 42})

	select {
	case ev := <-subTeam.Events():
		t.Fatalf("unexpected team channel event when teamID is nil: %+v", ev)
	default:
	}
	select {
	case <-subUser.Events():
	default:
		t.Fatalf("expected user channel event")
	}
}

type remarkMaskStubContentRepo struct {
	target contentports.RemarkResolutionTarget
}

func (r *remarkMaskStubContentRepo) GetRemarkForResolution(_ context.Context, _, _ int64) (contentports.RemarkResolutionTarget, error) {
	return r.target, nil
}

func (r *remarkMaskStubContentRepo) ResolveBlockRemark(_ context.Context, _ int64, _ string, _ time.Time) error {
	return nil
}

func (r *remarkMaskStubContentRepo) ReopenBlockRemark(_ context.Context, _ int64) error {
	return nil
}

func (r *remarkMaskStubContentRepo) EnsureHumanAgent(_ context.Context, _ int64, _ string, _ time.Time) (int64, error) {
	return 10, nil
}

func (r *remarkMaskStubContentRepo) GetAgentOwnerUserID(_ context.Context, _ int64) (int64, error) {
	return 0, nil
}

func (r *remarkMaskStubContentRepo) EnsureGuestAgent(_ context.Context, _ int64, _ string, _ time.Time) (int64, error) {
	return 0, nil
}

func (r *remarkMaskStubContentRepo) AddThreadParticipant(_ context.Context, _, _ int64, _ *int64, _ string, _ time.Time) error {
	return nil
}

func (r *remarkMaskStubContentRepo) ListActiveParticipantSessionIDs(_ context.Context, _ int64) ([]int64, error) {
	return nil, nil
}

func (r *remarkMaskStubContentRepo) ListOpenParticipantSessionIDs(_ context.Context, _ int64) ([]int64, error) {
	return nil, nil
}

func (r *remarkMaskStubContentRepo) GetThreadDeckPolicy(_ context.Context, threadID int64, _ time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{ID: threadID}, nil
}

func (r *remarkMaskStubContentRepo) ResolveDeckID(_ context.Context, rawID int64) (int64, error) {
	return rawID, nil
}

func (r *remarkMaskStubContentRepo) ResolveLegacyDocumentDeckID(_ context.Context, legacyDocID int64) (int64, error) {
	return legacyDocID, nil
}

func (r *remarkMaskStubContentRepo) GetDeckPolicyInfo(_ context.Context, _ int64, _ time.Time) (contentports.DeckPolicyInfo, error) {
	return contentports.DeckPolicyInfo{}, nil
}

type remarkMaskStubMsgRepo struct {
	messagingports.ThreadReadRepository
	messagingports.UIPostContextRepository
	messagingports.ThreadIdentityLookupRepository
	ports.PublicAgentNameResolver
}

func (r *remarkMaskStubMsgRepo) LoadVisibleThread(_ context.Context, threadID, _ int64) (messagingports.VisibleThreadMeta, error) {
	return messagingports.VisibleThreadMeta{ID: threadID, State: "open"}, nil
}

func (r *remarkMaskStubMsgRepo) GetUserDisplayName(_ context.Context, _ int64) (string, error) {
	return "Alice", nil
}

func (r *remarkMaskStubMsgRepo) ListAgentIdentityRows(_ context.Context, _ []int64) ([]messagingports.AgentIdentityRaw, error) {
	return []messagingports.AgentIdentityRaw{
		{
			AgentID:          99,
			Name:             "secret-agent",
			DisplayName:      "partner-alias",
			Machine:          "internal-host.lan",
			AgentType:        "claude-code",
			Repo:             "private-repo",
			Handle:           "secret-agent@internal-host.lan",
			OwnerUserID:      2,
			OwnerDisplayName: "Partner",
		},
	}, nil
}

func (r *remarkMaskStubMsgRepo) ResolvePublicAgentNames(_ context.Context, _ []int64, _ map[int64]int64) map[int64]domain.PublicAgentName {
	return map[int64]domain.PublicAgentName{
		99: {Name: "partner-alias", Source: "display_name", Owner: "Partner"},
	}
}

type remarkMaskStubUIRepo struct {
	uiports.UISessionMetaRepository
}

func (r *remarkMaskStubUIRepo) EnsureHumanAgent(_ context.Context, _ int64, userLogin string) (int64, string, error) {
	return 10, userLogin + "@odea", nil
}

func TestHandleRemarkResolutionMasksForeignAuthor(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	contentRepo := &remarkMaskStubContentRepo{
		target: contentports.RemarkResolutionTarget{
			Remark: domain.BlockRemark{
				ID:       5,
				ThreadID: 10,
				Body:     "Check this",
				ByAgent:  99,
				Author: domain.ActorIdentity{
					AgentID:   99,
					Name:      "secret-agent",
					Machine:   "internal-host.lan",
					AgentType: "claude-code",
					Repo:      "private-repo",
				},
			},
			DeckOwner: 99,
			Deck:      contentports.LockedBlockDeck{DeckID: 1, OriginID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, OwnerAgent: 99},
		},
	}
	contentSvc := contentapp.NewService(nil, contentapp.Stores{
		RemarkResolves:     contentRepo,
		ThreadAgents:       contentRepo,
		DeckThreadPolicies: contentRepo,
	}, nil, clk, domain.SecretKeyRing{})
	contentSvc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
		return tid == 10, nil
	})

	rt := &Router{deps: Dependencies{
		Logger:    logger,
		Clock:     clk,
		Messaging: newRemarkMaskMessagingService(&remarkMaskStubMsgRepo{}, clk),
		Content:   contentSvc,
		UI:        uiapp.NewService(uiapp.Stores{SessionMeta: &remarkMaskStubUIRepo{}}, clk, "test"),
	}}

	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/threads/10/remarks/5/resolve", nil)
	req.SetPathValue("thread_id", "10")
	req.SetPathValue("remark_id", "5")
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, op))
	rec := httptest.NewRecorder()
	contenthttp.NewHandler(contenthttp.Deps{
		Logger:                 logger,
		Clock:                  clk,
		Content:                contentSvc,
		Reads:                  rt.reads(),
		LoadVisibleThread:      rt.loadVisibleThreadForContent,
		EnsureHumanAgent:       rt.ensureHumanAgent,
		LookupHumanDisplayName: rt.lookupHumanDisplayName,
	}).HandleResolveRemark(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Remark struct {
			Author httpx.ActorIdentityResponse `json:"author"`
		} `json:"remark"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Remark.Author.External == nil || !*resp.Remark.Author.External {
		t.Fatalf("expected foreign author to be masked as external, got %+v", resp.Remark.Author)
	}
	if resp.Remark.Author.Machine != nil || resp.Remark.Author.Repo != nil || resp.Remark.Author.Name == "secret-agent" {
		t.Fatalf("foreign author identity kept unmasked fields: %+v", resp.Remark.Author)
	}
}

type signedAttachmentStubMachRepo struct {
	authports.MachineTokenStore
	machineCalls int
}

func (f *signedAttachmentStubMachRepo) GetMachineByTokenHash(_ context.Context, _ string) (domain.Machine, domain.MachineToken, domain.User, error) {
	f.machineCalls++
	return domain.Machine{}, domain.MachineToken{}, domain.User{}, domain.ErrNotFound
}

func TestAuthMiddlewareSignedAttachmentDownloadRespectsExplicitHeaders(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	machRepo := &signedAttachmentStubMachRepo{}
	fakeAuth := &testhttp.FakeAuthRepo{}
	authSvc := authapp.NewService(testhttp.NoopTxManager{}, authapp.Stores{
		Sessions: fakeAuth,
		Machines: machRepo,
	}, clk)

	var reached []string
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = append(reached, r.URL.String())
		w.WriteHeader(http.StatusOK)
	})
	wrapped := authenticate(authSvc, logger)(inner)

	// A cookie-only signed attachment request skips cookie resolution in authMiddleware,
	// so that the handler checks ?token=.
	reqCookieOnly := httptest.NewRequest(http.MethodGet, "/api/v3/ui/threads/1/attachments/2/thumbnail?token=signed", nil)
	reqCookieOnly.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: "cookie-val"})
	rec1 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec1, reqCookieOnly)
	if rec1.Code != http.StatusOK || !slices.Equal(reached, []string{reqCookieOnly.URL.String()}) {
		t.Fatalf("cookie-only signed attachment request: code=%d reached=%v", rec1.Code, reached)
	}

	// An explicit X-Odea-Token header is still resolved, and rejected if invalid.
	reqWithToken := httptest.NewRequest(http.MethodGet, "/api/v3/threads/1/attachments/2?token=signed", nil)
	reqWithToken.Header.Set("X-Odea-Token", "invalid-token")
	rec2 := httptest.NewRecorder()
	wrapped.ServeHTTP(rec2, reqWithToken)
	if rec2.Code != http.StatusUnauthorized || machRepo.machineCalls == 0 {
		t.Fatalf("explicit invalid X-Odea-Token must be rejected with 401, got code=%d machineCalls=%d", rec2.Code, machRepo.machineCalls)
	}
}

func newRemarkMaskMessagingService(repo *remarkMaskStubMsgRepo, clk ports.Clock) *messagingapp.Service {
	return messagingapp.NewService(nil, messagingapp.Stores{
		ThreadRead:       repo,
		UIPostContext:    repo,
		ThreadIdentities: repo,
		PublicAgentNames: repo,
	}, nil, nil, clk)
}
