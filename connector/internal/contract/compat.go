package contract

import (
	"regexp"
	"strings"

	"odea/shared/toolcompat"
)

type TestedRange interface {
	TestedRange() toolcompat.VersionRange
}

type TestedRangePayload struct {
	Min string `json:"min,omitempty"`
	Max string `json:"max,omitempty"`
}

type Compatibility struct {
	Status      toolcompat.Status  `json:"status"`
	TestedRange TestedRangePayload `json:"tested_range"`
	Major       string             `json:"major,omitempty"`
	NewMajor    bool               `json:"new_major,omitempty"`
}

func (c Compatibility) View() *Compatibility {
	if c.Status == "" {
		return nil
	}
	return &c
}

var calVerRe = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)\.([0-9]+)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// Calendar versions of a tool with zero-padded parts (e.g. 2026.05.20-2b5dd59) are rewritten as SemVer 2.0.0 so toolcompat can evaluate them.
func NormalizeVersionForCompat(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if _, err := toolcompat.ParseVersion(s); err == nil {
		return s
	}
	m := calVerRe.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	major := stripLeadingZeros(m[1])
	minor := stripLeadingZeros(m[2])
	patch := stripLeadingZeros(m[3])
	return major + "." + minor + "." + patch + m[4] + m[5]
}

func stripLeadingZeros(digits string) string {
	trimmed := strings.TrimLeft(digits, "0")
	if trimmed == "" {
		return "0"
	}
	return trimmed
}

func EvaluateCompatibility(tool Tool, version string) Compatibility {
	tr, ok := tool.(TestedRange)
	if !ok {
		return Compatibility{}
	}
	r := tr.TestedRange()
	normalized := NormalizeVersionForCompat(version)
	status := toolcompat.Evaluate(normalized, r)
	return Compatibility{
		Status: status,
		TestedRange: TestedRangePayload{
			Min: r.Min,
			Max: r.Max,
		},
		Major:    toolcompat.Major(tool.Name(), normalized),
		NewMajor: toolcompat.NewMajor(tool.Name(), normalized),
	}
}
