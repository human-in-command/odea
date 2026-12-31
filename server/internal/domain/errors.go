// It depends only on the Go standard library and shared wire constants (no I/O, no context.Context, no net/http, no wall clock).
// Errors are not logged here: domain and application layers return Refusal errors or wrap them with %w.
// Transport boundaries translate each error once via ToErrorResponse and emit a single structured log entry.
package domain

import (
	"errors"
	"fmt"
	"time"

	"odea/shared/apiv3"
)

var (
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrAlreadyAnswered   = errors.New("already answered")
	ErrPreFlightRequired = errors.New("pre-flight confirmation required")
	ErrGone              = errors.New("gone")
	ErrPayloadTooLarge   = errors.New("payload too large")
	ErrInvalidInput      = errors.New("invalid input")
	ErrRateLimited       = errors.New("rate limited")
)

var ErrPresignEncrypted = Conflict(
	apiv3.RefusalCode("presign_encrypted_object"),
	"Presigned object-store URLs are refused for encrypted objects.",
	"Stream the decrypted bytes through the server instead.",
)

// HTTP status code constants kept as plain integers so package domain never
// imports net/http.
const (
	statusUnauthorized        = 401
	statusForbidden           = 403
	statusNotFound            = 404
	statusConflict            = 409
	statusGone                = 410
	statusPayloadTooLarge     = 413
	statusUnprocessableEntity = 422
	statusTooManyRequests     = 429
	statusInternalServerError = 500
	statusServiceUnavailable  = 503
)

type openDetails = map[string]any

type Refusal struct {
	Status      int
	Code        apiv3.RefusalCode
	Why         string
	WhatToDo    string
	Resource    string
	ID          any
	Fields      []apiv3.FieldProblem
	RetryAfterS int
	Details     openDetails
	Kind        error
	Cause       error
}

func (r *Refusal) Error() string {
	if r == nil {
		return "<nil refusal>"
	}
	if r.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", r.Code, r.Why, r.Cause)
	}
	return fmt.Sprintf("%s: %s", r.Code, r.Why)
}

func (r *Refusal) Unwrap() []error {
	if r == nil {
		return nil
	}
	var errs []error
	if r.Kind != nil {
		errs = append(errs, r.Kind)
	}
	if r.Cause != nil {
		errs = append(errs, r.Cause)
	}
	return errs
}

func (r *Refusal) HTTPStatus() int {
	if r == nil {
		return statusInternalServerError
	}
	if r.Status >= 400 && r.Status <= 599 {
		return r.Status
	}
	if r.Kind != nil {
		return sentinelHTTPStatus(r.Kind)
	}
	return statusInternalServerError
}

// Internal Cause details are intentionally excluded from wire responses.
func (r *Refusal) ToResponse() apiv3.ErrorResponse {
	if r == nil {
		return genericInternalError()
	}
	code := r.Code
	if code == "" {
		code = apiv3.CodeInternalError
	}
	resp := apiv3.NewErrorResponse(code, r.Why, r.WhatToDo)
	if r.Resource != "" || r.ID != nil {
		resp = resp.WithResource(r.Resource, r.ID)
	}
	if len(r.Fields) > 0 {
		resp = resp.WithFields(r.Fields...)
	}
	if r.RetryAfterS > 0 {
		resp.RetryAfterS = r.RetryAfterS
	}
	if len(r.Details) > 0 {
		resp = resp.WithDetails(r.Details)
	}
	return resp
}

func (r *Refusal) WithResource(resource string, id any) *Refusal {
	cp := *r
	cp.Resource = resource
	cp.ID = id
	return &cp
}

func (r *Refusal) WithFields(fields ...apiv3.FieldProblem) *Refusal {
	cp := *r
	if len(fields) > 0 {
		cp.Fields = make([]apiv3.FieldProblem, len(fields))
		copy(cp.Fields, fields)
	}
	return &cp
}

func (r *Refusal) WithCause(cause error) *Refusal {
	cp := *r
	cp.Cause = cause
	return &cp
}

func (r *Refusal) WithRetryAfter(seconds int) *Refusal {
	cp := *r
	cp.RetryAfterS = seconds
	return &cp
}

func (r *Refusal) WithDetails(details openDetails) *Refusal {
	cp := *r
	if len(details) > 0 {
		cp.Details = make(openDetails, len(details))
		for k, v := range details {
			cp.Details[k] = v
		}
	}
	return &cp
}

func (r *Refusal) WithDetail(key string, value any) *Refusal {
	cp := *r
	cp.Details = make(openDetails, len(r.Details)+1)
	for k, v := range r.Details {
		cp.Details[k] = v
	}
	cp.Details[key] = value
	return &cp
}

func NewRefusal(status int, code apiv3.RefusalCode, why, whatToDo string) *Refusal {
	return &Refusal{
		Status:   status,
		Code:     code,
		Why:      why,
		WhatToDo: whatToDo,
	}
}

func Unauthorized(code apiv3.RefusalCode, why, whatToDo string) *Refusal {
	return &Refusal{
		Status:   statusUnauthorized,
		Code:     code,
		Why:      why,
		WhatToDo: whatToDo,
		Kind:     ErrUnauthorized,
	}
}

func Forbidden(code apiv3.RefusalCode, why, whatToDo string) *Refusal {
	return &Refusal{
		Status:   statusForbidden,
		Code:     code,
		Why:      why,
		WhatToDo: whatToDo,
		Kind:     ErrForbidden,
	}
}

func NotFound(code apiv3.RefusalCode, why, whatToDo string) *Refusal {
	if code == "" {
		code = apiv3.CodeNotFound
	}
	return &Refusal{
		Status:   statusNotFound,
		Code:     code,
		Why:      why,
		WhatToDo: whatToDo,
		Kind:     ErrNotFound,
	}
}

func Conflict(code apiv3.RefusalCode, why, whatToDo string) *Refusal {
	return &Refusal{
		Status:   statusConflict,
		Code:     code,
		Why:      why,
		WhatToDo: whatToDo,
		Kind:     ErrConflict,
	}
}

func PreFlightRequired(code apiv3.RefusalCode, why, whatToDo string) *Refusal {
	return &Refusal{
		Status:   statusConflict,
		Code:     code,
		Why:      why,
		WhatToDo: whatToDo,
		Kind:     ErrPreFlightRequired,
	}
}

func InvalidInput(code apiv3.RefusalCode, why, whatToDo string, fields ...apiv3.FieldProblem) *Refusal {
	if code == "" {
		code = apiv3.CodeInvalidField
	}
	r := &Refusal{
		Status:   statusUnprocessableEntity,
		Code:     code,
		Why:      why,
		WhatToDo: whatToDo,
		Kind:     ErrInvalidInput,
	}
	if len(fields) > 0 {
		r = r.WithFields(fields...)
	}
	return r
}

func RateLimited(why, whatToDo string) *Refusal {
	return &Refusal{
		Status:   statusTooManyRequests,
		Code:     apiv3.CodeTooManyRequests,
		Why:      why,
		WhatToDo: whatToDo,
		Kind:     ErrRateLimited,
	}
}

func HTTPStatusOf(err error) int {
	if err == nil {
		return 200
	}
	var refusal *Refusal
	if errors.As(err, &refusal) {
		return refusal.HTTPStatus()
	}
	return sentinelHTTPStatus(err)
}

// Unexpected 5xx failures never leak their internal details to the client.
func ToErrorResponse(err error) (int, apiv3.ErrorResponse) {
	if err == nil {
		return statusInternalServerError, genericInternalError()
	}
	var refusal *Refusal
	if errors.As(err, &refusal) {
		return refusal.HTTPStatus(), refusal.ToResponse()
	}

	switch {
	case errors.Is(err, ErrUnauthorized):
		return statusUnauthorized, apiv3.NewErrorResponse(
			apiv3.CodeAccessDenied,
			"Authentication is required.",
			"Provide a valid credential and retry.",
		)
	case errors.Is(err, ErrForbidden):
		return statusForbidden, apiv3.NewErrorResponse(
			apiv3.CodeAccessDenied,
			"This action is not permitted.",
			"Check your permissions for this resource.",
		)
	case errors.Is(err, ErrNotFound):
		return statusNotFound, apiv3.NewErrorResponse(
			apiv3.CodeNotFound,
			"The requested resource was not found.",
			"Verify the identifier and retry.",
		)
	case errors.Is(err, ErrPreFlightRequired):
		return statusConflict, apiv3.NewErrorResponse(
			apiv3.CodeConfirmationRequired,
			"This action requires explicit confirmation.",
			"Review the pre-flight details and confirm the request.",
		)
	case errors.Is(err, ErrConflict):
		return statusConflict, apiv3.NewErrorResponse(
			apiv3.CodeStaleVersion,
			"The resource state conflicts with this operation.",
			"Reload the current state and retry.",
		)
	case errors.Is(err, ErrGone):
		return statusGone, apiv3.NewErrorResponse(
			apiv3.CodeExpired,
			"The requested resource is no longer available.",
			"Refresh your state; this resource has been removed or expired.",
		)
	case errors.Is(err, ErrPayloadTooLarge):
		return statusPayloadTooLarge, apiv3.NewErrorResponse(
			apiv3.CodeAttachmentTooLarge,
			"The payload exceeds the maximum allowed size.",
			"Reduce the payload size and retry.",
		)
	case errors.Is(err, ErrInvalidInput):
		return statusUnprocessableEntity, apiv3.NewErrorResponse(
			apiv3.CodeInvalidField,
			"One or more input fields are invalid.",
			"Fix the invalid fields and retry.",
		)
	case errors.Is(err, ErrRateLimited):
		return statusTooManyRequests, apiv3.NewErrorResponse(
			apiv3.CodeTooManyRequests,
			"Too many requests in a short period.",
			"Wait briefly before retrying.",
		)
	default:
		return statusInternalServerError, genericInternalError()
	}
}

func sentinelHTTPStatus(err error) int {
	switch {
	case errors.Is(err, ErrUnauthorized):
		return statusUnauthorized
	case errors.Is(err, ErrForbidden):
		return statusForbidden
	case errors.Is(err, ErrNotFound):
		return statusNotFound
	case errors.Is(err, ErrPreFlightRequired), errors.Is(err, ErrConflict):
		return statusConflict
	case errors.Is(err, ErrGone):
		return statusGone
	case errors.Is(err, ErrPayloadTooLarge):
		return statusPayloadTooLarge
	case errors.Is(err, ErrInvalidInput):
		return statusUnprocessableEntity
	case errors.Is(err, ErrRateLimited):
		return statusTooManyRequests
	default:
		return statusInternalServerError
	}
}

func genericInternalError() apiv3.ErrorResponse {
	return apiv3.NewErrorResponse(
		apiv3.CodeInternalError,
		"An unexpected internal error occurred.",
		"Retry later or contact an operator if the problem persists.",
	)
}

func StaleBlockVersion(currentVersion int, currentBy string, updatedAt time.Time) *Refusal {
	return Conflict(
		apiv3.CodeStaleVersion,
		"Block version mismatch.",
		"Reload the block and retry with its current version.",
	).WithDetails(openDetails{
		"current_version": currentVersion,
		"current_by":      currentBy,
		"current_at":      updatedAt.UTC().Format(time.RFC3339Nano),
	})
}

func StaleThreadStepsVersion(currentVersion string, currentSteps []apiv3.ThreadStep) *Refusal {
	steps := currentSteps
	if steps == nil {
		steps = []apiv3.ThreadStep{}
	}
	return Conflict(
		apiv3.CodeStaleVersion,
		"Thread steps version mismatch.",
		"Reload the current steps and retry with their current version.",
	).WithDetails(openDetails{
		"current_version": currentVersion,
		"steps":           steps,
	})
}
