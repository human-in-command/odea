// The machine's token never appears in an error, a log or a returned value. Only the connector calls this package.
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

	"odea/shared/apiv3"
)

const DefaultAgent = "odea-connector/1"

// Paths the server exempts from its NUL check: one batch reports every session's state, and a NUL in one session must not lose all of it.
const connectorPrefix = "/api/v3/connector/"

// Carries no secret. The cause is kept, so that errors.Is(err, ErrTimeout) sees through Unreachable.
type Unreachable struct {
	Reason string
	cause  error
}

func (e *Unreachable) Error() string { return e.Reason }
func (e *Unreachable) Unwrap() error { return e.cause }

func unreachable(err error) *Unreachable { return &Unreachable{Reason: err.Error(), cause: err} }

type Refusal struct {
	Code      int
	Body      map[string]any // free JSON by nature: an error body can carry any shape; the typed view is Envelope
	ErrorName string
	Envelope  *apiv3.ErrorResponse
	Raw       json.RawMessage
}

func NewRefusal(code int, body map[string]any) *Refusal {
	if body == nil {
		body = map[string]any{}
	}
	return &Refusal{
		Code:      code,
		Body:      body,
		ErrorName: refusalErrorName(code, body["error"]),
		Raw:       json.RawMessage("{}"),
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

func DecodeRefusal(code int, raw []byte) *Refusal {
	text := strings.ToValidUTF8(string(raw), "\uFFFD")
	var body map[string]any
	if json.Unmarshal([]byte(text), &body) != nil {
		body = nil
	}
	r := NewRefusal(code, body)
	trimmed := bytes.TrimSpace([]byte(text))
	if len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed) {
		r.Raw = json.RawMessage(trimmed)
	}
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

type Client struct {
	URL           string
	Token         string
	Agent         string
	Timeout       time.Duration
	Http          *http.Client
	Alias         string
	SessionSecret apiv3.SessionSecret
}

func New(agoraURL, token string) *Client {
	return &Client{URL: agoraURL, Token: token, Agent: DefaultAgent, Timeout: 15 * time.Second,
		Http: &http.Client{Transport: Transport, CheckRedirect: CheckRedirect}}
}

// Go's default transport reused a dead HTTP/2 connection after a network change: calls timed out for 19 h.
// A connection silent for SendPingTimeout gets a PING; no answer within PingTimeout closes it.
// A write blocked for 15 s also closes the connection (WriteByteTimeout).
var Transport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.HTTP2 = &http.HTTP2Config{SendPingTimeout: 15 * time.Second, PingTimeout: 10 * time.Second,
		WriteByteTimeout: 15 * time.Second}
	return t
}()

// Security: same host only, never from https to http; the default limit of 10 redirects applies.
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

type ConditionalResponse struct {
	NotModified bool
	ETag        string
	Raw         []byte
}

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
	return received(status, raw)
}

func received(status int, raw []byte) (json.RawMessage, error) {
	if status >= 400 {
		return nil, DecodeRefusal(status, raw)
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

// Not for binary downloads: those stream with their own long timeout.
// ErrUnreadableAddress is never a network error: errors.Is tells them apart without comparing text.
var ErrUnreadableAddress = errors.New("unreadable URL")

func Request(method, address string, body io.Reader, headers map[string]string, timeout time.Duration, h *http.Client) (status int, raw []byte, err error) {
	status, raw, _, err = RequestHeaders(method, address, body, headers, timeout, h)
	return status, raw, err
}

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

var ErrTimeout = errors.New("network timeout")

// Keeps the text earlier versions printed ("TimeoutError : timed out"); errors.Is still recognizes it as ErrTimeout.
type timeoutError struct{ text string }

func (e *timeoutError) Error() string        { return e.text }
func (e *timeoutError) Is(target error) bool { return target == ErrTimeout }

// requestError: the network error of a failed call, without the URL or headers.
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
