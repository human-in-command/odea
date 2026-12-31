package domain

import "regexp"

// A session can be named by a field of any event, nested at any depth, including an event this version does not know: so no struct can hold its shape.
type LineFields = map[string]any

var sessionRef = regexp.MustCompile(`^[^\s#"]+@[^\s#"]+#([a-z0-9]{5})$`)

// Any other field is free text (a reason, a title) and is never read nor changed.
var sessionFields = map[string]bool{
	"qui": true, "who": true, "session": true, "invite": true, "invited": true,
	"releve": true, "successor": true, "ancienne": true, "predecessor": true,
	"requester": true, "requester_handle": true, "retire": true, "par_qui": true, "avec": true,
	"invitee": true, "participant": true, "removed": true, "creator": true,
}

func AddSessionRefs(refs map[string]string, data LineFields) {
	mapSessionRefs(data, func(ref, code string) string {
		refs[ref] = code
		return ref
	})
}

func NameSessions(data LineFields, names map[string]string) LineFields {
	return mapSessionRefs(data, func(ref, code string) string {
		if name := names[ref]; name != "" {
			return ref[:len(ref)-len(code)] + name
		}
		return ref
	})
}

func mapSessionRefs(data LineFields, replace func(ref, code string) string) LineFields {
	return mapSessionRefsUnder(data, "", replace)
}

func mapSessionRefsUnder(data LineFields, parent string, replace func(ref, code string) string) LineFields {
	var value func(v any) any
	value = func(v any) any {
		switch t := v.(type) {
		case string:
			if m := sessionRef.FindStringSubmatch(t); m != nil {
				return replace(t, m[1])
			}
		case []any:
			out := make([]any, len(t))
			for i, e := range t {
				out[i] = value(e)
			}
			return out
		}
		return v
	}
	out := make(LineFields, len(data))
	for k, v := range data {
		switch nested := v.(type) {
		case LineFields:
			v = mapSessionRefsUnder(nested, k, replace)
		default:
			if sessionFields[k] || (parent == "actor" && k == "name") {
				v = value(v)
			}
		}
		out[k] = v
	}
	return out
}
