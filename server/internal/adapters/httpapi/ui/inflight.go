package ui

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

const defaultInflightTimeout = 30 * time.Second

type inflightKey struct {
	userID        int64
	actorKind     domain.ActorKind
	platformAdmin bool
	route         string
	query         string
	lang          string
}

type inflightResponse struct {
	status int
	header http.Header
	body   []byte
}

type inflightCall struct {
	done    chan struct{}
	res     inflightResponse
	waiters int
}

type inflightGroup struct {
	mu      sync.Mutex
	calls   map[inflightKey]*inflightCall
	timeout time.Duration
}

type responseRecorder struct {
	header      http.Header
	status      int
	wroteHeader bool
	body        bytes.Buffer
}

func newResponseRecorder() *responseRecorder {
	return &responseRecorder{
		header: make(http.Header),
		status: http.StatusOK,
	}
}

func (rr *responseRecorder) Header() http.Header {
	return rr.header
}

func (rr *responseRecorder) WriteHeader(code int) {
	if rr.wroteHeader {
		return
	}
	rr.status = code
	rr.wroteHeader = true
}

func (rr *responseRecorder) Write(p []byte) (int, error) {
	if !rr.wroteHeader {
		rr.WriteHeader(http.StatusOK)
	}
	return rr.body.Write(p)
}

func (rr *responseRecorder) snapshot() inflightResponse {
	return inflightResponse{
		status: rr.status,
		header: rr.header.Clone(),
		body:   bytes.Clone(rr.body.Bytes()),
	}
}

func buildInflightKey(req *http.Request, actor domain.Actor, route string) inflightKey {
	query := ""
	if req.URL != nil {
		query = req.URL.Query().Encode()
	}
	return inflightKey{
		userID:        actor.UserID,
		actorKind:     actor.Kind,
		platformAdmin: actor.PlatformAdmin,
		route:         route,
		query:         query,
		lang:          detectRequestLang(req),
	}
}

func (g *inflightGroup) run(
	callerCtx context.Context,
	key inflightKey,
	logger *slog.Logger,
	req *http.Request,
	fn func(http.ResponseWriter, *http.Request),
) (inflightResponse, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[inflightKey]*inflightCall)
	}
	if call, ok := g.calls[key]; ok {
		call.waiters++
		g.mu.Unlock()
		return waitInflightCall(callerCtx, call)
	}
	call := &inflightCall{done: make(chan struct{}), waiters: 1}
	g.calls[key] = call
	g.mu.Unlock()

	timeout := g.timeout
	if timeout <= 0 {
		timeout = defaultInflightTimeout
	}
	// Detach from caller cancellation so one closed tab never aborts shared work.
	flightCtx, cancel := context.WithTimeout(context.WithoutCancel(callerCtx), timeout)
	flightReq := req.Clone(flightCtx)
	go g.runCall(key, call, cancel, logger, flightReq, fn)
	return waitInflightCall(callerCtx, call)
}

func (g *inflightGroup) runCall(
	key inflightKey,
	call *inflightCall,
	cancel context.CancelFunc,
	logger *slog.Logger,
	flightReq *http.Request,
	fn func(http.ResponseWriter, *http.Request),
) {
	rec := newResponseRecorder()
	defer func() {
		if recov := recover(); recov != nil {
			rec = newResponseRecorder()
			httpx.WriteError(rec, flightReq, logger, fmt.Errorf("panic recovered: %v", recov))
		}
		cancel()
		call.res = rec.snapshot()
		g.mu.Lock()
		if g.calls[key] == call {
			delete(g.calls, key)
		}
		g.mu.Unlock()
		close(call.done)
	}()
	fn(rec, flightReq)
}

func waitInflightCall(ctx context.Context, call *inflightCall) (inflightResponse, error) {
	select {
	case <-call.done:
		return call.res, nil
	case <-ctx.Done():
		return inflightResponse{}, ctx.Err()
	}
}

func (g *inflightGroup) waitersFor(key inflightKey) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if call, ok := g.calls[key]; ok {
		return call.waiters
	}
	return 0
}

func writeInflightResponse(writer http.ResponseWriter, res inflightResponse, logger *slog.Logger) {
	dst := writer.Header()
	for key, vals := range res.header {
		dst[key] = append([]string(nil), vals...)
	}
	writer.WriteHeader(res.status)
	if len(res.body) == 0 {
		return
	}
	if _, err := writer.Write(res.body); err != nil && logger != nil {
		logger.Debug("inflight response write failed", slog.String("error", err.Error()))
	}
}

// serveCoalesced authenticates the UI operator before coalescing identical concurrent GETs.
func (h *Handler) serveCoalesced(
	writer http.ResponseWriter,
	req *http.Request,
	route string,
	fn func(http.ResponseWriter, *http.Request, domain.Actor),
) {
	actor, err := h.requireUIOperator(req)
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	if req.Method != http.MethodGet {
		fn(writer, req, actor)
		return
	}
	if ctxErr := req.Context().Err(); ctxErr != nil {
		httpx.WriteError(writer, req, h.deps.Logger, ctxErr)
		return
	}
	key := buildInflightKey(req, actor, route)
	res, err := h.inflight.run(req.Context(), key, h.deps.Logger, req, func(recWriter http.ResponseWriter, flightReq *http.Request) {
		fn(recWriter, flightReq, actor)
	})
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	writeInflightResponse(writer, res, h.deps.Logger)
}
