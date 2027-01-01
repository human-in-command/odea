package domain

import (
	"fmt"
	"strings"
	"time"
)

type PlanDuration time.Duration

func (span PlanDuration) Valid() bool {
	return time.Duration(span) >= time.Minute && time.Duration(span)%time.Minute == 0
}

func (span PlanDuration) String() string {
	var text strings.Builder
	rest := time.Duration(span)
	for _, unit := range []struct {
		size   time.Duration
		suffix string
	}{{24 * time.Hour, "d"}, {time.Hour, "h"}, {time.Minute, "m"}} {
		if whole := rest / unit.size; whole > 0 {
			fmt.Fprintf(&text, "%d%s", whole, unit.suffix)
			rest -= whole * unit.size
		}
	}
	return text.String()
}

func (PlanDuration) WebContractType() string { return "string" }

func (span PlanDuration) MarshalText() ([]byte, error) { return []byte(span.String()), nil }

func (span *PlanDuration) UnmarshalText(raw []byte) error {
	parsed, err := parseFlexibleDuration(string(raw))
	if err != nil || !PlanDuration(parsed).Valid() {
		return fmt.Errorf("%q is not a duration in whole minutes, such as 30m, 2h or 1d", raw)
	}
	*span = PlanDuration(parsed)
	return nil
}
