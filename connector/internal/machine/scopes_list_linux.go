//go:build linux

package machine

import (
	"fmt"
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"

	"odea/shared/apiv3"
)

// ListScopes: the running scopes of the product on this machine.
func ListScopes() ([]ScopeFacts, apiv3.ScopesState) {
	if NoSystemctl() || !IsDir(fmt.Sprintf("/run/user/%d/systemd", os.Getuid())) {
		return nil, apiv3.ScopesStateNotApplicable
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return nil, apiv3.ScopesStateNotApplicable
	}
	scopes, err := scopeSources{ctl: systemctl, readFile: os.ReadFile, now: time.Now, monotonic: monotonicClock}.list()
	if err != nil {
		return nil, apiv3.ScopesStateUnreadable
	}
	return scopes, apiv3.ScopesStateOK
}

func monotonicClock() (time.Duration, error) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts); err != nil {
		return 0, err
	}
	return time.Duration(ts.Nano()), nil
}
