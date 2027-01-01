package providers

import (
	"crypto/sha256"
	"errors"
	"sync"

	"odea/connector/internal/contract"
)

type refusedCredentials struct {
	mu      sync.Mutex
	refused map[[sha256.Size]byte]contract.Failure
}

func (r *refusedCredentials) read(secret string, call func() (*contract.Quotas, error)) (*contract.Quotas, error) {
	key := sha256.Sum256([]byte(secret))
	r.mu.Lock()
	before, known := r.refused[key]
	r.mu.Unlock()
	if known {
		return nil, &before
	}
	quotas, err := call()
	if failure := unauthorized(err); failure != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.refused == nil {
			r.refused = map[[sha256.Size]byte]contract.Failure{}
		}
		r.refused[key] = *failure
	}
	return quotas, err
}

func unauthorized(err error) *contract.Failure {
	var failure *contract.Failure
	if errors.As(err, &failure) && failure.Unauthorized {
		return failure
	}
	return nil
}
