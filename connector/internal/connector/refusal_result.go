package connector

import "odea/connector/internal/contract"

// refusalResult: the result of an action a tool refused. A refusal that carries
// a code lets the interface write its own sentence from it (reason_code).
func refusalResult(r *contract.Refusal) *ActionResult {
	res := result("rejected", r.Reason)
	if r.Code != "" {
		res.ReasonCode = string(r.Code)
	}
	return res
}
