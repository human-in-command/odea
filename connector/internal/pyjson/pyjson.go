// Reads and writes JSON the way the machine's Python client does: object keys keep their order, numbers stay exact.
// Output must match json.dumps(..., ensure_ascii=False, indent=...) byte for byte: the port must keep the same bytes.
package pyjson

type Object struct {
	keys   []string
	values map[string]any
}

func New() *Object { return &Object{values: map[string]any{}} }

func O(pairs ...any) *Object {
	o := New()
	for i := 0; i+1 < len(pairs); i += 2 {
		o.Set(pairs[i].(string), pairs[i+1])
	}
	return o
}

func (o *Object) Set(k string, v any) {
	if _, ok := o.values[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.values[k] = v
}

func (o *Object) Get(k string) any {
	if o == nil {
		return nil
	}
	return o.values[k]
}

func (o *Object) Has(k string) bool {
	if o == nil {
		return false
	}
	_, ok := o.values[k]
	return ok
}

func (o *Object) Del(k string) {
	if !o.Has(k) {
		return
	}
	delete(o.values, k)
	for i, c := range o.keys {
		if c == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return append([]string(nil), o.keys...)
}

func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

func (o *Object) MarshalJSON() ([]byte, error) { return []byte(Dumps(o, -1)), nil }
