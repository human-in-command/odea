package domain

import (
	"strings"

	"odea/shared/apiv3"
)

// LaunchInstructionMax is the largest launch instruction sent to a connector,
// which passes it as one command-line argument. It stays under the smallest
// ceiling of the supported systems (Windows caps a whole command line at 32,767
// UTF-16 units).
const LaunchInstructionMax = 16 * 1024

// LaunchCommandInstruction returns what the command line carries: the brief
// itself, or, when it is too long, a short prompt fetching it through the API
// (the welcome sheet serves it, see AppendLaunchBrief).
func LaunchCommandInstruction(full string) string {
	if len(full) <= LaunchInstructionMax {
		return full
	}
	head, _, _ := strings.Cut(full, "\n")
	if len(head) > 1024 {
		head = "Odea launch."
	}
	return head + "\n\n" + apiv3.LaunchCommandFallbackNotice
}

// AppendLaunchBrief adds to a full welcome sheet the launch brief that the
// command line could not carry; a brief that fitted is not repeated.
func AppendLaunchBrief(sheet, full string) string {
	if len(full) <= LaunchInstructionMax {
		return sheet
	}
	return strings.TrimRight(sheet, "\n") + "\n\n" + apiv3.LaunchBriefHeading + "\n\n" + full + "\n"
}
