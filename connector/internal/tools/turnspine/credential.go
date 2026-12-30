package turnspine

import (
	"errors"
	"slices"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const (
	hiddenTurnText = "[hidden: the key of this turn is no longer known]"
	apiKeySuffix   = "_API_KEY"
)

func (c *Core[C]) WireTurnCredentials(resolve contract.TurnCredentialResolver) {
	c.Mu.Lock()
	c.ResolveCredential = resolve
	c.Mu.Unlock()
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
	if !access.OdeaManaged() {
		return contract.LeasedCredential{}, nil
	}
	core.Mu.Lock()
	resolve := core.ResolveCredential
	core.Mu.Unlock()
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

func KeepCredential[C BaseConv](core *Core[C], conv C, lease contract.LeasedCredential) {
	if lease.Secret.Empty() {
		return
	}
	core.Mu.Lock()
	key := conv.SpineKey()
	conv.SetSpineCredentialFingerprint(lease.Fingerprint)
	core.Mu.Unlock()
	core.credentials.keep(key, lease)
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
	var refusal *contract.CredentialRefusal
	if !errors.As(err, &refusal) {
		return TurnRefused(core, key, err)
	}
	core.SpineJournal("conversation %s: turn given up, %v", key, err)
	core.ReportFailure(contract.TurnResult{Key: key, Cause: err.Error(), GaveUp: true, CredentialRefused: true})
	return TurnGaveUp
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
	lease := core.credentials.held(key)
	if lease.Secret.Empty() {
		found, err := wakeLease(core, conv)
		if err != nil || found.Fingerprint != fingerprint {
			return output, hiddenTurnText, false
		}
		lease = found
	}
	return MaskSecret(output, lease.Secret.Reveal()), MaskSecret(errs, lease.Secret.Reveal()), true
}

func withoutTurnText(facts Facts) Facts {
	facts.ErrMessage = contract.PublicCause(facts.ErrMessage)
	facts.Stderr = hiddenTurnText
	facts.LastTool = ""
	if facts.Text != "" {
		facts.Text = hiddenTurnText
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
	verdict := contract.JudgeCredential(facts.ErrStatus, cause)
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
