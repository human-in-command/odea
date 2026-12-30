package auth

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestHandleUIChangeCode_Refusals(t *testing.T) {
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	cases := []struct {
		name   string
		actor  domain.Actor
		cookie bool
		body   string
		want   int
	}{
		{"anonymous", domain.Actor{Kind: domain.ActorAnonymous}, false, `{}`, http.StatusUnauthorized},
		{"machine", domain.Actor{Kind: domain.ActorMachine, UserID: 1}, false, `{}`, http.StatusForbidden},
		{"no browser session", operator, false, `{}`, http.StatusForbidden},
		// A number where a string is expected: the decoder's error would quote it.
		{"code sent as a number", operator, true, `{"current_code":918273645546}`, http.StatusUnprocessableEntity},
		{"truncated body", operator, true, `{"current_code":"secret words`, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		var logs bytes.Buffer
		h := &handler{deps: Deps{Logger: slog.New(slog.NewTextHandler(&logs, nil))}}
		req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/account/code", strings.NewReader(tc.body))
		if tc.cookie {
			req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: "this-browser"})
		}
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, tc.actor))
		rec := httptest.NewRecorder()

		h.handleUIChangeCode(rec, req)

		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
		for _, sent := range []string{"918273645546", "secret words"} {
			if strings.Contains(logs.String()+rec.Body.String(), sent) {
				t.Errorf("%s: the code reached the log or the answer: %s", tc.name, logs.String())
			}
		}
	}
}

func TestHandleUIUpdateAccount_Refusals(t *testing.T) {
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
	cases := []struct {
		name  string
		actor domain.Actor
		body  string
		want  int
	}{
		{"anonymous", domain.Actor{Kind: domain.ActorAnonymous}, `{"display_name":"Carol"}`, http.StatusUnauthorized},
		{"machine", domain.Actor{Kind: domain.ActorMachine, UserID: 1}, `{"display_name":"Carol"}`, http.StatusForbidden},
		{"e-mail sent as a number", operator, `{"email":918273645546}`, http.StatusUnprocessableEntity},
		{"code sent as a number", operator, `{"email":"carol@odea.example","current_code":918273645546}`, http.StatusUnprocessableEntity},
		{"truncated body", operator, `{"current_code":"secret words`, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		var logs bytes.Buffer
		accountHandler := &handler{deps: Deps{Logger: slog.New(slog.NewTextHandler(&logs, nil))}}
		req := httptest.NewRequest(http.MethodPatch, "/api/v3/ui/account", strings.NewReader(tc.body))
		req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: "this-browser"})
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, tc.actor))
		rec := httptest.NewRecorder()

		accountHandler.handleUIUpdateAccount(rec, req)

		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
		for _, sent := range []string{"918273645546", "secret words"} {
			if strings.Contains(logs.String()+rec.Body.String(), sent) {
				t.Errorf("%s: a sent value reached the log or the answer: %s", tc.name, logs.String())
			}
		}
	}
}
