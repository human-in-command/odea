package connector

import (
	"bytes"
	"encoding/json"
	"math/big"
	"reflect"
	"slices"
)

// configVersion holds the opaque JSON configuration version returned by
// /api/v3/connector/config and /api/v3/connector/actions while preserving
// Python-compatible truthiness, string formatting, and equality semantics.
type configVersion struct {
	raw json.RawMessage
}

func newConfigVersion(raw json.RawMessage) configVersion {
	t := rawTrimmed(raw)
	if len(t) == 0 {
		return configVersion{}
	}
	return configVersion{raw: slices.Clone(t)}
}

func configVersionFromString(s string) configVersion {
	b, _ := json.Marshal(s)
	return configVersion{raw: b}
}

func (v configVersion) Truthy() bool {
	return rawTruthy(v.raw)
}

func (v configVersion) String() string {
	return rawStr(v.raw)
}

func (v configVersion) Equal(other configVersion) bool {
	nullA, nullB := rawIsNull(v.raw), rawIsNull(other.raw)
	if nullA || nullB {
		return nullA && nullB
	}
	if sa, okA := rawString(v.raw); okA {
		sb, okB := rawString(other.raw)
		return okB && sa == sb
	}
	if _, okB := rawString(other.raw); okB {
		return false
	}
	if na, okA := numberOrBoolRaw(v.raw); okA {
		if nb, okB := numberOrBoolRaw(other.raw); okB {
			return na.Cmp(nb) == 0
		}
		return false
	}
	return reflect.DeepEqual(rawAny(v.raw), rawAny(other.raw))
}

func numberOrBoolRaw(raw json.RawMessage) (*big.Float, bool) {
	t := rawTrimmed(raw)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil, false
	}
	if bytes.Equal(t, []byte("true")) {
		return big.NewFloat(1), true
	}
	if bytes.Equal(t, []byte("false")) {
		return big.NewFloat(0), true
	}
	if t[0] == '"' || t[0] == '[' || t[0] == '{' {
		return nil, false
	}
	f, _, err := big.ParseFloat(string(t), 10, 200, big.ToNearestEven)
	return f, err == nil
}
