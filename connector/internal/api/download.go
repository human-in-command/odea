package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// The name from Content-Disposition is never a path: callers must clean it before using it.
type File struct {
	Bytes []byte
	Type  string
	Name  string
}

var ErrTooLarge = errors.New("attachment exceeds connector size limit")

// Request reads the whole body without a cap: a file goes through here, so the size is capped at max.
func (c *Client) Download(path, session string, max int64) (*File, error) {
	req, err := http.NewRequest("GET", strings.TrimRight(c.URL, "/")+path, nil)
	if err != nil {
		return nil, &Unreachable{Reason: "unreadable Odea URL"}
	}
	req.Header.Set("X-Odea-Token", c.Token)
	if session != "" {
		req.Header.Set("X-Odea-Session", session)
		if c.SessionSecret != "" {
			req.Header.Set(apiv3.SessionSecretHeader, c.SessionSecret.Reveal())
		}
	}
	if c.Alias != "" {
		req.Header.Set("X-Odea-Alias", c.Alias)
	}
	agent := c.Agent
	if agent == "" {
		agent = DefaultAgent
	}
	req.Header.Set("User-Agent", agent)
	cl := http.Client{Transport: Transport, CheckRedirect: CheckRedirect}
	if c.Http != nil {
		cl = *c.Http
	}
	if cl.CheckRedirect == nil {
		cl.CheckRedirect = CheckRedirect
	}
	cl.Timeout = c.Timeout
	if cl.Timeout == 0 {
		cl.Timeout = 60 * time.Second
	}
	rep, err := cl.Do(req)
	if err != nil {
		return nil, unreachable(requestError(err))
	}
	defer rep.Body.Close()
	if rep.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(rep.Body, 64*1024))
		return nil, DecodeRefusal(rep.StatusCode, raw)
	}
	bytesRead, err := io.ReadAll(io.LimitReader(rep.Body, max+1))
	if err != nil {
		return nil, unreachable(requestError(err))
	}
	if int64(len(bytesRead)) > max {
		return nil, fmt.Errorf("%w (%d bytes max)", ErrTooLarge, max)
	}
	typ, _, _ := mime.ParseMediaType(rep.Header.Get("Content-Type"))
	name := ""
	if _, p, err := mime.ParseMediaType(rep.Header.Get("Content-Disposition")); err == nil {
		name = p["filename"]
	}
	return &File{Bytes: bytesRead, Type: typ, Name: name}, nil
}

// The length is announced: Odea refuses a file that is too big before reading it.
func (c *Client) Deposit(path, session string, bytesRead []byte, typ string) (json.RawMessage, error) {
	headers := map[string]string{"X-Odea-Token": c.Token, "Content-Type": typ}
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
		timeout = 60 * time.Second
	}
	status, raw, err := Request("POST", strings.TrimRight(c.URL, "/")+path, bytes.NewReader(bytesRead), headers, timeout, c.Http)
	if err != nil {
		if errors.Is(err, ErrUnreadableAddress) {
			return nil, &Unreachable{Reason: "unreadable Odea URL"}
		}
		return nil, unreachable(err)
	}
	return received(status, raw)
}
