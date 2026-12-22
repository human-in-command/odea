package domain

// A read that fails in a decision is not an answer: nothing is launched and
// nothing is switched, and the caller is told to retry.

import (
	"errors"

	"odea/shared/apiv3"
)

// ErrUnavailable is the class of a temporary failure: the same request can
// succeed later.
var ErrUnavailable = errors.New("temporarily unavailable")

// CodeServiceUnavailable is the wire code of a 503.
const CodeServiceUnavailable apiv3.RefusalCode = "service_unavailable"

const statusServiceUnavailable = 503

// Unavailable builds the 503 Refusal of a decision whose data could not be
// read. The cause is logged, never sent.
func Unavailable(cause error) *Refusal {
	return &Refusal{
		Status:   statusServiceUnavailable,
		Code:     CodeServiceUnavailable,
		Why:      "Odea could not read the data this decision depends on.",
		WhatToDo: "Nothing was launched. Retry in a moment.",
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
