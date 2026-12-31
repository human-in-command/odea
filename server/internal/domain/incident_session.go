package domain

import (
	"encoding/json"
	"strings"
)

type IncidentSession struct {
	ID   int64
	Code string
	Key  string
}

type incidentSessionDetails struct {
	SessionID  json.Number `json:"session_id"`
	SessionKey string      `json:"session_key"`
}

// SessionClaim is what a reported incident says of its session: a number, else a key or code (#3107).
func (i ConnectorIncident) SessionClaim() (int64, string) {
	var details incidentSessionDetails
	_ = json.Unmarshal(i.Details, &details)
	if i.SessionID != nil {
		return *i.SessionID, ""
	}
	if number, err := details.SessionID.Int64(); err == nil && number > 0 {
		return number, ""
	}
	if key := strings.TrimSpace(details.SessionKey); key != "" {
		return 0, key
	}
	return 0, strings.TrimSpace(i.SessionCode)
}

// AttachSession records the verified session, nil when the claim matched none (#3107).
func (i *ConnectorIncident) AttachSession(found *IncidentSession) {
	i.SessionID = nil
	if found == nil {
		return
	}
	i.SessionID = &found.ID
	if i.SessionCode == "" || i.SessionCode == found.Key {
		i.SessionCode = found.Code
	}
}
