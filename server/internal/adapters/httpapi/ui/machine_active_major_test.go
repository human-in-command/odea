package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type activeMajorTestClock struct{ at time.Time }

func (c activeMajorTestClock) Now() time.Time { return c.at }

type stubActiveMajorSetter struct {
	gotMachineID int64
	gotTool      string
	gotMajor     string
	gotConfirm   bool
	res          domain.ActiveMajorResult
	err          error
}

func (s *stubActiveMajorSetter) SetActiveMajor(_ context.Context, _ domain.Actor, machineID int64, tool, major string, confirmUntested bool, _ time.Time) (domain.ActiveMajorResult, error) {
	s.gotMachineID = machineID
	s.gotTool = tool
	s.gotMajor = major
	s.gotConfirm = confirmUntested
	return s.res, s.err
}

func TestHandleUISetActiveMajor(t *testing.T) {
	now := time.Date(2026, 3, 2, 14, 0, 0, 0, time.UTC)
	alice := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}

	newReq := func(body string, actor *domain.Actor) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/machines/12/tools/tool-a/active-major", bytes.NewBufferString(body))
		req.SetPathValue("machine_id", "12")
		req.SetPathValue("tool", "tool-a")
		if actor != nil {
			req = withActor(req, *actor)
		}
		return req
	}

	t.Run("200 switches active major and confirms untested version", func(t *testing.T) {
		stub := &stubActiveMajorSetter{
			res: domain.ActiveMajorResult{
				ActiveMajor:     "2",
				SelectedMajorBy: alice.Handle(),
				SelectedMajorAt: now,
			},
		}
		handler := NewHandler(Deps{Clock: activeMajorTestClock{at: now}, ActiveMajors: stub})
		rec := httptest.NewRecorder()
		handler.handleUISetActiveMajor(rec, newReq(`{"major":"2","confirm_untested_version":true}`, &alice))
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if stub.gotMachineID != 12 || stub.gotTool != "tool-a" || stub.gotMajor != "2" || !stub.gotConfirm {
			t.Fatalf("unexpected call args: %+v", stub)
		}
		var out MachineActiveMajorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if out.ActiveMajor != "2" || out.SelectedMajorBy != alice.Handle() {
			t.Fatalf("unexpected response: %+v", out)
		}
	})

	t.Run("409 untested_major_version propagates structured refusal", func(t *testing.T) {
		stub := &stubActiveMajorSetter{
			err: domain.UntestedMajorRefusal(domain.Installation{
				Tool: "tool-a", Version: "2.7.0", TestedMinVersion: "1.0.0", TestedMaxVersion: "1.99.99",
			}, "workbox"),
		}
		handler := NewHandler(Deps{Clock: activeMajorTestClock{at: now}, ActiveMajors: stub})
		rec := httptest.NewRecorder()
		handler.handleUISetActiveMajor(rec, newReq(`{"major":"2"}`, &alice))
		if rec.Code != http.StatusConflict {
			t.Fatalf("status=%d body=%s, want 409", rec.Code, rec.Body.String())
		}
		var body apiv3.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if body.Error != apiv3.CodeUntestedMajorVersion {
			t.Fatalf("code=%q body=%s, want %s", body.Error, rec.Body.String(), apiv3.CodeUntestedMajorVersion)
		}
		if body.Why == "" || body.WhatToDo == "" {
			t.Fatalf("missing structured why/what_to_do: %+v", body)
		}
	})

	t.Run("403 when caller is not an operator", func(t *testing.T) {
		sess := domain.Actor{Kind: domain.ActorSession, SessionID: 5}
		handler := NewHandler(Deps{Clock: activeMajorTestClock{at: now}, ActiveMajors: &stubActiveMajorSetter{}})
		rec := httptest.NewRecorder()
		handler.handleUISetActiveMajor(rec, newReq(`{"major":"2"}`, &sess))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status=%d, want 403", rec.Code)
		}
	})
}
