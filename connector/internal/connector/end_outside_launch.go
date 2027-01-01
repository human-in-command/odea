package connector

// odea/session.terminate for a session this machine did not spawn —
// contract in Odea's README (spawn and terminate section, termination
// outside spawn): `parameters` = {mode: "outside_launch", via: key|pid,
// tool, session_id, code, session_key, pid, cwd}.

import (
	"math"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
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
func EndFromParameters(p apiv3.TerminateParameters) contract.EndOutsideLaunch {
	f := contract.EndOutsideLaunch{By: p.Via, SessionKey: textOf(p.SessionKey), Cwd: p.CWD, Code: p.Code}
	if p.PID > 0 && p.PID <= math.MaxInt32 {
		f.PID = p.PID
	}
	if p.SessionID != nil {
		f.SessionID = *p.SessionID
	}
	return f
}

func terminated(tool, key string, params apiv3.TerminateParameters) *endedSession {
	ended := &endedSession{tool: tool, key: key}
	if params.SessionID != nil {
		ended.session = *params.SessionID
	}
	return ended
}

// terminateOutsideLaunch: the mode must be declared (`modes` of the
// odea/session.terminate entry, already "oui") and the tool must support
// it; then the tool checks and stops. Done: the delivery of the session is
// dropped.
func (c *Connector) terminateOutsideLaunch(idStr string, p apiv3.TerminateParameters, name string, o contract.Tool, e contract.Yes, via string) (*ActionResult, error) {
	f := EndFromParameters(p)
	if f.By != contract.ModeKey && f.By != contract.ModePID {
		return result("rejected", "unlaunched termination: unknown \"via\" ("+via+")"), nil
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
	res.ended = terminated(name, rendered.Key, p)
	res.Data = outsideLaunchResultData{
		Mode:       ModeOutsideLaunch,
		Via:        f.By,
		SessionKey: rendered.Key,
	}
	return res, nil
}
