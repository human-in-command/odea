// Package v3fake answers the connector tests from the server's API contract: a call to a route the server does not list,
// or a reply or request body its shared type cannot hold, fails the test.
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

// A json.RawMessage body is written off the contract on purpose: it is not checked.
func sent(t testing.TB, method, path string, body any) error {
	if t != nil {
		t.Helper()
	}
	served, err := match(method, path)
	if err != nil {
		return nil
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

// A json.RawMessage reply is written off the contract on purpose: it is not checked.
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

func Route(t testing.TB, method, path string) {
	if t != nil {
		t.Helper()
	}
	if _, err := match(method, path); err != nil {
		_ = fail(t, err)
	}
}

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

func Download(t testing.TB, fake func(path string) (*api.File, error)) func(path string) (*api.File, error) {
	return func(path string) (*api.File, error) {
		Route(t, "GET", path)
		return fake(path)
	}
}

func Call(t testing.TB, fake func(method, path string, body any) (any, error)) func(method, path string, body any) (any, error) {
	return func(method, path string, body any) (any, error) {
		if err := sent(t, method, path, body); err != nil {
			return nil, err
		}
		reply, err := fake(method, path, body)
		return answer(t, method, path, reply, err)
	}
}

func SessionCall(t testing.TB, fake func(method, path string, body any, session int64) (any, error)) func(method, path string, body any, session int64) (any, error) {
	return func(method, path string, body any, session int64) (any, error) {
		if err := sent(t, method, path, body); err != nil {
			return nil, err
		}
		reply, err := fake(method, path, body, session)
		return answer(t, method, path, reply, err)
	}
}

func TimedCall(t testing.TB, fake func(method, path string, body any, timeout time.Duration, session int64) (any, error)) func(method, path string, body any, timeout time.Duration, session int64) (any, error) {
	return func(method, path string, body any, timeout time.Duration, session int64) (any, error) {
		if err := sent(t, method, path, body); err != nil {
			return nil, err
		}
		reply, err := fake(method, path, body, timeout, session)
		return answer(t, method, path, reply, err)
	}
}
