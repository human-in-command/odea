package toolupdate

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/serverenv"
)

const (
	updateTimeout = 5 * time.Minute
	maxTail       = 200
)

type Run func(name string, args ...string) error

func Execute(name string, args ...string) error {
	cmd, end := machine.CommandWithTimeout(updateTimeout, name, args...)
	defer end()
	cmd.Env = append(serverenv.StripSecrets(os.Environ()), "PATH="+filepath.Dir(name)+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	tail := strings.Join(strings.Fields(string(out)), " ")
	if len(tail) > maxTail {
		tail = strings.ToValidUTF8(tail[len(tail)-maxTail:], "")
	}
	return contract.NewFailure("update failed (%v): %s", err, tail)
}

func (i Install) NPMInstall(run Run, spec string) error {
	return run(i.NPM, "install", "-g", "--prefix", i.Prefix, spec)
}
