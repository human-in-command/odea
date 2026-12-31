package turnspine

import (
	"sync"

	"odea/connector/internal/contract"
)

var ProviderTokenVariables = []string{"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_OAUTH_TOKEN", "COPILOT_GITHUB_TOKEN", "HF_TOKEN"}

type CredentialDesk struct {
	mu      sync.Mutex
	resolve contract.TurnCredentialResolver
	leases  map[string]contract.LeasedCredential
}

func (d *CredentialDesk) WireTurnCredentials(resolve contract.TurnCredentialResolver) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.resolve = resolve
}

func (d *CredentialDesk) Lease(access contract.AccountAccess, request contract.CredentialRequest) (contract.LeasedCredential, error) {
	if !access.OdeaManaged() {
		return contract.LeasedCredential{}, nil
	}
	d.mu.Lock()
	resolve := d.resolve
	d.mu.Unlock()
	if resolve == nil {
		return contract.LeasedCredential{}, &contract.CredentialRefusal{Reason: "API key unavailable: this connector cannot ask Odea for it"}
	}
	lease, err := resolve(request)
	if err != nil {
		return contract.LeasedCredential{}, err
	}
	if lease.Secret.Empty() {
		return contract.LeasedCredential{}, &contract.CredentialRefusal{Reason: "API key unavailable: Odea returned none"}
	}
	return lease, nil
}

func (d *CredentialDesk) Keep(key string, lease contract.LeasedCredential) {
	if lease.Secret.Empty() {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.leases == nil {
		d.leases = map[string]contract.LeasedCredential{}
	}
	d.leases[key] = lease
}

func (d *CredentialDesk) Unseal(key, fingerprint string, again func() (contract.LeasedCredential, error)) (contract.AccountSecret, bool) {
	lease := d.held(key)
	if lease.Secret.Empty() {
		found, err := again()
		if err != nil || found.Fingerprint != fingerprint {
			return contract.AccountSecret{}, false
		}
		lease = found
	}
	return lease.Secret, true
}

func (d *CredentialDesk) Forget(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.leases, key)
}

func (d *CredentialDesk) held(key string) contract.LeasedCredential {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.leases[key]
}

func (d *CredentialDesk) mask(text string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, lease := range d.leases {
		text = MaskSecret(text, lease.Secret.Reveal())
	}
	return text
}
