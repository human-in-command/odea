package installation

// The name is checked before validation: the verify route judges the code and the name without consuming or creating anything.
// Replacing an existing machine must be validated by an administrator in Odea: the installation code alone never replaces one.

import (
	"encoding/json"
	"fmt"
	"net/http"
)

const (
	NameFree         = "free"
	NameExists       = "exists"
	NameRetired      = "retired"
	NameBound        = "linked"
	NameUnverifiable = "unverifiable"
)

type NameCheck struct {
	Machine string `json:"machine"`
	State   string `json:"state"`
	Bound   string `json:"linked,omitempty"`
	Merged  string `json:"merged_into,omitempty"`
	Message string `json:"message"`
}

func NameTaken(name string) string {
	return fmt.Sprintf("%s already exists in Odea: if it is this machine, take the line of \"Reconnect\" on its card, "+
		"Machines screen; otherwise, choose another name", name)
}

func NameOfRetired(name, merged string) string {
	if merged != "" {
		return fmt.Sprintf("%s was merged into %s in Odea: choose another name", name, merged)
	}
	return fmt.Sprintf("%s was retired from Odea: to bring it back, take the line of \"Reconnect\" next to it, "+
		"Machines screen, \"Retired\"; otherwise, choose another name", name)
}

func (v *NameCheck) refused() bool { return v.State == NameExists || v.State == NameRetired }

func buildNameCheck(name, servedMachine, state, mergedInto, linked string) (*NameCheck, bool) {
	v := &NameCheck{Machine: name, State: NameUnverifiable}
	if servedMachine != "" {
		v.Machine = servedMachine
	}
	switch state {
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

func readVerification(name string, status int, raw []byte) *NameCheck {
	return readVerificationReply(name, status, decodePostReply(status, raw))
}

func readVerificationReply(name string, status int, rep postReply) *NameCheck {
	var r struct {
		Machine    json.RawMessage `json:"machine"`
		State      json.RawMessage `json:"state"`
		Linked     json.RawMessage `json:"linked"`
		MergedInto json.RawMessage `json:"merged_into"`
		Why        json.RawMessage `json:"why"`
		WhatToDo   json.RawMessage `json:"what_to_do"`
	}
	_ = json.Unmarshal(rep.raw, &r)
	servedMachine := decodeRawString(r.Machine)
	if status == http.StatusOK {
		if checked, ok := buildNameCheck(name, servedMachine, decodeRawString(r.State), decodeRawString(r.MergedInto), decodeRawString(r.Linked)); ok {
			return checked
		}
	}
	v := &NameCheck{Machine: name, State: NameUnverifiable}
	if servedMachine != "" {
		v.Machine = servedMachine
	}
	if status >= 400 && status < 500 && status != http.StatusNotFound {
		w, q := decodeRawString(r.Why), decodeRawString(r.WhatToDo)
		if rep.refusal != nil {
			if rw := rep.refusal.Why(); rw != "" {
				w = rw
			}
			if rq := rep.refusal.WhatToDo(); rq != "" {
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

// CheckName: `POST /api/v3/enroll/installation/verify` (without a token,
// nothing is consumed).
func CheckName(url, code, name string) *NameCheck {
	st, rep, err := post(url, "/api/v3/enroll/installation/verify", struct {
		Code    string `json:"code"`
		Machine string `json:"machine"`
	}{Code: code, Machine: name})
	if err != nil {
		return &NameCheck{Machine: name, State: NameUnverifiable,
			Message: "name cannot be checked: " + err.Error()}
	}
	return readVerificationReply(name, st, rep)
}
