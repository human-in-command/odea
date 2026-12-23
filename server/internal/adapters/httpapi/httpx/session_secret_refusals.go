package httpx

import (
	"fmt"
	"slices"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// sessionSecretRefusalCodes are the refusals of a call made as a protected
// session, in the order the exposition lists them.
var sessionSecretRefusalCodes = func() []apiv3.RefusalCode {
	var codes []apiv3.RefusalCode
	for _, v := range domain.AllSessionPresentationVerdicts() {
		if code := v.RefusalCode(); code != "" {
			codes = append(codes, code)
		}
	}
	return codes
}()

func isSessionSecretRefusal(code apiv3.RefusalCode) bool {
	return slices.Contains(sessionSecretRefusalCodes, code)
}

// CountSessionSecretRefusal counts a refusal of a call made as a protected
// session. Any other refusal code is ignored.
func (m *Metrics) CountSessionSecretRefusal(refusalCode string) {
	code := apiv3.RefusalCode(refusalCode)
	if m == nil || !isSessionSecretRefusal(code) {
		return
	}
	m.mu.Lock()
	m.secretRefusals[code]++
	m.mu.Unlock()
}

// writeSessionSecretRefusals renders one series per code, even before the first
// refusal. The caller holds m.mu.
func writeSessionSecretRefusals(b *strings.Builder, refusals map[apiv3.RefusalCode]uint64) {
	b.WriteString("# HELP odea_session_secret_refusals_total Total number of calls refused because a protected session's secret was missing or wrong.\n")
	b.WriteString("# TYPE odea_session_secret_refusals_total counter\n")
	for _, code := range sessionSecretRefusalCodes {
		fmt.Fprintf(b, "odea_session_secret_refusals_total{code=%q} %d\n", string(code), refusals[code])
	}
}
