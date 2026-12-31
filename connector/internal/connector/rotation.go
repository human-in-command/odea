package connector

// Token rotation runs at the connector's initiative; the server decides when (POST /api/v3/connector/rotation, 7 days by default).
// The new token is written to disk (0600, temp file then rename) before it is adopted; the old token stays valid a few minutes at Odea's, so a stop mid-rotation does not cut the machine off.
// On failure (network, server, disk) the old token is kept and the retry comes earlier (RotationRetourS).

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

var (
	// Starts after the service is ready (startup takes a while); also retries a rotation interrupted by a stop.
	RotationStart = 45 * time.Second
	// The server alone decides the deadline: a 'not yet' request costs nothing.
	RotationBetween = 6 * time.Hour
	RotationReturn  = 10 * time.Minute
)

// Wire prefix of a v2 token: must equal auth.PREFIX on the server.
const tokenPrefix = "agora2-"

func (c *Connector) theToken() string {
	c.tokenMu.RLock()
	defer c.tokenMu.RUnlock()
	return c.token
}

func (c *Connector) Token() string {
	return c.theToken()
}

func (c *Connector) setToken(j string) {
	c.tokenMu.Lock()
	c.token = j
	c.tokenMu.Unlock()
}

func decodeRotationResponse(raw []byte) (bool, string) {
	payload := raw
	if len(payload) == 0 {
		return false, ""
	}
	var resp apiv3.RotationResponse
	if json.Unmarshal(payload, &resp) == nil {
		if !resp.Renewed {
			return false, ""
		}
		if resp.Token != nil {
			return true, *resp.Token
		}
		return true, ""
	}
	var rawResp struct {
		Renewed json.RawMessage `json:"renewed"`
		Token   json.RawMessage `json:"token"`
	}
	if json.Unmarshal(payload, &rawResp) != nil || !rawTruthy(rawResp.Renewed) {
		return false, ""
	}
	if rawIsNull(rawResp.Token) {
		return true, ""
	}
	return true, rawStr(rawResp.Token)
}

// On error the old token stays in place, file and memory: a failed renewal never cuts the machine off.
func (c *Connector) Renew() (bool, error) {
	if c.TokenPath == "" {
		return false, fmt.Errorf("unknown token file path")
	}
	raw, err := c.CallRaw("POST", "/api/v3/connector/rotation", struct{}{}, 0, 0)
	if err != nil {
		return false, err
	}
	renewed, token := decodeRotationResponse(raw)
	if !renewed {
		return false, nil
	}
	fresh := strings.TrimSpace(token)
	if !strings.HasPrefix(fresh, tokenPrefix) {
		return false, fmt.Errorf("rotation response missing valid token")
	}
	if err := machine.WriteAtomic(machine.Expand(c.TokenPath), []byte(fresh+"\n"), 0o600); err != nil {
		return false, fmt.Errorf("writing new token: %w", err)
	}
	c.setToken(fresh)
	return true, nil
}

func (c *Connector) RotationLoop() {
	waiting := RotationStart
	for {
		time.Sleep(waiting)
		done, err := c.Renew()
		switch {
		case err != nil:
			waiting = RotationReturn
			if ok, code := isAgora(err); ok && code != 0 {
				c.Journal(fmt.Sprintf("token rotation: Odea refused (%s); keeping old token, retrying in %s", err, waiting))
			} else if ok {
				c.Journal(fmt.Sprintf("token rotation: Odea unreachable (%s); keeping old token, retrying in %s", err, waiting))
			} else {
				c.Journal(fmt.Sprintf("token rotation: failed (%s); keeping old token, retrying in %s", err, waiting))
			}
		case done:
			waiting = RotationBetween
			c.Journal("token rotation: new token written (0600) and adopted; old token remains valid for a few minutes on Odea")
		default:
			waiting = RotationBetween
		}
	}
}
