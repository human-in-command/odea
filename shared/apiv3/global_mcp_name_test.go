package apiv3

import (
	"strings"
	"testing"
)

func TestValidateGlobalMCPName(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		problem GlobalMCPNameProblem
	}{
		{"plain", "host-notify", "host-notify", GlobalMCPNameValid},
		{"trimmed", "  host-notify \t", "host-notify", GlobalMCPNameValid},
		{"empty", "", "", GlobalMCPNameEmptyOrTooLong},
		{"blank", " \t ", "", GlobalMCPNameEmptyOrTooLong},
		{"at the limit", strings.Repeat("n", MaxGlobalMCPNameLen), strings.Repeat("n", MaxGlobalMCPNameLen), GlobalMCPNameValid},
		{"over the limit", strings.Repeat("n", MaxGlobalMCPNameLen+1), strings.Repeat("n", MaxGlobalMCPNameLen+1), GlobalMCPNameEmptyOrTooLong},
		{"accents count as characters", strings.Repeat("é", MaxGlobalMCPNameLen), strings.Repeat("é", MaxGlobalMCPNameLen), GlobalMCPNameValid},
		{"accents over the limit", strings.Repeat("é", MaxGlobalMCPNameLen+1), strings.Repeat("é", MaxGlobalMCPNameLen+1), GlobalMCPNameEmptyOrTooLong},
		{"url", "https://example.test/mcp", "https://example.test/mcp", GlobalMCPNameURL},
		{"url inside", "x://y", "x://y", GlobalMCPNameURL},
		{"newline", "bad\nname", "bad\nname", GlobalMCPNameControlCharacter},
		{"tab inside", "bad\tname", "bad\tname", GlobalMCPNameControlCharacter},
		{"delete", "bad\x7fname", "bad\x7fname", GlobalMCPNameControlCharacter},
		{"length wins over url", strings.Repeat("n", MaxGlobalMCPNameLen) + "://", strings.Repeat("n", MaxGlobalMCPNameLen) + "://", GlobalMCPNameEmptyOrTooLong},
		{"url wins over control", "a://\nb", "a://\nb", GlobalMCPNameURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, problem := ValidateGlobalMCPName(tt.raw)
			if got != tt.want || problem != tt.problem {
				t.Fatalf("ValidateGlobalMCPName(%q) = (%q, %q), want (%q, %q)", tt.raw, got, problem, tt.want, tt.problem)
			}
		})
	}
}
