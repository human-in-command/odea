package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type answerWith func(*http.Request) (*http.Response, error)

func (fn answerWith) RoundTrip(request *http.Request) (*http.Response, error) { return fn(request) }

func answering(status int, body string) *http.Client {
	return &http.Client{Transport: answerWith(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
}

func TestRawReturnsTheBytesReceived(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body, want string
		unreadable bool
	}{
		{"object", 200, `{"z": 1, "a": 2}`, `{"z": 1, "a": 2}`, false},
		{"empty", 204, " \n", "", false},
		{"not json", 200, "<html>", "", true},
		{"two values", 200, "{} {}", "", true},
	} {
		client := New("http://odea.invalid", "jeton-de-test")
		client.Http = answering(tc.status, tc.body)
		got, err := client.Raw("GET", "/api/v3/x", nil, "")
		var away *Unreachable
		if string(got) != tc.want || errors.As(err, &away) != tc.unreadable {
			t.Errorf("%s: %q %v", tc.name, got, err)
		}
	}
	client := New("http://odea.invalid", "jeton-de-test")
	client.Http = answering(409, `{"error":"not_received","why":"w"}`)
	_, err := client.Raw("GET", "/api/v3/x", nil, "")
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.ErrorName != "not_received" || string(refusal.Raw) != `{"error":"not_received","why":"w"}` {
		t.Errorf("refusal: %v", err)
	}
}
