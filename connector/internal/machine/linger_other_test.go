//go:build !linux

package machine

import (
	"testing"

	"odea/shared/apiv3"
)

func TestReadLingerNonLinux(t *testing.T) {
	if got := ReadLinger(); got != apiv3.LingerNotApplicable {
		t.Fatalf("ReadLinger() = %q, want %q", got, apiv3.LingerNotApplicable)
	}
}
