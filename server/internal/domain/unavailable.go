package domain

// A read that fails in a decision is not an answer: nothing is done, and the
// caller is told to retry.

import (
	"errors"

	"odea/shared/apiv3"
)

// ErrUnavailable is the class of a temporary failure: the same request can
// succeed later.
var ErrUnavailable = errors.New("temporarily unavailable")

// Unavailable refuses an action because what it must check could not be read:
// the same request can succeed once the read does. cause is logged, never sent.
func Unavailable(cause error) *Refusal {
	return &Refusal{
		Status:   statusServiceUnavailable,
		Code:     apiv3.CodeServiceUnavailable,
		Why:      "Something this action depends on could not be read, so nothing was done.",
		WhatToDo: "Retry the request shortly.",
		Kind:     ErrUnavailable,
		Cause:    cause,
	}
}

// ReadFailed turns the failure of a read into Unavailable. A refusal or a
// domain sentinel already says what happened and passes through unchanged.
func ReadFailed(err error) error {
	if err == nil {
		return nil
	}
	var refusal *Refusal
	if errors.As(err, &refusal) {
		return err
	}
	for _, known := range []error{
		ErrUnauthorized, ErrForbidden, ErrNotFound, ErrConflict, ErrPreFlightRequired,
		ErrGone, ErrPayloadTooLarge, ErrInvalidInput, ErrRateLimited,
	} {
		if errors.Is(err, known) {
			return err
		}
	}
	return Unavailable(err)
}
