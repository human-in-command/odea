package machine

import (
	"strconv"
	"strings"
	"time"
)

// parseWatchdogInterval returns half of WATCHDOG_USEC when configured for pid.
// Returns 0 when unset, invalid, non-positive, or targeted at another PID.
func parseWatchdogInterval(usecRaw, pidRaw string, pid int) time.Duration {
	usecRaw = strings.TrimSpace(usecRaw)
	if usecRaw == "" {
		return 0
	}
	if pidRaw = strings.TrimSpace(pidRaw); pidRaw != "" {
		targetPID, err := strconv.Atoi(pidRaw)
		if err != nil || targetPID <= 0 || targetPID != pid {
			return 0
		}
	}
	usec, err := strconv.ParseInt(usecRaw, 10, 64)
	if err != nil || usec <= 0 {
		return 0
	}
	half := time.Duration(usec) * time.Microsecond / 2
	if half <= 0 {
		return time.Microsecond
	}
	return half
}
