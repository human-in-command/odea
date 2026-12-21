package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type threadContextUIRepo struct {
	uiports.UIThreadContextRepository
	spaceExists    bool
	spaceExistsErr error
}

func (r *threadContextUIRepo) UserSpaceExists(context.Context, int64, string) (bool, error) {
	return r.spaceExists, r.spaceExistsErr
}

func TestContextModeParamChecksSpaceExistence(t *testing.T) {
	repo := &threadContextUIRepo{spaceExists: true}
	rt := &Router{deps: Dependencies{UI: uiapp.NewService(uiapp.Stores{ThreadContext: repo}, ports.NewFakeClock(time.Unix(0, 0)), "test")}}

	makeReq := func(raw string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/api/v3/threads"+raw, nil)
		return req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{
			Kind:   domain.ActorOperator,
			UserID: 42,
		}))
	}

	mode, err := rt.reads().ContextModeParam(makeReq("?context=work"))
	if err != nil || mode != "work" {
		t.Fatalf("contextModeParam(work) = (%q, %v), want (%q, nil)", mode, err, "work")
	}

	repo.spaceExists = false
	if _, err := rt.reads().ContextModeParam(makeReq("?context=missing")); err == nil {
		t.Fatalf("expected invalid_field error for missing space")
	}

	boom := errors.New("boom")
	repo.spaceExistsErr = boom
	if _, err := rt.reads().ContextModeParam(makeReq("?context=work")); !errors.Is(err, boom) {
		t.Fatalf("expected wrapped error %v, got %v", boom, err)
	}
}
