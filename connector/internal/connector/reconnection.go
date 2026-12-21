// "Reconnect" from the "For You" card. During an outage of a tool that can
// redo its login (contract.Reconnection), or during a login in progress, the
// connector waits for Odea (`GET /api/v3/connector/reconnect`, long wait):
//
//   - `request`: it runs the tool's login and returns the link (`POST /api/v3/connector/reconnect/{id}` `{step: link, url, awaiting_code}`);
//   - `code`: it writes into the login the code pasted by the human;
//   - the outcome of the login: `{step: done|failed, message}`;
//   - a flow finished on the Odea side (cancelled, expired) or gone: it abandons the login in progress.
//
// The code only goes through memory: never to the log, never to disk.
// Outside an outage and without a login in progress, nothing is asked of
// Odea. An older Odea (404, 405): a new try every ConnectionsAgeS.
package connector

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// ReconnectionWaitS: the long wait (a variable: trials).
var ReconnectionWaitS = 25

type loginRunning struct {
	id    string
	tool  string
	login contract.Login
}

type reconnectStepBody struct {
	Step         string  `json:"step"`
	URL          string  `json:"url,omitempty"`
	AwaitingCode *bool   `json:"awaiting_code,omitempty"`
	UserCode     string  `json:"user_code,omitempty"`
	Message      *string `json:"message,omitempty"`
}

func (c *Connector) reconnectableTool(name string) contract.Reconnection {
	for _, o := range c.Tools {
		if o.Name() != name {
			continue
		}
		if r, ok := o.(contract.Reconnection); ok {
			return r
		}
	}
	return nil
}

// reportReconnection: a step reported to Odea; a 4xx error says the flow is
// no longer current (cancelled, expired, Odea restarted).
func (c *Connector) reportReconnection(id string, body reconnectStepBody) error {
	raw, _, err := c.CallRaw("POST", "/api/v3/connector/reconnect/"+url.PathEscape(id), body, 30*time.Second, 0)
	if err != nil {
		return err
	}
	_, _ = decodeReconnectStepResponse(raw)
	return nil
}

func decodeReconnectFlowResponse(raw []byte, rep any) (apiv3.ReconnectStream, bool) {
	payload := marshalRawFallback(raw, rep)
	if len(payload) == 0 {
		return apiv3.ReconnectStream{}, false
	}
	var resp apiv3.ReconnectFlowResponse
	if json.Unmarshal(payload, &resp) == nil {
		if resp.Flow == nil {
			return apiv3.ReconnectStream{}, false
		}
		if resp.Flow.ID != "" && resp.Flow.Step != "" {
			return *resp.Flow, true
		}
	}
	var rawResp struct {
		Flow *struct {
			ID   json.RawMessage `json:"id"`
			Step json.RawMessage `json:"step"`
			Tool json.RawMessage `json:"tool"`
			Code json.RawMessage `json:"code"`
		} `json:"flow"`
	}
	if json.Unmarshal(payload, &rawResp) != nil || rawResp.Flow == nil {
		return apiv3.ReconnectStream{}, false
	}
	out := apiv3.ReconnectStream{
		ID:   rawStr(rawResp.Flow.ID),
		Step: apiv3.ReconnectStep(rawStr(rawResp.Flow.Step)),
		Tool: rawStr(rawResp.Flow.Tool),
	}
	if !rawIsNull(rawResp.Flow.Code) {
		s := rawStr(rawResp.Flow.Code)
		out.Code = &s
	}
	return out, true
}

func decodeReconnectStepResponse(raw []byte) (apiv3.ReconnectStepResponse, bool) {
	if len(raw) == 0 {
		return apiv3.ReconnectStepResponse{}, false
	}
	var resp apiv3.ReconnectStepResponse
	if json.Unmarshal(raw, &resp) != nil || resp.Flow.ID == "" {
		return apiv3.ReconnectStepResponse{}, false
	}
	return resp, true
}

func finalRefusal(err error) bool {
	var r *api.Refusal
	return errors.As(err, &r) && r.Code >= 400 && r.Code < 500
}

// ReconnectionLoop: see the header.
func (c *Connector) ReconnectionLoop() {
	var en *loginRunning
	var agedAt time.Time
	known := ""
	pause := time.Second
	abandon := func(why string) {
		if en != nil {
			en.login.Abandon()
			c.Journal("reconnect " + en.tool + ": login abandoned (" + why + ")")
			en = nil
		}
	}
	for {
		if en == nil && !c.reconnectableOutage.Load() {
			known = ""
			time.Sleep(ConnectionsS)
			continue
		}
		if !agedAt.IsZero() && time.Since(agedAt) < ConnectionsAgeS {
			time.Sleep(ConnectionsS)
			continue
		}
		path := "/api/v3/connector/reconnect?wait=" + itoa(ReconnectionWaitS)
		if known != "" {
			path += "&known=" + url.QueryEscape(known)
		}
		raw, r, err := c.CallRaw("GET", path, nil, time.Duration(ReconnectionWaitS+15)*time.Second, 0)
		if err != nil {
			if missingRoute(err) {
				if agedAt.IsZero() {
					c.Journal("reconnect: Odea does not yet support GET /api/v3/connector/reconnect; retrying in " +
						ConnectionsAgeS.String())
				}
				agedAt = time.Now()
				continue
			}
			time.Sleep(pause)
			pause = min(pause*2, 60*time.Second)
			continue
		}
		pause, agedAt = time.Second, time.Time{}
		f, ok := decodeReconnectFlowResponse(raw, r)
		if !ok {
			abandon("no longer reconnecting on Odea")
			known = ""
			continue
		}
		id, step, tool := f.ID, f.Step, f.Tool
		known = id + ":" + string(step)
		if en != nil && en.id != id {
			abandon("replaced by another reconnection")
		}
		switch step {
		case apiv3.ReconnectStepRequest:
			if en == nil {
				en = c.startReconnection(id, tool)
			}
		case apiv3.ReconnectStepCode:
			code := ""
			if f.Code != nil {
				code = *f.Code
			}
			if en == nil {
				// The login of this flow is no longer there (connector
				// restarted).
				msg := "login is no longer running on this machine: restart reconnection"
				_ = c.reportReconnection(id, reconnectStepBody{Step: string(apiv3.ReconnectStepFailed), Message: &msg})
				continue
			}
			if err := en.login.Paste(code); err != nil {
				msg := "failed to send code to login (" + err.Error() + ")"
				_ = c.reportReconnection(id, reconnectStepBody{Step: string(apiv3.ReconnectStepFailed), Message: &msg})
				abandon("code not sent")
			}
		case apiv3.ReconnectStepLink, apiv3.ReconnectStepVerification:
			if en == nil {
				msg := "login is no longer running on this machine: restart reconnection"
				_ = c.reportReconnection(id, reconnectStepBody{Step: string(apiv3.ReconnectStepFailed), Message: &msg})
			}
		case apiv3.ReconnectStepDone, apiv3.ReconnectStepFailed:
			// The outcome is reported (by us): the login is over.
			if en != nil && en.id == id {
				en.login.Abandon() // no effect on a finished login
				en = nil
			}
		default: // expired, cancelled
			if en != nil && en.id == id {
				abandon("reconnect " + string(step))
			}
		}
	}
}

// startReconnection: the tool's login, its link returned to Odea, and the
// follow-up of its outcome. Nil if nothing is in progress afterwards
// (failure, refusal).
func (c *Connector) startReconnection(id, tool string) *loginRunning {
	rc := c.reconnectableTool(tool)
	if rc == nil {
		msg := "connector does not know how to reconnect this tool"
		_ = c.reportReconnection(id, reconnectStepBody{Step: string(apiv3.ReconnectStepFailed), Message: &msg})
		return nil
	}
	c.Journal("reconnect " + tool + ": login started at owner's request")
	login, err := rc.Reconnect()
	if err != nil {
		c.Journal("reconnect " + tool + ": " + err.Error())
		msg := err.Error()
		_ = c.reportReconnection(id, reconnectStepBody{Step: string(apiv3.ReconnectStepFailed), Message: &msg})
		return nil
	}
	body := reconnectStepBody{
		Step:         string(apiv3.ReconnectStepLink),
		URL:          login.Link(),
		AwaitingCode: ptrBool(login.AwaitsCode()),
		UserCode:     login.UserCode(),
	}
	if err := c.reportReconnection(id, body); err != nil {
		login.Abandon()
		c.Journal("reconnect " + tool + ": link not reported, login abandoned")
		return nil
	}
	go func() {
		outcome := <-login.Finish()
		step := apiv3.ReconnectStepFailed
		if outcome.Connected {
			step = apiv3.ReconnectStepDone
			c.Journal("reconnect " + tool + ": reconnected")
		} else {
			c.Journal("reconnect " + tool + ": " + outcome.Message)
		}
		// A flow cancelled or expired in the meantime: the refusal is
		// expected.
		msg := outcome.Message
		stepBody := reconnectStepBody{Step: string(step), Message: &msg}
		if err := c.reportReconnection(id, stepBody); err != nil && !finalRefusal(err) {
			time.Sleep(2 * time.Second)
			_ = c.reportReconnection(id, stepBody)
		}
	}()
	return &loginRunning{id: id, tool: tool, login: login}
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
