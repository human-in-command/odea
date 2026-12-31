package domain

import (
	"strings"

	"odea/shared/apiv3"
)

// Passed to the connector as one command-line argument, so it stays under the smallest ceiling of the supported systems.
// Windows caps a whole command line at 32,767 UTF-16 units.
const LaunchInstructionMax = 16 * 1024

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

func AppendLaunchBrief(sheet, full string) string {
	if len(full) <= LaunchInstructionMax {
		return sheet
	}
	return strings.TrimRight(sheet, "\n") + "\n\n" + apiv3.LaunchBriefHeading + "\n\n" + full + "\n"
}
