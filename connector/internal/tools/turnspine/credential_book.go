package turnspine

import (
	"sync"

	"odea/connector/internal/contract"
)

type credentialBook struct {
	mu     sync.Mutex
	leases map[string]contract.LeasedCredential
}

func (b *credentialBook) keep(key string, lease contract.LeasedCredential) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.leases == nil {
		b.leases = map[string]contract.LeasedCredential{}
	}
	b.leases[key] = lease
}

func (b *credentialBook) held(key string) contract.LeasedCredential {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.leases[key]
}

func (b *credentialBook) mask(text string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, lease := range b.leases {
		text = MaskSecret(text, lease.Secret.Reveal())
	}
	return text
}

func (b *credentialBook) forget(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.leases, key)
}
