package delivery

// The welcome sheet path lives in one place; ZCode, which does not import this package, gets it through contract.WelcomeContext.

import (
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

var _ contract.WelcomeContext = (*Welcome)(nil)

func TestWelcomeSheetPathFromContext(t *testing.T) {
	var a contract.WelcomeContext = &Welcome{}
	if c := a.WelcomeSheetPath(80, "startup"); c != WelcomeSheetPath(80, "startup") ||
		!strings.Contains(c, "access=command") || strings.Contains(c, "short=true") {
		t.Errorf("démarrage : %q", c)
	}
	if c := a.WelcomeSheetPath(80, "resume"); !strings.Contains(c, "access=command&short=true") {
		t.Errorf("reprise : %q", c)
	}
}
