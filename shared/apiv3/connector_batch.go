package apiv3

// ConnectorAckCode is the rejection reason code for a connector metrics/activity entry.
type ConnectorAckCode string

// Connector acknowledgment rejection codes.
const (
	ConnectorAckForeignMachine ConnectorAckCode = "foreign_machine"
	ConnectorAckSessionEnded   ConnectorAckCode = "session_ended"
	ConnectorAckUnknown        ConnectorAckCode = "unknown"
)

// AllConnectorAckCodes returns every connector acknowledgment rejection code.
func AllConnectorAckCodes() []ConnectorAckCode {
	return []ConnectorAckCode{
		ConnectorAckForeignMachine,
		ConnectorAckSessionEnded,
		ConnectorAckUnknown,
	}
}

// Valid reports whether c is one of the closed list.
func (c ConnectorAckCode) Valid() bool {
	switch c {
	case ConnectorAckForeignMachine, ConnectorAckSessionEnded, ConnectorAckUnknown:
		return true
	default:
		return false
	}
}

// ConnectorFoldersResponse is returned by GET /api/v3/connector/folders.
type ConnectorFoldersResponse struct {
	Machine string   `json:"machine"`
	Folders []string `json:"folders"`
}

// SessionMetricAckEntry is one session receipt returned by PUT /api/v3/connector/sessions/metrics.
type SessionMetricAckEntry struct {
	SessionID            int64             `json:"session_id"`
	Taken                bool              `json:"taken"`
	Code                 *ConnectorAckCode `json:"code,omitempty"`
	Reason               *string           `json:"reason,omitempty"`
	AutoHandoffTriggered *bool             `json:"auto_handoff_triggered,omitempty"`
	ObservedCompactions  *[]int64          `json:"observed_compactions,omitempty"`
}

// SessionsMetricsResponse is returned by PUT /api/v3/connector/sessions/metrics.
type SessionsMetricsResponse struct {
	Sessions []SessionMetricAckEntry `json:"sessions"`
}

// ActivityAckEntry is one session receipt returned by PUT /api/v3/connector/activity.
type ActivityAckEntry struct {
	SessionID int64             `json:"session_id"`
	Taken     bool              `json:"taken"`
	Code      *ConnectorAckCode `json:"code,omitempty"`
	Reason    *string           `json:"reason,omitempty"`
}

// ConnectorActivityResponse is returned by PUT /api/v3/connector/activity.
type ConnectorActivityResponse struct {
	Sessions []ActivityAckEntry `json:"sessions"`
}
