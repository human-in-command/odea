// Package v3fake holds the fake of the server's API that the connector tests
// answer with. A call to a route the server does not list fails the test, and
// a reply or a request body that the shared type of its route cannot hold
// fails it too. Only
// tests import it.
package v3fake

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/pyjson"
)

type route struct {
	method   string
	segments []string
}

// routes reads the server's route list: the paths of its OpenAPI document,
// which CI completes from the registered Go routes.
var routes = func() []route {
	_, self, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(self), "..", "..", "..", "server", "api", "openapi.v3.yaml"))
	if err != nil {
		panic("v3fake: " + err.Error())
	}
	var out []route
	path := ""
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "  /") && strings.HasSuffix(line, ":"):
			path = strings.TrimSuffix(line[2:], ":")
		case !strings.HasPrefix(line, "    "):
			path = ""
		case path != "" && len(line) > 4 && line[4] != ' ':
			method := strings.ToUpper(strings.TrimSuffix(line[4:], ":"))
			switch method {
			case "GET", "POST", "PUT", "PATCH", "DELETE":
				out = append(out, route{method, strings.Split(path, "/")})
			}
		}
	}
	return out
}()

// match returns the listed template that serves a call, parameters written
// `{}`; the template with the fewest of them wins.
func match(method, path string) (string, error) {
	bare, _, _ := strings.Cut(path, "?")
	segments := strings.Split(bare, "/")
	best, bestParams := "", 0
	for _, r := range routes {
		if r.method != method || len(r.segments) != len(segments) {
			continue
		}
		params, ok := 0, true
		for i, want := range r.segments {
			switch {
			case strings.HasPrefix(want, "{") && segments[i] != "":
				params++
			case want != segments[i]:
				ok = false
			}
		}
		if ok && (best == "" || params < bestParams) {
			template := make([]string, len(r.segments))
			for i, want := range r.segments {
				if template[i] = want; strings.HasPrefix(want, "{") {
					template[i] = "{}"
				}
			}
			best, bestParams = r.method+" "+strings.Join(template, "/"), params
		}
	}
	if best == "" {
		return "", fmt.Errorf("%s %s: no such route on the server", method, bare)
	}
	return best, nil
}

type unserved struct {
	reply  any
	fields []string
	whole  bool
}

// Unserved is a reply carrying fields the connector reads and the type of the
// route does not have, at any depth: the rest of the reply is still checked,
// and the code under test receives the whole of it.
func Unserved(reply any, fields ...string) any { return unserved{reply: reply, fields: fields} }

// OffContract is a reply the server's type of the route cannot hold: nothing
// but the route is checked.
func OffContract(reply any) any { return unserved{reply: reply, whole: true} }

func split(reply any) (received, checked any, err error) {
	u, marked := reply.(unserved)
	if !marked {
		return reply, reply, nil
	}
	if u.whole {
		return u.reply, nil, nil
	}
	raw, err := json.Marshal(u.reply)
	if err != nil {
		return nil, nil, err
	}
	var tree any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&tree); err != nil {
		return nil, nil, err
	}
	for _, field := range u.fields {
		drop(tree, field)
	}
	return u.reply, tree, nil
}

// drop removes a key everywhere in a decoded JSON tree.
func drop(tree any, key string) {
	switch node := tree.(type) {
	case []any:
		for _, item := range node {
			drop(item, key)
		}
	default:
		object := reflect.ValueOf(tree)
		if object.Kind() != reflect.Map {
			return
		}
		object.SetMapIndex(reflect.ValueOf(key), reflect.Value{})
		for _, k := range object.MapKeys() {
			drop(object.MapIndex(k).Interface(), key)
		}
	}
}

// sent holds a request body against the server's type of its route, when the
// route has one: a body the type cannot hold fails the test, and the fake is
// not called. A json.RawMessage is a body written off the contract on purpose.
func sent(t testing.TB, method, path string, body any) error {
	if t != nil {
		t.Helper()
	}
	served, err := match(method, path)
	if err != nil {
		return nil // the route check reports it with the reply
	}
	shape, named := requests[served]
	if !named {
		return nil
	}
	if _, offContract := body.(json.RawMessage); offContract || body == nil {
		return nil
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fail(t, fmt.Errorf("%s: %w", served, err))
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(shape()); err != nil {
		return fail(t, fmt.Errorf("%s: the body does not fit the server's type: %w", served, err))
	}
	return nil
}

// check holds a call and its reply against the server. A json.RawMessage is a
// reply a test writes off the contract on purpose: it is not checked.
func check(method, path string, reply any) error {
	served, err := match(method, path)
	if err != nil {
		return err
	}
	if _, offContract := reply.(json.RawMessage); offContract || reply == nil {
		return nil
	}
	shapes := replies[served]
	if len(shapes) == 0 {
		return nil
	}
	raw, err := json.Marshal(reply)
	if err != nil {
		return fmt.Errorf("%s: %w", served, err)
	}
	var reasons []error
	for _, shape := range shapes {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		target := shape()
		if err := decoder.Decode(target); err != nil {
			reasons = append(reasons, fmt.Errorf("%T: %w", target, err))
			continue
		}
		return nil
	}
	return fmt.Errorf("%s: the reply does not fit the server's type: %w", served, errors.Join(reasons...))
}

// fail reports a call the server would not serve; a helper without a test at
// hand passes nil and the test panics.
func fail(t testing.TB, err error) error {
	if t == nil {
		panic("v3fake: " + err.Error())
	}
	t.Helper()
	t.Errorf("v3fake: %v", err)
	return err
}

// Route fails the test when the server lists no such route.
func Route(t testing.TB, method, path string) {
	if t != nil {
		t.Helper()
	}
	if _, err := match(method, path); err != nil {
		_ = fail(t, err)
	}
}

// Reply is v as the client returns it: the reply of `route`, such as
// "GET /api/v3/pulse", for a test that hands it to a formatting function.
func Reply(t testing.TB, route string, v any) any {
	if t != nil {
		t.Helper()
	}
	method, path, _ := strings.Cut(route, " ")
	received, checked, err := split(v)
	if err == nil {
		err = check(method, path, checked)
	}
	if err != nil {
		_ = fail(t, err)
	}
	return received
}

// JSON is a shared value as the client returns it, keys in order.
func JSON(v any) *pyjson.Object {
	raw, err := json.Marshal(v)
	if err != nil {
		panic("v3fake: " + err.Error())
	}
	loaded, err := pyjson.Load(raw)
	if err != nil {
		panic("v3fake: " + err.Error())
	}
	return pyjson.Obj(loaded)
}

func answer(t testing.TB, method, path string, reply any, err error) (any, error) {
	if t != nil {
		t.Helper()
	}
	if err != nil {
		if _, unknown := match(method, path); unknown != nil {
			_ = fail(t, unknown)
		}
		return reply, err
	}
	received, checked, wrong := split(reply)
	if wrong == nil {
		wrong = check(method, path, checked)
	}
	if wrong != nil {
		return nil, fail(t, wrong)
	}
	return received, nil
}

// Deposit wraps a fake of a binary POST `(path, bytes)`.
func Deposit(test testing.TB, fake func(path string, bytesList []byte) (any, error)) func(path string, bytesList []byte) (json.RawMessage, error) {
	return func(path string, bytesList []byte) (json.RawMessage, error) {
		reply, err := fake(path, bytesList)
		received, err := answer(test, "POST", path, reply, err)
		if err != nil || received == nil {
			return nil, err
		}
		return json.Marshal(received)
	}
}

// Download wraps a fake of a binary GET `(path)`.
func Download(t testing.TB, fake func(path string) (*api.File, error)) func(path string) (*api.File, error) {
	return func(path string) (*api.File, error) {
		Route(t, "GET", path)
		return fake(path)
	}
}

// Call wraps a fake of the shape `(method, path, body)`.
func Call(t testing.TB, fake func(method, path string, body any) (any, error)) func(method, path string, body any) (any, error) {
	return func(method, path string, body any) (any, error) {
		if err := sent(t, method, path, body); err != nil {
			return nil, err
		}
		reply, err := fake(method, path, body)
		return answer(t, method, path, reply, err)
	}
}

// SessionCall wraps a fake of the shape `(method, path, body, session)`.
func SessionCall(t testing.TB, fake func(method, path string, body any, session int64) (any, error)) func(method, path string, body any, session int64) (any, error) {
	return func(method, path string, body any, session int64) (any, error) {
		if err := sent(t, method, path, body); err != nil {
			return nil, err
		}
		reply, err := fake(method, path, body, session)
		return answer(t, method, path, reply, err)
	}
}

// TimedCall wraps a fake of the shape `(method, path, body, timeout, session)`.
func TimedCall(t testing.TB, fake func(method, path string, body any, timeout time.Duration, session int64) (any, error)) func(method, path string, body any, timeout time.Duration, session int64) (any, error) {
	return func(method, path string, body any, timeout time.Duration, session int64) (any, error) {
		if err := sent(t, method, path, body); err != nil {
			return nil, err
		}
		reply, err := fake(method, path, body, timeout, session)
		return answer(t, method, path, reply, err)
	}
}
