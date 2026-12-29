package deliveries

import (
	"sync"
	"testing"

	"odea/connector/internal/contract"
)

type fakeDelivery struct {
	contract.Delivery
	id int64
}

func (d *fakeDelivery) SessionID() int64 { return d.id }

func TestForgetPreservesReplacementWithSameSessionID(t *testing.T) {
	var registry Deliveries
	old := &fakeDelivery{id: 7}
	current := &fakeDelivery{id: 7}
	registry.Keep("key", old)
	if registry.Keep("key", current) != current {
		t.Fatal("Keep did not return the replacement")
	}
	registry.Forget("key", old)
	if registry.ByKey("key") != current {
		t.Fatal("closing the old delivery evicted its replacement")
	}
	registry.Forget("key", current)
	if registry.ByKey("key") != nil {
		t.Fatal("the current delivery was not removed")
	}
}

func TestEmptyLookups(t *testing.T) {
	var registry Deliveries
	session := &contract.LocalSession{Key: "key"}
	registry.Forget("key", nil)
	if registry.ByKey("key") != nil || registry.De(session) != nil {
		t.Fatal("found a delivery in a zero-value registry")
	}
	registry.Keep("", &fakeDelivery{id: 7})
	if registry.ByKey("") != nil || registry.De(&contract.LocalSession{}) != nil {
		t.Fatal("an empty key must not resolve to a delivery")
	}
	registry.Keep("key", nil)
	if registry.De(nil) != nil || registry.De(session) != nil {
		t.Fatal("expected no match for a nil session or delivery")
	}
}

func TestDeMatchesSession(t *testing.T) {
	var registry Deliveries
	known := &fakeDelivery{id: 7}
	unknown := &fakeDelivery{}
	registry.Keep("known", known)
	registry.Keep("unknown", unknown)

	for _, tc := range []struct {
		name    string
		session contract.LocalSession
		want    contract.Delivery
	}{
		{"match", contract.LocalSession{Key: "known", WithSessionID: true, SessionID: 7}, known},
		{"different ID", contract.LocalSession{Key: "known", WithSessionID: true, SessionID: 8}, nil},
		{"different key", contract.LocalSession{Key: "missing", WithSessionID: true, SessionID: 7}, nil},
		{"unknown session ID", contract.LocalSession{Key: "known"}, known},
		{"unknown delivery ID", contract.LocalSession{Key: "unknown", WithSessionID: true, SessionID: 7}, unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := registry.De(&tc.session); got != tc.want {
				t.Errorf("De returned %v, want %v", got, tc.want)
			}
		})
	}
}

func TestConcurrentAccess(t *testing.T) {
	var registry Deliveries
	var wg sync.WaitGroup
	for _, key := range []string{"one", "two", "three", "four"} {
		wg.Go(func() {
			session := &contract.LocalSession{Key: key}
			delivery := &fakeDelivery{id: 7}
			for range 100 {
				registry.Keep(key, delivery)
				if registry.ByKey(key) != delivery || registry.De(session) != delivery {
					t.Errorf("lost delivery for %q while other keys changed", key)
					return
				}
				registry.Forget(key, delivery)
			}
		})
	}
	wg.Wait()
}
