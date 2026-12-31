package connector

import "fmt"

// The decision code lets the interface write its own sentence (#971); the detail names the tool, the gesture and who can do it, for a reader with only the text.
func rejectedByOwner(tool string) *ActionResult {
	return &ActionResult{
		Status:     "rejected",
		Detail:     fmt.Sprintf("tool %s excluded by its owner on this machine: only the owner can include it again in Odea's Machines view (Use)", tool),
		ReasonCode: IsExcluded,
	}
}
