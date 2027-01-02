//go:build linux

package machine

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"odea/shared/apiv3"
)

func ReadLinger() apiv3.LingerState {
	return lingerSources{
		hasUserSystemd: func() bool {
			if NoSystemctl() || !IsDir(fmt.Sprintf("/run/user/%d/systemd", os.Getuid())) {
				return false
			}
			_, err := exec.LookPath("systemctl")
			return err == nil
		},
		uid: strconv.Itoa(os.Getuid()),
		ctl: loginctl,
	}.read()
}

func loginctl(args ...string) (string, error) {
	exe, err := exec.LookPath("loginctl")
	if err != nil {
		return "", err
	}
	cmd, end := CommandWithTimeout(10*time.Second, exe, args...)
	defer end()
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
