package turnspine

import (
	"errors"
	"slices"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	HiddenTurnText = "[hidden: the key of this turn is no longer known]"
	apiKeySuffix   = "_API_KEY"
)

func (c *Core[C]) WireTurnCredentials(resolve contract.TurnCredentialResolver) {
	c.credentials.WireTurnCredentials(resolve)
}

func (c *Core[C]) MaskHeldCredentials(text string) string { return c.credentials.mask(text) }

func LaunchCredential[C BaseConv](core *Core[C], launch contract.Launch) (contract.LeasedCredential, error) {
	return leaseFor(core, launch.Access(), contract.CredentialRequest{
		ToolAccountID: launch.ToolAccountID, Purpose: apiv3.CredentialLeaseLaunch, ActionID: launch.Action, Tool: core.Tool,
	})
}

func WakeCredential[C BaseConv](core *Core[C], conv C) (contract.LeasedCredential, error) {
	lease, err := wakeLease(core, conv)
	if err == nil {
		KeepCredential(core, conv, lease)
	}
	return lease, err
}

func wakeLease[C BaseConv](core *Core[C], conv C) (contract.LeasedCredential, error) {
	core.Mu.Lock()
	access, sid, key := conv.SpineAccess(), conv.SpineSID(), conv.SpineKey()
	core.Mu.Unlock()
	if sid == 0 {
		sid = DeliveriesSID(core, key)
	}
	return leaseFor(core, access, contract.CredentialRequest{
		ToolAccountID: access.ToolAccountID, Purpose: apiv3.CredentialLeaseWake, SessionID: sid, Tool: core.Tool,
	})
}

func leaseFor[C BaseConv](core *Core[C], access contract.AccountAccess, request contract.CredentialRequest) (contract.LeasedCredential, error) {
	return core.credentials.Lease(access, request)
}

func KeepCredential[C BaseConv](core *Core[C], conv C, lease contract.LeasedCredential) {
	if lease.Secret.Empty() {
		return
	}
	core.Mu.Lock()
	key := conv.SpineKey()
	conv.SetSpineCredentialFingerprint(lease.Fingerprint)
	core.Mu.Unlock()
	core.credentials.Keep(key, lease)
	core.SpinePersist()
}

func CredentialLaunchError(err error) error {
	var refusal *contract.CredentialRefusal
	if errors.As(err, &refusal) {
		return contract.NewCodedRefusal(apiv3.CodeAccountCredentialUnavailable, "%v", err)
	}
	return err
}

func TurnCredentialRefused[C BaseConv](core *Core[C], key string, err error) int {
	if !AbandonRefusedTurn(core.SpineJournal, core.ReportFailure, key, err) {
		return TurnRefused(core, key, err)
	}
	return TurnGaveUp
}

func AbandonRefusedTurn(journal func(string, ...any), report func(contract.TurnResult), key string, err error) bool {
	var refusal *contract.CredentialRefusal
	if !errors.As(err, &refusal) {
		return false
	}
	journal("conversation %s: turn given up, %v", key, err)
	report(contract.TurnResult{Key: key, Cause: err.Error(), GaveUp: true, CredentialRefused: true})
	return true
}

func WithLeasedKey(env []string, goos string, known []string, variable string, secret contract.AccountSecret) []string {
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		same := func(other string) bool { return name == other }
		if goos == "windows" {
			name = strings.ToUpper(name)
			same = func(other string) bool { return strings.EqualFold(name, other) }
		}
		if strings.HasSuffix(name, apiKeySuffix) || same(variable) || slices.ContainsFunc(known, same) {
			continue
		}
		out = append(out, entry)
	}
	return append(out, variable+"="+secret.Reveal())
}

func maskTurn[C BaseConv](core *Core[C], conv C, output, errs string) (string, string, bool) {
	core.Mu.Lock()
	access, key, fingerprint := conv.SpineAccess(), conv.SpineKey(), conv.SpineCredentialFingerprint()
	core.Mu.Unlock()
	if !access.OdeaManaged() {
		return output, errs, true
	}
	secret, known := core.credentials.Unseal(key, fingerprint, func() (contract.LeasedCredential, error) {
		return wakeLease(core, conv)
	})
	if !known {
		return output, HiddenTurnText, false
	}
	return MaskSecret(output, secret.Reveal()), MaskSecret(errs, secret.Reveal()), true
}

func withoutTurnText(facts Facts) Facts {
	facts.ErrMessage = contract.PublicCause(facts.ErrMessage)
	facts.Stderr = HiddenTurnText
	facts.LastTool = ""
	if facts.Text != "" {
		facts.Text = HiddenTurnText
	}
	return facts
}

func judgeCredential[C BaseConv](core *Core[C], conv C, facts Facts, cause string) (contract.CredentialVerdict, string) {
	core.Mu.Lock()
	managed, fingerprint := conv.SpineAccess().OdeaManaged(), conv.SpineCredentialFingerprint()
	core.Mu.Unlock()
	if !managed {
		return contract.CredentialVerdict{}, ""
	}
	return JudgeLeasedTurn(fingerprint, facts.ErrStatus, cause)
}

func JudgeLeasedTurn(fingerprint string, status int, cause string) (contract.CredentialVerdict, string) {
	verdict := contract.JudgeCredential(status, cause)
	if !verdict.Certain {
		fingerprint = ""
	}
	return verdict, fingerprint
}

func usedFingerprint[C BaseConv](core *Core[C], conv C) string {
	core.Mu.Lock()
	defer core.Mu.Unlock()
	if !conv.SpineAccess().OdeaManaged() {
		return ""
	}
	return conv.SpineCredentialFingerprint()
}

func reportSuccess[C BaseConv](core *Core[C], conv C) {
	if fingerprint := usedFingerprint(core, conv); fingerprint != "" {
		core.TurnSucceededWithCredential(conv.SpineKey(), fingerprint)
	}
}
