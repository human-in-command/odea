package delivery

import (
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
)

const (
	Version       = "1"
	WaitS         = 25
	QuietOutageS  = 300.0 // an Odea outage is silenced to the session below this
	MaxBackoffS   = 60.0
	LifetimeS     = 1.0
	EntriesS      = 1.0
	RetakeS       = 10.0 // retry of the sessions to be resumed (Odea unreachable)
	Prefix        = "[odea-connector]"
	Agent         = "odea-connector/livraison-" + Version
	maxStreamWait = 30.0
)

var reKey = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,200}$`)

var SignalFields = []string{"tool", "session_id", "key", "pid", "socket", "token", "mode", "name",
	"repository", "cwd", "access", "mailbox", "signalled_at", "action"}

// Call: Odea's API with the machine's token (errors: *api.Refusal,
// *api.Unreachable). `session`: 0 for none.
type Call func(method, path string, body any, timeout time.Duration, session int64) (json.RawMessage, error)

type DeliveryRefusal = local.DeliveryRefusal

func refusal(code, why string) error { return &DeliveryRefusal{Code: code, Why: why} }

func agoraCode(err error) string {
	var r *api.Refusal
	if errors.As(err, &r) {
		return r.ErrorName
	}
	return "agora_injoignable"
}

func isAgora(err error) bool {
	var r *api.Refusal
	var i *api.Unreachable
	return errors.As(err, &r) || errors.As(err, &i)
}
