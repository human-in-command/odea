package contract

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

const redactedAccountSecret = "[redacted]"

type AccountSecret struct {
	reveal func() string
}

func NewAccountSecret(value string) AccountSecret {
	if value == "" {
		return AccountSecret{}
	}
	return AccountSecret{reveal: func() string { return value }}
}

func (sec AccountSecret) Reveal() string {
	if sec.reveal == nil {
		return ""
	}
	return sec.reveal()
}

func (sec AccountSecret) Empty() bool {
	return sec.Reveal() == ""
}

func (AccountSecret) String() string               { return redactedAccountSecret }
func (AccountSecret) GoString() string             { return redactedAccountSecret }
func (AccountSecret) Format(dst fmt.State, _ rune) { _, _ = io.WriteString(dst, redactedAccountSecret) }
func (AccountSecret) MarshalJSON() ([]byte, error) { return json.Marshal(redactedAccountSecret) }
func (AccountSecret) LogValue() slog.Value         { return slog.StringValue(redactedAccountSecret) }
