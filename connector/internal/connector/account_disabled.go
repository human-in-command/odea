package connector

// Odea refuses a disabled account's token (403 account_disabled) until reactivation, revoking nothing.
// The refusal is remembered and returned without a call during AccountBackoffS: loops must not hammer Odea.

import (
	"errors"
	"sync"
	"time"

	"odea/connector/internal/api"
)

const AccountBackoffS = 300

type accountOutage struct {
	mu      sync.Mutex
	refusal *api.Refusal
	upTo    time.Time
	trial   bool
}

func (k *accountOutage) before(now time.Time) *api.Refusal {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.refusal == nil {
		return nil
	}
	if !k.trial && !now.Before(k.upTo) {
		k.trial = true
		return nil
	}
	return k.refusal
}

// A network error (unreachable, timeout) is not a refusal: it decides nothing.
func (k *accountOutage) after(now time.Time, err error) string {
	var r *api.Refusal
	isRefusal := errors.As(err, &r)
	k.mu.Lock()
	defer k.mu.Unlock()
	k.trial = false
	switch {
	case isRefusal && r.ErrorName == "account_disabled":
		fresh := k.refusal == nil
		k.refusal, k.upTo = r, now.Add(AccountBackoffS*time.Second)
		if fresh {
			return "coupe"
		}
	case k.refusal != nil && (err == nil || isRefusal):
		k.refusal = nil
		return "reprise"
	case k.refusal != nil:
		k.upTo = now.Add(AccountBackoffS * time.Second)
	}
	return ""
}

func (c *Connector) keepAccount(f func() (any, error)) (any, error) {
	if r := c.account.before(time.Now()); r != nil {
		return nil, r
	}
	v, err := f()
	if c.refused.after(time.Now(), err) {
		c.Journal("authentication refused repeatedly: checking for an update right away")
		c.wakeUpdate()
	}
	switch c.account.after(time.Now(), err) {
	case "coupe":
		c.Journal("account disabled: " + err.Error() + " — machine and agents stopped; " +
			"retrying every 5 min, will resume automatically when reactivated")
	case "reprise":
		c.Journal("account reactivated: machine resuming")
	}
	return v, err
}
