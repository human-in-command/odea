// Package api is Odea's HTTP client (formerly `agora_http.py`): a single
// way to call Odea, with the machine's token in a header (`X-Odea-Token`)
// and, if needed, the session on whose behalf we act (`X-Odea-Session`).
// The token never appears in an error, a log or a returned value.
//
// The client only; it serves the connector. The `odea` command never calls
// it: it goes through the connector's socket.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/pyjson"
	"odea/shared/apiv3"
)

// DefaultAgent: the default User-Agent.
const DefaultAgent = "odea-connector/1"

// connectorPrefix: paths the server leaves out of its own NUL check because the
// connector reports every session's state in one batch and gives up an action
// report on a 4xx — a NUL in a session must not lose the whole lot.
const connectorPrefix = "/api/v3/connector/"

// Call: what the operations need. In tests, a fake Call, never a server.
type Call interface {
	Do(method, path string, body any, session string) (any, error)
}

// Unreachable: Odea does not answer (or not readably). No secret. `cause`:
// the original network error when there is one, so that `errors.Is(err,
// ErrTimeout)` recognizes it through Unreachable.
type Unreachable struct {
	Reason string
	cause  error
}

func (e *Unreachable) Error() string { return e.Reason }
func (e *Unreachable) Unwrap() error { return e.cause }

// unreachable: the network error of a call → *Unreachable, same text, cause
// kept.
func unreachable(err error) *Unreachable { return &Unreachable{Reason: err.Error(), cause: err} }

// Refusal: Odea answered with an HTTP error (Odea's error body: `error`,
// `why`, `what_to_do`; never the headers).
type Refusal struct {
	Code      int
	Body      map[string]any // free JSON by nature: an error body can carry any shape; the typed view is Envelope
	ErrorName string
	// Envelope: typed decode into apiv3.ErrorResponse when the error body
	// matches the canonical shape; nil when the body is not JSON or a field has
	// an unexpected shape (Body and PyBody still keep the decoded JSON).
	Envelope *apiv3.ErrorResponse
	// PyBody: the same body, keys in the order received (for `--json`); an
	// empty object if the body is not one.
	PyBody *pyjson.Object
}

// NewRefusal follows `RefusAgora.__init__`.
func NewRefusal(code int, body map[string]any) *Refusal { // free JSON by nature, see Refusal.Body
	if body == nil {
		body = map[string]any{} // free JSON by nature, see Refusal.Body
	}
	return &Refusal{
		Code:      code,
		Body:      body,
		ErrorName: refusalErrorName(code, body["error"]),
		PyBody:    pyjson.New(),
	}
}

func refusalErrorName(code int, e any) string {
	if e == nil {
		return "http_" + strconv.Itoa(code)
	}
	switch x := e.(type) {
	case string:
		if x != "" {
			return x
		}
	case bool:
		if x {
			return "True"
		}
	case int:
		if x != 0 {
			return strconv.Itoa(x)
		}
	case int64:
		if x != 0 {
			return strconv.FormatInt(x, 10)
		}
	case float64:
		if s := formatFloatErrorName(x); s != "" {
			return s
		}
	case json.Number:
		if f, err := x.Float64(); err != nil || f != 0 {
			return string(x)
		}
	default:
		rv := reflect.ValueOf(e)
		if (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map) && rv.Len() == 0 {
			return "http_" + strconv.Itoa(code)
		}
		return fmt.Sprint(x)
	}
	return "http_" + strconv.Itoa(code)
}

func formatFloatErrorName(x float64) string {
	switch {
	case x == 0:
		return ""
	case math.IsNaN(x):
		return "nan"
	case math.IsInf(x, 1):
		return "inf"
	case math.IsInf(x, -1):
		return "-inf"
	case x == math.Trunc(x) && math.Abs(x) < 1e16:
		return strconv.FormatFloat(x, 'f', 1, 64)
	default:
		return strconv.FormatFloat(x, 'g', -1, 64)
	}
}

// DecodeRefusal decodes an HTTP error response into a *Refusal. It attempts a
// typed decode into apiv3.ErrorResponse and falls back to the raw map if any
// field has an unexpected shape, preserving Code, Body, ErrorName, Why, and
// WhatToDo.
func DecodeRefusal(code int, raw []byte) *Refusal {
	text := strings.ToValidUTF8(string(raw), "\uFFFD")
	var body map[string]any // free JSON by nature, see Refusal.Body
	if json.Unmarshal([]byte(text), &body) != nil {
		body = nil
	}
	r := NewRefusal(code, body)
	var env apiv3.ErrorResponse
	if body != nil && json.Unmarshal([]byte(text), &env) == nil {
		r.Envelope = &env
		if env.Error != "" {
			r.ErrorName = string(env.Error)
		}
	}
	return r
}

func (r *Refusal) Error() string {
	return strings.TrimSpace(fmt.Sprintf("HTTP %d %s : %s", r.Code, r.ErrorName, r.Why()))
}

// Why and WhatToDo: the fields of the error body.
func (r *Refusal) Why() string {
	if r.Envelope != nil && r.Envelope.Why != "" {
		return r.Envelope.Why
	}
	s, _ := r.Body["why"].(string)
	return s
}

func (r *Refusal) WhatToDo() string {
	if r.Envelope != nil && r.Envelope.WhatToDo != "" {
		return r.Envelope.WhatToDo
	}
	s, _ := r.Body["what_to_do"].(string)
	return s
}

// Client calls Odea.
type Client struct {
	URL     string
	Token   string
	Agent   string
	Timeout time.Duration
	Http    *http.Client
	// Ordered: responses as pyjson values (ordered objects), as the Python
	// reads them; otherwise maps.
	Ordered bool
	// Alias: when non-empty, sent in the X-Odea-Alias header to track
	// retired command aliases.
	Alias         string
	SessionSecret apiv3.SessionSecret
}

// New: a client with the Python's default values (15 s).
func New(agoraURL, token string) *Client {
	return &Client{URL: agoraURL, Token: token, Agent: DefaultAgent, Timeout: 15 * time.Second,
		Http: &http.Client{Transport: Transport, CheckRedirect: CheckRedirect}}
}

// Transport: the HTTP transport of all the machine's calls. Go's default one
// speaks HTTP/2 to Odea (behind Caddy) without ever checking that a
// connection is still alive: after a network change (Wi-Fi → tethering), the
// previous connection, dead without having been closed, was reused for every
// call, which timed out — for 19 h on one laptop, until the connector
// restarted. Here, a connection silent for SendPingTimeout gets a PING;
// without an answer within PingTimeout, it is closed and the next call opens
// a new one, with a new resolution. WriteByteTimeout: a write blocked for 15
// s also closes the connection.
var Transport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.HTTP2 = &http.HTTP2Config{SendPingTimeout: 15 * time.Second, PingTimeout: 10 * time.Second,
		WriteByteTimeout: 15 * time.Second}
	return t
}()

// CheckRedirect follows a redirect only on the same host, and never from
// https to http, and stops after 10 redirects as Go does by default.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("redirect refused: stopped after %d redirects", len(via))
	}
	if len(via) == 0 {
		return nil
	}
	if req.URL.Host != via[0].URL.Host {
		return fmt.Errorf("redirect refused: %s does not redirect to %s",
			via[0].URL.Host, req.URL.Host)
	}
	if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return fmt.Errorf("redirect refused: %s does not downgrade https", via[0].URL.Host)
	}
	return nil
}

// Do: a JSON call; returns the decoded body (nil if empty). Errors:
// *Refusal or *Unreachable. Empty `session`: no session header.
func (c *Client) Do(method, path string, body any, session string) (any, error) {
	_, v, err := c.DoRaw(method, path, body, session)
	return v, err
}

// ConditionalResponse holds the outcome of a conditional HTTP GET using
// If-None-Match (200 OK or 304 Not Modified).
type ConditionalResponse struct {
	NotModified bool
	ETag        string
	Raw         []byte
}

// GetConditional performs a GET request to path using the machine's token,
// sending If-None-Match when etag is non-empty. Returns NotModified=true on
// HTTP 304, the response ETag and body bytes on 2xx, or *Refusal / *Unreachable.
func (c *Client) GetConditional(path, etag string) (ConditionalResponse, error) {
	headers := map[string]string{"X-Odea-Token": c.Token}
	if etag != "" {
		headers["If-None-Match"] = etag
	}
	if c.Alias != "" {
		headers["X-Odea-Alias"] = c.Alias
	}
	agent := c.Agent
	if agent == "" {
		agent = DefaultAgent
	}
	headers["User-Agent"] = agent
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	status, raw, respHeaders, err := RequestHeaders("GET", strings.TrimRight(c.URL, "/")+path, nil, headers, timeout, c.Http)
	if err != nil {
		if errors.Is(err, ErrUnreadableAddress) {
			return ConditionalResponse{}, &Unreachable{Reason: "unreadable Odea URL"}
		}
		return ConditionalResponse{}, unreachable(err)
	}
	respETag := strings.TrimSpace(respHeaders.Get("ETag"))
	if status == http.StatusNotModified {
		return ConditionalResponse{NotModified: true, ETag: respETag}, nil
	}
	if status >= 400 {
		return ConditionalResponse{}, DecodeRefusal(status, raw)
	}
	return ConditionalResponse{ETag: respETag, Raw: raw}, nil
}

func (c *Client) Raw(method, path string, body any, session string) (json.RawMessage, error) {
	status, raw, err := c.send(method, path, body, session)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		_, err := InterpretOrdered(status, raw)
		return nil, err
	}
	text := bytes.ToValidUTF8(raw, []byte("\uFFFD"))
	if len(bytes.TrimSpace(text)) == 0 {
		return nil, nil
	}
	if !json.Valid(text) {
		return nil, &Unreachable{Reason: unreadableAnswer}
	}
	return text, nil
}

// DoRaw: like Do, also returning the raw response bytes before decoding.
func (c *Client) DoRaw(method, path string, body any, session string) ([]byte, any, error) {
	status, raw, err := c.send(method, path, body, session)
	if err != nil {
		return nil, nil, err
	}
	if c.Ordered {
		v, err := InterpretOrdered(status, raw)
		return raw, v, err
	}
	v, err := Interpret(status, raw)
	return raw, v, err
}

const unreadableAnswer = "unreadable response from Odea (expected JSON)"

func (c *Client) send(method, path string, body any, session string) (int, []byte, error) {
	var data io.Reader
	if body != nil {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if err := e.Encode(body); err != nil {
			return 0, nil, &Unreachable{Reason: "unreadable body (" + fmt.Sprintf("%T", err) + ")"}
		}
		if encodedHoldsNUL(b.Bytes()) && !strings.HasPrefix(path, connectorPrefix) {
			return 0, nil, nulBodyRefusal()
		}
		data = &b
	}
	headers := map[string]string{"X-Odea-Token": c.Token}
	if body != nil {
		headers["Content-Type"] = "application/json"
	}
	if session != "" {
		headers["X-Odea-Session"] = session
		if c.SessionSecret != "" {
			headers[apiv3.SessionSecretHeader] = c.SessionSecret.Reveal()
		}
	}
	if c.Alias != "" {
		headers["X-Odea-Alias"] = c.Alias
	}
	agent := c.Agent
	if agent == "" {
		agent = DefaultAgent
	}
	headers["User-Agent"] = agent
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	status, raw, err := Request(method, strings.TrimRight(c.URL, "/")+path, data, headers, timeout, c.Http)
	if err != nil {
		if errors.Is(err, ErrUnreadableAddress) {
			return 0, nil, &Unreachable{Reason: "unreadable Odea URL"}
		}
		return 0, nil, unreachable(err)
	}
	return status, raw, nil
}

// InterpretOrdered: like Interpret, as pyjson values (ordered objects,
// the Python's `json.loads`).
func InterpretOrdered(status int, raw []byte) (any, error) {
	text := strings.ToValidUTF8(string(raw), "\uFFFD")
	if status >= 400 {
		r, err := Interpret(status, raw)
		var refusal *Refusal
		if errors.As(err, &refusal) {
			if v, e := pyjson.Load([]byte(text)); e == nil {
				if o := pyjson.Obj(v); o != nil {
					refusal.PyBody = o
				}
			}
		}
		return r, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	v, err := pyjson.Load([]byte(text))
	if err != nil {
		return nil, &Unreachable{Reason: unreadableAnswer}
	}
	return v, nil
}

// Interpret: the HTTP code and the body → the value, *Refusal or
// *Unreachable.
func Interpret(status int, raw []byte) (any, error) {
	text := strings.ToValidUTF8(string(raw), "�")
	if status >= 400 {
		return nil, DecodeRefusal(status, raw)
	}
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil, &Unreachable{Reason: unreadableAnswer}
	}
	return v, nil
}

// Request: the machine's single point of HTTP execution — a request, without
// token or Odea header: `Client.Do` uses it to talk to Odea, and
// `installation.poster`, `fournisseurs.getJSON` and `update.ReadManifest` for
// their own calls (installation code, third-party providers, update
// manifest), each with its own headers and its own reading of the body; a
// single place builds the request, runs it and classifies a network error
// (networkReason). It is not made for downloading a binary (`maj.telecharger`
// writes in streaming, with its own long timeout): outside this scope.
// ErrUnreadableAddress: the address given to Request is not a valid HTTP
// request (never a network error: errors.Is tells it apart without comparing
// text).
var ErrUnreadableAddress = errors.New("unreadable URL")

// `h`: nil for a fresh client on Transport (the usual case); a caller that
// has its own client (`Client.Http`, for example a test transport) passes
// it.
func Request(method, address string, body io.Reader, headers map[string]string, timeout time.Duration, h *http.Client) (status int, raw []byte, err error) {
	status, raw, _, err = RequestHeaders(method, address, body, headers, timeout, h)
	return status, raw, err
}

// RequestHeaders: Request, which also returns the response headers
// (`Retry-After` of a 429). Same point of execution, nothing more: Request
// is its wrapper.
func RequestHeaders(method, address string, body io.Reader, headers map[string]string, timeout time.Duration, h *http.Client) (status int, raw []byte, respHeaders http.Header, err error) {
	req, err := http.NewRequest(method, address, body)
	if err != nil {
		return 0, nil, nil, ErrUnreadableAddress
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	cl := http.Client{Transport: Transport, CheckRedirect: CheckRedirect}
	if h != nil {
		cl = *h
	}
	if cl.CheckRedirect == nil {
		cl.CheckRedirect = CheckRedirect
	}
	cl.Timeout = timeout
	rep, err := cl.Do(req)
	if err != nil {
		return 0, nil, nil, requestError(err)
	}
	defer rep.Body.Close()
	raw, err = io.ReadAll(rep.Body)
	if err != nil {
		return rep.StatusCode, nil, rep.Header, requestError(err)
	}
	return rep.StatusCode, raw, rep.Header, nil
}

// ErrTimeout: sentinel for a network timeout error — same idea as
// ErrUnreadableAddress (before, callers compared the text "TimeoutError" of
// the message). `errors.Is(err, api.ErrTimeout)` spots it, the text of the
// message does not change.
var ErrTimeout = errors.New("network timeout")

// timeoutError: carries the same text as before ("TimeoutError : timed out"),
// recognized by ErrTimeout via Is (errors.Is).
type timeoutError struct{ text string }

func (e *timeoutError) Error() string        { return e.text }
func (e *timeoutError) Is(target error) bool { return target == ErrTimeout }

// requestError: the network error of a failed call, built only once for
// both returns of Request (reading the body included).
func requestError(err error) error {
	text, timeout := networkReason(err)
	if timeout {
		return &timeoutError{text}
	}
	return errors.New(text)
}

// networkReason: the type of the error and its cause, without the URL (which
// could carry a path) or any header. `delai`: a timeout error.
func networkReason(err error) (reason string, timeout bool) {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "TimeoutError : timed out", true
	}
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Err != nil {
		return "URLError : " + oe.Err.Error(), false
	}
	return "URLError : " + err.Error(), false
}
