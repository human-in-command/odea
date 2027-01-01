package connector

// Repeated 401s mean an old connector no longer speaks the server's interface (renamed
// headers or token): wake the update loop at once. The manifest route is public, so the
// machine can still read the version that speaks the new interface.

import (
	"errors"
	"sync"
	"time"

	"odea/connector/internal/api"
	"odea/shared/apiv3"
)

const (
	// One 401 can be a token being rotated: three in a row trigger the check.
	AuthRefusedBeforeCheck = 3
	AuthCheckEveryS        = 60
)

type authRefusals struct {
	mu          sync.Mutex
	consecutive int
	lastWake    time.Time
}

// A 401 counts only as an Odea refusal of the token. Any other answer ends the series;
// a network error decides nothing.
func isSessionSecretRefusal(r *api.Refusal) bool {
	if r == nil {
		return false
	}
	switch apiv3.RefusalCode(r.ErrorName) {
	case apiv3.CodeSessionSecretRequired, apiv3.CodeSessionSecretInvalid:
		return true
	default:
		return false
	}
}

func (k *authRefusals) after(now time.Time, err error) bool {
	var r *api.Refusal
	isRefusal := errors.As(err, &r)
	k.mu.Lock()
	defer k.mu.Unlock()
	switch {
	case isRefusal && r.Code == 401 && !isSessionSecretRefusal(r):
		k.consecutive++
	case err == nil || isRefusal:
		k.consecutive = 0
		return false
	default:
		return false
	}
	if k.consecutive < AuthRefusedBeforeCheck {
		return false
	}
	if !k.lastWake.IsZero() && now.Sub(k.lastWake) < AuthCheckEveryS*time.Second {
		return false
	}
	k.consecutive, k.lastWake = 0, now
	return true
}
