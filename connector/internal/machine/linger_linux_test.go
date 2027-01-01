//go:build linux

package machine

import (
	"testing"

	"odea/shared/apiv3"
)

func TestReadLingerWithoutSystemctl(t *testing.T) {
	t.Setenv("ODEA_NO_SYSTEMCTL", "1")
	if got := ReadLinger(); got != apiv3.LingerNotApplicable {
		t.Fatalf("ReadLinger() = %q, want %q", got, apiv3.LingerNotApplicable)
	}
}
