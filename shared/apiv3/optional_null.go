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

func OptValue[T any](v T) OptionalNull[T] { return OptionalNull[T]{set: true, value: &v} }

func OptNull[T any]() OptionalNull[T] { return OptionalNull[T]{set: true} }

func OptPtr[T any](p *T) OptionalNull[T] {
	if p == nil {
		return OptNull[T]()
	}
	v := *p
	return OptValue(v)
}

func (o OptionalNull[T]) IsZero() bool { return !o.set }

func (o OptionalNull[T]) IsSet() bool { return o.set }

func (o OptionalNull[T]) Ptr() *T { return o.value }

func (o OptionalNull[T]) MarshalJSON() ([]byte, error) {
	if o.value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*o.value)
}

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
