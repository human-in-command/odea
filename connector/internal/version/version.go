// The version is set at build time: go build -ldflags '-X odea/connector/internal/version.Version=<v>'.
// Without it, 'dev'. `odea version --verifier` (the update's trial run) prints the version alone and returns 0.
package version

import (
	"fmt"
	"runtime"

	"odea/connector/internal/machine"
)

var Version = "dev"

func Target() string { return machine.BuildTarget() }

func Text() string {
	return fmt.Sprintf("odea %s (%s, %s)", Version, Target(), runtime.Version())
}
