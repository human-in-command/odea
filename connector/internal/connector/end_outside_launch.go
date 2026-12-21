package connector

// odea/session.terminate for a session this machine did not spawn —
// contract in Odea's README (spawn and terminate section, termination
// outside spawn): `parameters` = {mode: "outside_launch", via: key|pid,
// tool, session_id, code, session_key, pid, cwd}.

import (
	"math"

	"odea/connector/internal/contract"
)

// ModeOutsideLaunch: the mode of a termination outside spawn, as written in
// the report (an opaque field of the result, unlike `parameters.mode`).
const ModeOutsideLaunch = "outside_launch"

type outsideLaunchResultData struct {
	Mode       string `json:"mode"`
	Via        string `json:"via"`
	SessionKey string `json:"session_key,omitempty"`
}

// EndFromParameters: the action's parameters, typed (zero: absent, null or
// malformed).
func EndFromParameters(p ActionParameters) contract.EndOutsideLaunch {
	f := contract.EndOutsideLaunch{}
	f.By, _ = rawString(p.Via)
	f.SessionKey, _ = rawString(p.SessionKey)
	f.Cwd, _ = rawString(p.Cwd)
	f.Code, _ = rawString(p.Code)
	if n, ok := rawInt(p.PID); ok && n > 0 && n <= math.MaxInt32 {
		f.PID = n
	}
	if n, ok := rawInt64(p.SessionID); ok {
		f.SessionID = n
	}
	return f
}

// terminateOutsideLaunch: the mode must be declared (`modes` of the
// odea/session.terminate entry, already "oui") and the tool must support
// it; then the tool checks and stops. Done: the delivery of the session is
// dropped.
func (c *Connector) terminateOutsideLaunch(idStr string, p ActionParameters, name string, o contract.Tool, e contract.Yes) (*ActionResult, error) {
	f := EndFromParameters(p)
	if f.By != contract.ModeKey && f.By != contract.ModePID {
		return result("rejected", "unlaunched termination: unknown \"via\" ("+rawStr(p.Via)+")"), nil
	}
	t, ok := o.(contract.TerminatesOutsideLaunch)
	if !ok || !e.HasMode(f.By) {
		return result("rejected", "this machine cannot locate a session not spawned via "+f.By+
			" (sub-capability not declared for "+name+")"), nil
	}
	// the last usage reading of the session goes to Odea before the process
	// is stopped (#675), like the terminate of a spawned session.
	if key, sid, ok := flushTarget(p); ok {
		c.FlushSessionUsage(name, key, sid)
	}
	rendered, err := t.TerminateOutsideLaunch(f)
	if err != nil {
		if res, ok := errorStatus(err); ok {
			return res, nil
		}
		if contract.IsNotSupported(err) {
			return result("rejected", err.Error()), nil
		}
		return nil, err
	}
	if c.AfterTerminate != nil && rendered.Key != "" {
		c.AfterTerminate(name, rendered.Key, "fin rendue par l'action "+idStr)
	}
	res := result("done", rendered.Detail)
	res.Data = outsideLaunchResultData{
		Mode:       ModeOutsideLaunch,
		Via:        f.By,
		SessionKey: rendered.Key,
	}
	return res, nil
}
