//go:build linux

package machine

import (
	"fmt"
	"os"
	"os/exec"
	"time"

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
	scopes, err := scopeSources{ctl: systemctl, readFile: os.ReadFile, now: time.Now}.list()
	if err != nil {
		return nil, apiv3.ScopesStateUnreadable
	}
	return scopes, apiv3.ScopesStateOK
}
