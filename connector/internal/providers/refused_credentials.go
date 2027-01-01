package providers

import (
	"crypto/sha256"
	"errors"
	"maps"
	"sync"
	"time"

	"odea/connector/internal/contract"
)

const refusedRetryEvery = time.Hour

type refusedCredential struct {
	failure contract.Failure
	at      time.Time
}

type refusedCredentials struct {
	mu      sync.Mutex
	now     func() time.Time
	refused map[[sha256.Size]byte]refusedCredential
}

func (r *refusedCredentials) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

func (r *refusedCredentials) read(secret string, call func() (*contract.Quotas, error)) (*contract.Quotas, error) {
	key := sha256.Sum256([]byte(secret))
	r.mu.Lock()
	before, known := r.refused[key]
	r.mu.Unlock()
	if known && r.clock().Sub(before.at) < refusedRetryEvery {
		return nil, &before.failure
	}
	quotas, err := call()
	r.mu.Lock()
	defer r.mu.Unlock()
	failure := unauthorized(err)
	if failure == nil {
		delete(r.refused, key)
		return quotas, err
	}
	if r.refused == nil {
		r.refused = map[[sha256.Size]byte]refusedCredential{}
	}
	now := r.clock()
	maps.DeleteFunc(r.refused, func(_ [sha256.Size]byte, old refusedCredential) bool {
		return now.Sub(old.at) >= refusedRetryEvery
	})
	r.refused[key] = refusedCredential{failure: *failure, at: now}
	return quotas, err
}

func unauthorized(err error) *contract.Failure {
	var failure *contract.Failure
	if errors.As(err, &failure) && failure.Unauthorized {
		return failure
	}
	return nil
}
