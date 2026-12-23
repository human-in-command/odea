package domain

import (
	"encoding/json"

	"odea/shared/apiv3"
)

// WithLaunchDetails returns a copy of the refusal whose details also hold the
// set fields of d.
func (r *Refusal) WithLaunchDetails(d apiv3.LaunchRefusalDetails) *Refusal {
	cp := *r
	cp.Details = make(openDetails, len(r.Details))
	for k, v := range r.Details {
		cp.Details[k] = v
	}
	putDetail(cp.Details, "account_id", d.AccountID)
	putDetail(cp.Details, "key", d.Key)
	putDetail(cp.Details, "label", d.Label)
	putDetail(cp.Details, "machine", d.Machine)
	putDetail(cp.Details, "machine_id", d.MachineID)
	putDetail(cp.Details, "path", d.Path)
	putDetail(cp.Details, "provider", d.Provider)
	putDetail(cp.Details, "reason_code", d.ReasonCode)
	putDetail(cp.Details, "repository", d.Repository)
	putDetail(cp.Details, "resets_at", d.ResetsAt)
	putDetail(cp.Details, "tool", d.Tool)
	putDetail(cp.Details, "window", d.Window)
	if len(d.AvailableModels) > 0 {
		cp.Details["available_models"] = d.AvailableModels
	}
	return &cp
}

func putDetail[T any](details openDetails, key string, value *T) {
	if value != nil {
		details[key] = *value
	}
}

// LaunchDetails reads the launch facts of the refusal's details; a field with a
// value of another type is left unset.
func (r *Refusal) LaunchDetails() apiv3.LaunchRefusalDetails {
	var d apiv3.LaunchRefusalDetails
	if raw, err := json.Marshal(r.Details); err == nil {
		// A type error leaves that field alone and reads the others.
		_ = json.Unmarshal(raw, &d)
	}
	return d
}
