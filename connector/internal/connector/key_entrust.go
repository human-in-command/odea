package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
	"odea/shared/keyfingerprint"
)

func (c *Connector) runKeyEntrust(actionID int64, raw json.RawMessage) *ActionResult {
	params, _ := apiv3.DecodeActionParameters[apiv3.CredentialEntrustParameters](raw)
	scheme := keyScheme(c.URL)
	if scheme == "" {
		return insecureAddress()
	}
	reader, ok := providerWith[contract.EntrustsKey](c.Providers, params.Provider)
	if !ok {
		return notEntrusted(apiv3.CredentialEntrustmentKeyUnreadable, "this machine cannot read a key of this provider")
	}
	secret, err := reader.EntrustableKey(params.AccountKey)
	var unreadable *contract.AccountSecretError
	switch {
	case errors.As(err, &unreadable) && unreadable.Code == contract.SecretMismatch:
		return notEntrusted(apiv3.CredentialEntrustmentFingerprintMismatch, "the key on this machine is no longer the declared one")
	case err != nil || secret.Empty():
		return notEntrusted(apiv3.CredentialEntrustmentKeyUnreadable, "the key is unreadable on this machine")
	}
	if err := c.sendKey(actionID, secret, scheme); err != nil {
		if errors.Is(err, errNotThisMachine) {
			return insecureAddress()
		}
		var refusal *api.Refusal
		if errors.As(err, &refusal) {
			return notEntrusted(apiv3.CredentialEntrustmentConnectorFailed, fmt.Sprintf("Odea refused the key (HTTP %d)", refusal.Code))
		}
		return notEntrusted(apiv3.CredentialEntrustmentConnectorFailed, "Odea did not confirm it received the key")
	}
	return result("done", "key received by Odea")
}

func notEntrusted(reason apiv3.CredentialEntrustmentFailure, detail string) *ActionResult {
	failed := result("failed", detail)
	failed.ReasonCode = string(reason)
	return failed
}

func insecureAddress() *ActionResult {
	return notEntrusted(apiv3.CredentialEntrustmentInsecureAddress,
		"the Odea address is neither https nor this machine: switch it to https")
}

func (c *Connector) sendKey(actionID int64, secret contract.AccountSecret, scheme string) error {
	client := api.New(c.URL, c.theToken())
	client.Timeout = credentialLeaseTimeout
	var transport http.RoundTripper = api.Transport
	var refused atomic.Bool
	if scheme == "http" {
		guarded := loopbackOnlyTransport()
		guarded.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dialLoopbackOnly(ctx, network, address)
			refused.Store(errors.Is(err, errNotThisMachine))
			return conn, err
		}
		transport = guarded
	}
	client.Http = &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	raw, err := client.Raw(http.MethodPost, fmt.Sprintf("/api/v3/connector/actions/%d/key", actionID),
		apiv3.CredentialEntrustKeyRequest{Key: secret.Reveal()}, "")
	if refused.Load() {
		return errNotThisMachine
	}
	if err != nil {
		return err
	}
	var received apiv3.CredentialEntrustKeyResponse
	if json.Unmarshal(raw, &received) != nil || received.State != apiv3.CredentialEntrustmentDone {
		return errors.New("unexpected answer to the key")
	}
	return nil
}

func entrustsKey(provider contract.Provider, account contract.LocalAccount, key string) bool {
	_, reads := provider.(contract.EntrustsKey)
	return reads && account.AccessMode == apiv3.AccessModeAPIKey && keyfingerprint.Known(provider.Name()) && key != ""
}

func keyScheme(address string) string {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	if scheme := strings.ToLower(parsed.Scheme); scheme == "https" || scheme == "http" {
		return scheme
	}
	return ""
}
