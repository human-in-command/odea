package domain

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// A refusal of credit does not always say whose account it is. When several
// accounts of the provider are possible on the machine, it is recorded on each of
// them, and the account keeps the instant of that shared refusal: picking one would
// move the sessions of a healthy account to the one that ran out. The mark blocks
// nothing by itself. It says which copies the account's own later reading may clear,
// and it ends with the refusal.

// SharedRefusalsKey is the capabilities key of the shared refusals of an account.
const SharedRefusalsKey = "shared_refusals"

// SharedRefusal is a refusal recorded on every account it may concern.
type SharedRefusal struct {
	// At is when it was received: the MeasuredAt of its window, the At of its pause.
	At time.Time
	// Until is when it stops counting, whether or not a reading arrives.
	Until time.Time
	// Credit: it is about credit, so a reading of the account answers it. An outage of
	// the provider is not.
	Credit bool
}

// SharedRefusalOfPause is the shared refusal behind the pause of a free account.
func SharedRefusalOfPause(pause AccountBackoff) SharedRefusal {
	return SharedRefusal{At: pause.At, Until: pause.Until, Credit: isQuotaPause(pause.Reason)}
}

// PossibleRefusalAccounts lists the accounts of provider a refusal received on a
// machine may concern, insts being the installations of that machine. A tool that
// runs one account at a time can only be on its installation's own account. An
// installation of tool decides alone when it names an account of provider.
func PossibleRefusalAccounts(provider, tool string, insts []Installation, accounts []ToolAccount) []ToolAccount {
	byID := make(map[int64]ToolAccount, len(accounts))
	for _, acc := range accounts {
		if canonicalProvider(acc.Provider) == canonicalProvider(provider) {
			byID[acc.ID] = acc
		}
	}
	if norm := NormalizeToolAlias(strings.TrimSpace(tool)); norm != "" {
		var ofTool []Installation
		for _, inst := range insts {
			if strings.EqualFold(NormalizeToolAlias(inst.Tool), norm) {
				ofTool = append(ofTool, inst)
			}
		}
		if out := possibleAccounts(ofTool, byID); len(out) > 0 {
			return out
		}
	}
	return possibleAccounts(insts, byID)
}

func possibleAccounts(insts []Installation, byID map[int64]ToolAccount) []ToolAccount {
	var out []ToolAccount
	seen := make(map[int64]bool)
	add := func(id int64) bool {
		acc, ok := byID[id]
		if ok && !seen[id] {
			seen[id] = true
			out = append(out, acc)
		}
		return ok
	}
	for _, inst := range insts {
		if inst.ToolAccountID != nil && add(*inst.ToolAccountID) &&
			ParallelAccountsOfInstallation(inst) != ParallelAccountsYes {
			continue
		}
		for _, ia := range inst.Accounts {
			add(ia.ToolAccountID)
		}
	}
	return out
}

// ReadSharedRefusals reads the shared refusals stored on an account.
func ReadSharedRefusals(caps []byte) []SharedRefusal {
	var out []SharedRefusal
	for _, stored := range ReadCapabilities(caps).SharedRefusals {
		at, errAt := time.Parse(time.RFC3339Nano, stored.At)
		until, errUntil := time.Parse(time.RFC3339Nano, stored.Until)
		if errAt == nil && errUntil == nil {
			out = append(out, SharedRefusal{At: at.UTC(), Until: until.UTC(), Credit: stored.Credit})
		}
	}
	return out
}

// MarkSharedRefusal records a shared refusal on an account, and drops the marks of
// refusals already over when it was received.
func MarkSharedRefusal(caps []byte, refusal SharedRefusal) []byte {
	var kept []SharedRefusal
	for _, r := range ReadSharedRefusals(caps) {
		switch {
		case sameInstant(r.At, refusal.At):
			if r.Until.After(refusal.Until) {
				refusal.Until = r.Until
			}
			refusal.Credit = refusal.Credit || r.Credit
		case r.Until.After(refusal.At):
			kept = append(kept, r)
		}
	}
	return writeSharedRefusals(caps, append(kept, refusal))
}

// LiftableSharedRefusals lists the shared refusals of an account that a reading of
// its own taken at readAt answers.
func LiftableSharedRefusals(caps []byte, readAt time.Time) []SharedRefusal {
	return slices.DeleteFunc(ReadSharedRefusals(caps), func(r SharedRefusal) bool { return !r.liftedBy(readAt) })
}

func (r SharedRefusal) liftedBy(readAt time.Time) bool { return r.Credit && r.At.Before(readAt) }

// IsSharedRefusalWindow reports whether w is the copy of one of these refusals.
func IsSharedRefusalWindow(w QuotaWindow, refusals []SharedRefusal) bool {
	return w.Source == QuotaSourceOutOfCredit && w.Utilization != nil && isRefusalAt(refusals, w.MeasuredAt)
}

// HasSharedPause reports whether the pause of an account comes from a shared refusal.
func HasSharedPause(caps []byte, quota string) bool {
	pause := ReadAccountBackoff(caps, quota)
	return pause != nil && isRefusalAt(ReadSharedRefusals(caps), pause.At)
}

// LiftSharedRefusals removes from an account's capabilities the shared refusals a
// reading taken at readAt answers, with the pauses they left.
func LiftSharedRefusals(caps []byte, readAt time.Time) []byte {
	lifted := LiftableSharedRefusals(caps, readAt)
	if len(lifted) == 0 {
		return caps
	}
	kept := slices.DeleteFunc(ReadSharedRefusals(caps), func(r SharedRefusal) bool { return r.liftedBy(readAt) })
	for _, quota := range PauseKeys(caps) {
		if pause := ReadAccountBackoff(caps, quota); pause != nil && isRefusalAt(lifted, pause.At) {
			caps = WriteAccountBackoff(caps, quota, nil)
		}
	}
	return writeSharedRefusals(caps, kept)
}

func isRefusalAt(refusals []SharedRefusal, at time.Time) bool {
	return slices.ContainsFunc(refusals, func(r SharedRefusal) bool { return sameInstant(r.At, at) })
}

func sameInstant(a, b time.Time) bool { return a.UnixMicro() == b.UnixMicro() }

func writeSharedRefusals(caps []byte, refusals []SharedRefusal) []byte {
	// The document is rewritten whole: its other keys stay as they are.
	root := make(map[string]json.RawMessage)
	if len(caps) > 0 {
		_ = json.Unmarshal(caps, &root)
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}
	if len(refusals) == 0 {
		delete(root, SharedRefusalsKey)
	} else {
		stored := make([]apiv3.StoredSharedRefusal, 0, len(refusals))
		for _, r := range refusals {
			stored = append(stored, apiv3.StoredSharedRefusal{
				At:     r.At.UTC().Format(time.RFC3339Nano),
				Until:  r.Until.UTC().Format(time.RFC3339Nano),
				Credit: r.Credit,
			})
		}
		root[SharedRefusalsKey] = storedValue(stored)
	}
	b, err := json.Marshal(root)
	if err != nil {
		return caps
	}
	return b
}
