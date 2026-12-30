package content

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// --- Gateways runtime: activation, me/thread/wait/message/ask/document ---

const (
	gatewayActivateRateLimitMax    = 10
	gatewayActivateRateLimitWindow = 1 * time.Minute
)

type gatewayActivateLimiter struct {
	mu     sync.Mutex
	limits map[string]ports.RateLimitState
}

func (h *Handler) gatewayActivateFallbackLimiter() *gatewayActivateLimiter {
	if h.activateFallback == nil {
		h.activateFallback = &gatewayActivateLimiter{
			limits: make(map[string]ports.RateLimitState),
		}
	}
	return h.activateFallback
}

func (h *Handler) checkGatewayActivateRateLimit(ctx context.Context, r *http.Request) error {
	ip := strings.TrimSpace(httpx.ClientIP(r))
	if ip == "" {
		return nil
	}
	key := "gateway:activate:ip:" + ip
	now := time.Now().UTC()
	if h.deps.Clock != nil {
		now = h.deps.Clock.Now().UTC()
	}

	limiter := h.gatewayActivateFallbackLimiter()
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	var (
		st    ports.RateLimitState
		found bool
		// storeOK is false when the ephemeral store could not answer: the
		// counter then comes from the in-memory fallback and is not written back.
		storeOK = h.deps.Ephemeral != nil
	)
	if storeOK {
		existing, err := h.deps.Ephemeral.GetRateLimit(ctx, key)
		if err != nil {
			storeOK = false
		} else if existing != nil {
			st = *existing
			found = true
		}
	}
	if !storeOK {
		if existing, ok := limiter.limits[key]; ok {
			st = existing
			found = true
		}
	}

	if !found || now.Sub(st.UpdatedAt) >= gatewayActivateRateLimitWindow {
		st = ports.RateLimitState{
			Failures:  1,
			UpdatedAt: now,
			Until:     now.Add(gatewayActivateRateLimitWindow),
		}
	} else {
		if st.Failures >= gatewayActivateRateLimitMax {
			return domain.RateLimited(
				"Too many gateway activation attempts from this IP address.",
				"Wait a minute before trying again.",
			)
		}
		st.Failures++
	}

	if storeOK {
		_ = h.deps.Ephemeral.SetRateLimit(ctx, key, st, gatewayActivateRateLimitWindow)
	} else {
		pruneGatewayActivateFallbackLocked(limiter.limits, now)
		limiter.limits[key] = st
	}
	return nil
}

// pruneGatewayActivateFallbackLocked drops expired entries when the in-memory
// fallback limiter map grows past its cap. Callers hold the limiter lock.
func pruneGatewayActivateFallbackLocked(limits map[string]ports.RateLimitState, now time.Time) {
	if len(limits) <= 512 {
		return
	}
	for k, v := range limits {
		if now.Sub(v.UpdatedAt) >= gatewayActivateRateLimitWindow {
			delete(limits, k)
		}
	}
}

const (
	GatewayLoopMax    = 5
	gatewayLoopWindow = 20 * time.Second
)

type gatewayLoopState struct {
	after   int64
	count   int
	started time.Time
}

// EnterGuestListening marks gwID as actively waiting on a long-poll and returns a cleanup callback.
func (h *Handler) EnterGuestListening(gwID int64) func() {
	if gwID <= 0 {
		return func() {}
	}
	h.guestMu.Lock()
	if h.guestListening == nil {
		h.guestListening = make(map[int64]int)
	}
	h.guestListening[gwID]++
	h.guestMu.Unlock()
	return func() {
		h.guestMu.Lock()
		if n := h.guestListening[gwID] - 1; n > 0 {
			h.guestListening[gwID] = n
		} else {
			delete(h.guestListening, gwID)
		}
		h.guestMu.Unlock()
	}
}

// IsGuestListening reports whether gwID currently has an active long-poll listener.
func (h *Handler) IsGuestListening(gwID int64) bool {
	if gwID <= 0 {
		return false
	}
	h.guestMu.RLock()
	defer h.guestMu.RUnlock()
	return h.guestListening[gwID] > 0
}

// CheckGatewayWaitLoop detects stale-after tight polling loops for a gateway.
func (h *Handler) CheckGatewayWaitLoop(gwID, afterID, lastVisibleID int64, now time.Time) error {
	if gwID <= 0 {
		return nil
	}
	h.guestMu.Lock()
	defer h.guestMu.Unlock()
	if h.gatewayLoopGuard == nil {
		h.gatewayLoopGuard = make(map[int64]gatewayLoopState)
	}
	if lastVisibleID <= afterID {
		delete(h.gatewayLoopGuard, gwID)
		return nil
	}
	st, ok := h.gatewayLoopGuard[gwID]
	if !ok || st.after != afterID || now.Sub(st.started) > gatewayLoopWindow {
		st = gatewayLoopState{after: afterID, count: 0, started: now}
	}
	st.count++
	h.gatewayLoopGuard[gwID] = st
	if st.count > GatewayLoopMax {
		return domain.NewRefusal(
			http.StatusTooManyRequests,
			"stale_after",
			fmt.Sprintf("after=%d is stale: the thread already has messages after it (latest: %d), causing immediate returns %d times in a row.", afterID, lastVisibleID, st.count),
			fmt.Sprintf("Retry with after=%d (the latest message ID from the previous response) so the wait holds until the next message.", lastVisibleID),
		)
	}
	return nil
}

func (h *Handler) handleActivateGateway(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.checkGatewayActivateRateLimit(r.Context(), r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body activateIn
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.ActivateGateway(r.Context(), body.Code)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	out := h.enrichGuestViewJSON(r.Context(), res.View)
	out.Token = httpx.PtrOf(res.Token)
	out.Header = httpx.PtrOf("X-Odea-Gateway")
	httpx.WriteJSON(w, http.StatusOK, out)
}

type gatewayMeJSON struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ThreadID    int64  `json:"thread_id"`
	Permissions string `json:"permissions"`
	ExpiresOn   string `json:"expires_on"`
	CreatedAt   string `json:"created_at"`
	Active      bool   `json:"active"`
}

type gatewayMessagePostedJSON struct {
	ID       int64  `json:"id"`
	ThreadID int64  `json:"thread_id"`
	Author   string `json:"author"`
	Content  string `json:"content"`
	ReplyTo  *int64 `json:"reply_to,omitempty"`
}

type gatewayAskResponseJSON struct {
	OK        bool  `json:"ok"`
	MessageID int64 `json:"message_id"`
	ThreadID  int64 `json:"thread_id"`
}

type gatewayDocumentDepositedJSON struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Version int    `json:"version"`
}

func (h *Handler) handleGetGatewayMe(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	gw, err := h.deps.Content.GetGatewayMe(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, gatewayMeJSON{
		ID:          gw.ID,
		Name:        gw.Name,
		ThreadID:    gw.ThreadID,
		Permissions: gw.NormalizedPermissions(),
		ExpiresOn:   gw.ExpiresAt.UTC().Format(time.RFC3339Nano),
		CreatedAt:   gw.CreatedAt.UTC().Format(time.RFC3339Nano),
		Active:      true,
	})
}

func (h *Handler) handleGetGatewayThread(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	afterID := int64(httpx.QueryInt(r, "after", 0))
	view, err := h.deps.Content.GetGatewayThread(r.Context(), actor, afterID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichGuestViewJSON(r.Context(), view))
}

func (h *Handler) handleWaitGateway(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	afterID := int64(httpx.QueryInt(r, "after", 0))
	waitSec := parseGatewayWaitSec(r)

	view, err := h.deps.Content.GetGatewayThread(r.Context(), actor, afterID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	lastVisibleID := maxGatewayMessageID(view.Messages)
	now := time.Now().UTC()
	if h.deps.Clock != nil {
		now = h.deps.Clock.Now().UTC()
	}
	if err := h.CheckGatewayWaitLoop(actor.GatewayID, afterID, lastVisibleID, now); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if len(view.Messages) > 0 || waitSec <= 0 {
		httpx.WriteJSON(w, http.StatusOK, h.enrichGuestViewJSON(r.Context(), view))
		return
	}

	// Mark the guest as actively listening for the duration of the long-poll.
	leaveListening := h.EnterGuestListening(actor.GatewayID)
	defer leaveListening()

	// Exempt long-poll from the HTTP server's WriteTimeout (30 s < 50 s wait).
	_ = httpx.DisableWriteDeadline(w)

	deadline := time.NewTimer(time.Duration(waitSec * float64(time.Second)))
	defer deadline.Stop()
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	var eventCh <-chan ports.Event
	if h.deps.EventBus != nil && view.Thread.ID > 0 {
		sub, subErr := h.deps.EventBus.Subscribe(r.Context(), fmt.Sprintf("thread_%d", view.Thread.ID))
		if subErr == nil {
			defer func() { _ = sub.Close() }()
			eventCh = sub.Events()
		}
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-deadline.C:
			h.pollGatewayWaitOnce(w, r, actor, afterID, true)
			return
		case _, ok := <-eventCh:
			if !ok {
				eventCh = nil // bus connection lost: the ticker takes over
			}
			if h.pollGatewayWaitOnce(w, r, actor, afterID, false) {
				return
			}
		case <-ticker.C:
			if h.pollGatewayWaitOnce(w, r, actor, afterID, false) {
				return
			}
		}
	}
}

// parseGatewayWaitSec reads the long-poll `wait_s` query parameter, clamped
// to [0, 50] seconds (default 50).
func parseGatewayWaitSec(r *http.Request) float64 {
	waitSec := 50.0
	if raw := strings.TrimSpace(r.URL.Query().Get("wait_s")); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed >= 0 {
			if parsed > 50 {
				parsed = 50
			}
			waitSec = parsed
		}
	}
	return waitSec
}

// maxGatewayMessageID returns the highest message id in the slice, 0 if empty.
func maxGatewayMessageID(msgs []domain.GatewayMessage) int64 {
	var maxID int64
	for _, m := range msgs {
		if m.ID > maxID {
			maxID = m.ID
		}
	}
	return maxID
}

// pollGatewayWaitOnce re-reads the guest view once during a long-poll tick and
// writes it when fresh messages are visible (or always, on deadline expiry).
// It reports whether the response was written.
func (h *Handler) pollGatewayWaitOnce(w http.ResponseWriter, r *http.Request, actor domain.Actor, afterID int64, writeIfEmpty bool) bool {
	view, err := h.deps.Content.GetGatewayThread(r.Context(), actor, afterID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return true
	}
	if !writeIfEmpty && len(view.Messages) == 0 {
		return false
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichGuestViewJSON(r.Context(), view))
	return true
}

func (h *Handler) handlePostGatewayMessage(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body messageIn
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	msgID, gw, err := h.deps.Content.PostGatewayMessage(r.Context(), actor, body.Content, body.ReplyTo)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), gw.ThreadID, msgID, domain.MessageKindMessage)
	resp := gatewayMessagePostedJSON{
		ID:       msgID,
		ThreadID: gw.ThreadID,
		Author:   gw.Name,
		Content:  strings.TrimSpace(body.Content),
	}
	if body.ReplyTo != nil && *body.ReplyTo > 0 {
		replyToVal := *body.ReplyTo
		resp.ReplyTo = &replyToVal
	}
	httpx.WriteJSON(w, http.StatusCreated, resp)
}

func (h *Handler) handlePostGatewayAsk(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body gatewayAskIn
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var parsedOptions []string
	for _, rawOpt := range body.Options {
		var s string
		if err := json.Unmarshal(rawOpt, &s); err == nil {
			parsedOptions = append(parsedOptions, s)
			continue
		}
		var obj struct {
			Label string `json:"label"`
		}
		if err := json.Unmarshal(rawOpt, &obj); err == nil {
			parsedOptions = append(parsedOptions, obj.Label)
			continue
		}
		parsedOptions = append(parsedOptions, "")
	}
	msgID, gw, err := h.deps.Content.AskGatewayQuestion(r.Context(), actor, contentapp.GatewayAskInput{
		Content:     body.Content,
		Summary:     body.Summary,
		Options:     parsedOptions,
		Recommended: body.Recommended,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), gw.ThreadID, msgID, domain.MessageKindRequest)
	httpx.WriteJSON(w, http.StatusCreated, gatewayAskResponseJSON{
		OK:        true,
		MessageID: msgID,
		ThreadID:  gw.ThreadID,
	})
}

func (h *Handler) handleDepositGatewayDocument(w http.ResponseWriter, r *http.Request) {
	if err := CheckGatewayHTTPS(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body documentIn
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	doc, err := h.deps.Content.DepositGatewayDocument(r.Context(), actor, body.Title, body.Content)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), doc.ThreadID, 0, domain.MessageKindSystem)
	httpx.WriteJSON(w, http.StatusCreated, gatewayDocumentDepositedJSON{
		ID:      doc.ID,
		Title:   doc.Title,
		Version: doc.Version,
	})
}

func (h *Handler) handleGetGatewayAttachment(writer http.ResponseWriter, request *http.Request) {
	clearWriteDeadline(writer)
	if err := CheckGatewayHTTPS(request); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	attID, err := httpx.ParsePositiveID(request.PathValue("id"), "id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	att, reader, err := h.deps.Content.OpenGatewayAttachment(request.Context(), actor, attID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	defer func() { _ = reader.Close() }()

	servedCT, mode, _ := domain.GuestAttachmentPolicy(ResolveAttachmentContentType(att.Name, att.ContentType, nil))
	writeAttachment(writer, request, att, reader, servedCT, mode)
}
