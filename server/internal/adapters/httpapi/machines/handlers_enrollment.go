package machines

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// Enrollment rate-limit settings for device-flow endpoints.
const (
	EnrollRequestIPRateLimit  = 60
	enrollRequestIPRateWindow = time.Minute
	EnrollTokenIPRateLimit    = 60
	enrollTokenIPRateWindow   = time.Minute
)

func (h *Handler) handleEnroll(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.RateLimiter.Check(
		r.Context(),
		"enroll:request",
		r,
		EnrollRequestIPRateLimit,
		enrollRequestIPRateWindow,
		"Too many enrollment requests from this IP address.",
		"Wait a minute before retrying.",
	); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Machine string `json:"machine"`
		Account string `json:"account"`
		Kind    string `json:"kind"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Enrollment.RequestEnrollment(r.Context(), machinesapp.RequestEnrollmentInput{
		Machine:     body.Machine,
		Account:     body.Account,
		Kind:        body.Kind,
		RequestedIP: httpx.ClientIP(r),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, apiv3.EnrollResponse{
		UserCode:     res.Enrollment.UserCode,
		DeviceCode:   res.DeviceCode,
		Machine:      res.Enrollment.MachineName,
		Account:      res.Enrollment.Account,
		Kind:         apiv3.EnrollmentKind(res.Enrollment.Kind),
		Interval:     res.Enrollment.IntervalSeconds,
		ExpiresIn:    res.ExpiresIn,
		Verification: "/api/v3/admin/enrollments/" + res.Enrollment.UserCode + "/approve",
	})
}

func (h *Handler) handleGetEnrollment(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.ActorFromContext(r.Context())
	if !ok || !actor.CanAdmin() {
		httpx.WriteError(w, r, h.deps.Logger, domain.Forbidden(
			apiv3.CodeNotOperator,
			"Operator privileges are required to inspect enrollments.",
			"Authenticate as a platform operator and retry.",
		))
		return
	}
	code := r.PathValue("code")
	enr, err := h.deps.Enrollment.GetEnrollmentByCode(r.Context(), code)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, EnrollmentToJSON(enr, h.deps.Clock.Now().UTC()))
}

func (h *Handler) handleApproveEnrollment(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	userCode := r.PathValue("user_code")
	var body struct {
		Machine string `json:"machine"`
		Replace bool   `json:"replace"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	enr, err := h.deps.Enrollment.ApproveEnrollmentWithOptions(r.Context(), actor, userCode, machinesapp.ApproveEnrollmentOptions{
		Machine: body.Machine,
		Replace: body.Replace,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, EnrollmentToJSON(enr, h.deps.Clock.Now().UTC()))
}

func (h *Handler) handleDenyEnrollment(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	userCode := r.PathValue("user_code")
	var body struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	enr, err := h.deps.Enrollment.DenyEnrollment(r.Context(), actor, userCode, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, EnrollmentToJSON(enr, h.deps.Clock.Now().UTC()))
}

func (h *Handler) handleEnrollToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.deps.RateLimiter.Check(
		r.Context(),
		"enroll:token",
		r,
		EnrollTokenIPRateLimit,
		enrollTokenIPRateWindow,
		"Too many enrollment token polls from this IP address.",
		"Wait a minute before retrying.",
	); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		DeviceCode string `json:"device_code"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Enrollment.ExchangeToken(r.Context(), body.DeviceCode)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.EnrollTokenResponse{
		Token:    res.Token,
		Machine:  res.Machine,
		Kind:     apiv3.EnrollmentKind(res.Kind),
		Replaced: res.Replaced,
	})
}
