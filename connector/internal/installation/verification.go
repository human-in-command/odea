package installation

// The machine name checked with Odea BEFORE validation (in a beta test,
// `machine_exists` only appeared at the refusal, once everything had been
// validated). `POST /api/v3/enroll/installation/verify` judges the code and
// the name without consuming or creating anything. When the machine exists,
// the page (or the text) offers "Remplacer la machine X (son jeton sera
// révoqué)": enrollment then goes through a short code that the
// administrator validates in Odea — replacement is never the doing of the
// installation code alone.

import (
	"encoding/json"
	"fmt"
	"net/http"

	"odea/connector/internal/api"
	"odea/connector/internal/words"
	"odea/shared/apiv3"
)

// The states of a checked name.
const (
	NameFree         = "libre"        // nobody bears this name: new enrollment
	NameExists       = "existe"       // a machine of this name has an active token
	NameRetired      = "retiree"      // a retired machine of the same account bears this name
	NameBound        = "liee"         // the code reinstalls this machine ("Réinstaller" of the interface)
	NameUnverifiable = "inverifiable" // Odea unreachable, or the code refused (said)
)

// NameCheck: what the page and the text say about the chosen name.
type NameCheck struct {
	Machine string `json:"machine"`
	State   string `json:"etat"`
	Bound   string `json:"liee,omitempty"`
	Merged  string `json:"fusionnee,omitempty"` // the machine a retired one was merged into
	Message string `json:"message"`
}

// NameTaken: what to do when a machine of the same account already has this
// name. Only a code created from that machine's card connects it again.
func NameTaken(name string) string {
	return fmt.Sprintf("%s already exists in Odea: if it is this machine, take the line of \"Reconnect\" on its card, "+
		"Machines screen; otherwise, choose another name", name)
}

// NameOfRetired: what to do when the name is the one of a retired machine of the
// same account. Only a code created next to that machine brings it back; one
// merged into another does not come back.
func NameOfRetired(name, merged string) string {
	if merged != "" {
		return fmt.Sprintf("%s was merged into %s in Odea: choose another name", name, merged)
	}
	return fmt.Sprintf("%s was retired from Odea: to bring it back, take the line of \"Reconnect\" next to it, "+
		"Machines screen, \"Retired\"; otherwise, choose another name", name)
}

// refused: whether this name cannot be enrolled with this code.
func (v *NameCheck) refused() bool { return v.State == NameExists || v.State == NameRetired }

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func buildNameCheck(name, servedMachine, state, mergedInto, linked string) (*NameCheck, bool) {
	v := &NameCheck{Machine: name, State: NameUnverifiable}
	if servedMachine != "" {
		v.Machine = servedMachine
	}
	switch words.Local(words.NameState, state) {
	case NameFree:
		v.State, v.Message = NameFree, fmt.Sprintf("%s: name available on Odea", v.Machine)
		return v, true
	case NameExists:
		v.State = NameExists
		v.Message = NameTaken(v.Machine)
		return v, true
	case NameRetired:
		v.State, v.Merged = NameRetired, mergedInto
		v.Message = NameOfRetired(v.Machine, v.Merged)
		return v, true
	case NameBound:
		v.State, v.Bound = NameBound, linked
		v.Machine = v.Bound
		v.Message = fmt.Sprintf("this code reinstalls %s (its token will be replaced)", v.Bound)
		return v, true
	}
	return v, false
}

// readVerification: the route's response, in words (pure).
func readVerification(name string, status int, rep map[string]any) *NameCheck {
	return readVerificationWithRefusal(name, status, rep, nil)
}

func readVerificationReply(name string, status int, rep postReply) *NameCheck {
	if status == http.StatusOK && len(rep.raw) > 0 {
		var resp apiv3.InstallationVerifyResponse
		if json.Unmarshal(rep.raw, &resp) == nil {
			if checked, ok := buildNameCheck(name, field(rep.body, "machine"), string(resp.State), derefStr(resp.MergedInto), derefStr(resp.Linked)); ok {
				return checked
			}
		}
	}
	return readVerificationWithRefusal(name, status, rep.body, rep.refusal)
}

func readVerificationWithRefusal(name string, status int, rep map[string]any, refusal *api.Refusal) *NameCheck {
	v := &NameCheck{Machine: name, State: NameUnverifiable}
	if m := field(rep, "machine"); m != "" {
		v.Machine = m
	}
	if status == http.StatusOK {
		if checked, ok := buildNameCheck(name, field(rep, "machine"), field(rep, "state"), field(rep, "merged_into"), field(rep, "linked")); ok {
			return checked
		}
	}
	if status >= 400 && status < 500 && status != http.StatusNotFound {
		w, q := field(rep, "why"), field(rep, "what_to_do")
		if refusal != nil {
			if rw := refusal.Why(); rw != "" {
				w = rw
			}
			if rq := refusal.WhatToDo(); rq != "" {
				q = rq
			}
		}
		if w != "" {
			v.Message = w
			if q != "" {
				v.Message += " → " + q
			}
			return v
		}
	}
	v.Message = "name cannot be checked with Odea right now (it will be checked on confirmation)"
	return v
}

func readVerificationRaw(name string, status int, raw []byte, rep map[string]any) *NameCheck {
	return readVerificationReply(name, status, postReply{raw: raw, body: rep})
}

// CheckName: `POST /api/v3/enroll/installation/verify` (without a token,
// nothing is consumed).
func CheckName(url, code, name string) *NameCheck {
	st, rep, err := post(url, "/api/v3/enroll/installation/verify", map[string]any{"code": code, "machine": name})
	if err != nil {
		return &NameCheck{Machine: name, State: NameUnverifiable,
			Message: "name cannot be checked: " + err.Error()}
	}
	return readVerificationReply(name, st, rep)
}
