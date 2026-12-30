package apiv3

import (
	"slices"
	"strconv"
	"strings"
)

func VersionNumbers(version string) ([]int, bool) {
	core, _, _ := strings.Cut(strings.TrimPrefix(version, "v"), "-")
	core, _, _ = strings.Cut(core, "+")
	var out []int
	for part := range strings.SplitSeq(core, ".") {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return nil, false
		}
		out = append(out, number)
	}
	return out, true
}

func NewerToolVersion(candidate, current string) bool {
	newer, okNewer := VersionNumbers(candidate)
	older, okOlder := VersionNumbers(current)
	return okNewer && okOlder && slices.Compare(newer, older) > 0
}
