package machine

import (
	"strings"

	"odea/shared/apiv3"
)

type lingerSources struct {
	hasUserSystemd func() bool
	uid            string
	ctl            func(args ...string) (string, error)
}

func (s lingerSources) read() apiv3.LingerState {
	if s.hasUserSystemd == nil || !s.hasUserSystemd() {
		return apiv3.LingerNotApplicable
	}
	if s.ctl == nil || s.uid == "" {
		return ""
	}
	out, err := s.ctl("show-user", s.uid, "-p", "Linger")
	if err != nil {
		return ""
	}
	return parseLingerOutput(out)
}

func parseLingerOutput(out string) apiv3.LingerState {
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || key != "Linger" {
			continue
		}
		switch value {
		case "yes":
			return apiv3.LingerActive
		case "no":
			return apiv3.LingerInactive
		default:
			return ""
		}
	}
	return ""
}
