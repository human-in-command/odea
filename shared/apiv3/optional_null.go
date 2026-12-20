package apiv3

import (
	"bytes"
	"encoding/json"
)

// OptionalNull is a JSON field that is absent in its zero value, null when set
// with nil, or the marshaled value of T. Used with `,omitzero`.
type OptionalNull[T any] struct {
	set   bool
	value *T
}

// OptValue builds a set OptionalNull holding v.
func OptValue[T any](v T) OptionalNull[T] { return OptionalNull[T]{set: true, value: &v} }

// OptNull builds a set OptionalNull representing an explicit JSON null.
func OptNull[T any]() OptionalNull[T] { return OptionalNull[T]{set: true} }

// OptPtr builds a set OptionalNull holding *p when p is non-nil, or JSON null
// when p is nil.
func OptPtr[T any](p *T) OptionalNull[T] {
	if p == nil {
		return OptNull[T]()
	}
	v := *p
	return OptValue(v)
}

// IsZero reports whether the field should be omitted under `,omitzero`.
func (o OptionalNull[T]) IsZero() bool { return !o.set }

// IsSet reports whether the field was explicitly present (either null or a value).
func (o OptionalNull[T]) IsSet() bool { return o.set }

// Ptr returns the inner value pointer, or nil when absent or JSON null.
func (o OptionalNull[T]) Ptr() *T { return o.value }

// MarshalJSON writes null when set without a value, or the JSON encoding of T.
func (o OptionalNull[T]) MarshalJSON() ([]byte, error) {
	if o.value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*o.value)
}

// UnmarshalJSON keeps absent (set=false), JSON null (set=true, value=nil), and
// present values (set=true, value=&v) distinct.
func (o *OptionalNull[T]) UnmarshalJSON(data []byte) error {
	o.set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.value = &v
	return nil
}

// WebContractType declares the TypeScript shape MarshalJSON writes, for
// odea-webcontract: "%s | null" is instantiated with the type argument.
func (OptionalNull[T]) WebContractType() string { return "%s | null" }
