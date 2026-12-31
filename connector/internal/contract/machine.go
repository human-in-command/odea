package contract

import "net"

// Arch is the kernel's (x86_64); empty fields are omitted on the wire.
type System struct {
	OS      string
	Arch    string
	Version string
	Kernel  string
	WSL     *bool
}

type Rules struct {
	Roots        []string
	DefaultRoots bool
	Depth        int
	Exclusions   []string
	Hidden       bool
	Sessions     bool
	EveryS       float64
	Candidates   []string
	ToConfirm    []string
	Excluded     []string
}

type Lock interface{ Release() error }

type Service interface {
	Path() string
	Text(binary string) (string, error)
	Install(binary, backups string, relaunch bool) (row string, err error)
	Remove(backups string) (row string, err error)
	Start() error
	Restart() error
	State() string // one line (never an error: it is in the text)
}

type Pointer interface {
	Location() string
	Install(target string) (row string, err error)
	Verify(target string) (reason string)
	Remove(target string) (row string, err error)
}

// ProcessAlive never takes pid 0 (kill 0 would reach the whole process group). A missing primitive returns ErrNotSupported.
type Machine interface {
	Name() string
	System() System
	ProcessAlive(pid int, start string) (bool, error)
	Parent(pid int) (int, error)
	ProcessStart(pid int) (string, error)
	CommandLine(pid int) ([]string, error)
	Lock(path string) (Lock, error)
	ListenLocal(path string) (net.Listener, error)
	Peer(c net.Conn) (pid, uid int, err error)
	Service() Service
	PointerPath() Pointer
	LogHint() string

	// Ask a capability instead of comparing the system name (never if Name() == ...): each one says what the machine can do or how to query it.

	ACLProtection() bool
	// On Linux, read from DISPLAY/WAYLAND_DISPLAY: no other way without a subprocess. Elsewhere a graphical session is assumed.
	GraphicalDisplay() bool
	// False on Windows: a Git Bash HOME is not %USERPROFILE%, so os.UserHomeDir() serves as the fallback.
	ReliableHomeVariable() bool
	// The Python exception name (type(e).__name__) for a native error code: Win32/Winsock on Windows. Empty when the POSIX errno is enough.
	SystemErrorName(code uintptr) string
	// Proven per machine for a tool that depends on it (ZCode: tried on Linux, then Windows). Not the primitive itself: a usage restriction, not a technical absence.
	DetachedLaunchProven() bool
}

// ToApprove is declared to Odea only if WithToApprove: an approval judge was given to Browse.
type DirEntry struct {
	Name          string
	Path          string
	Repository    bool
	ToApprove     bool
	WithToApprove bool
}

// Path ” is the roots (no current folder). ToApprove is declared to Odea only if WithToApprove and there is a current folder.
type Tree struct {
	Path          string
	Parent        string
	Entries       []DirEntry
	Truncate      bool
	Repository    bool
	ToApprove     bool
	WithToApprove bool
}

type Browses interface {
	Browse(path string, rules *Rules, approved func(string) bool) (*Tree, error)
	BrowseCondition(rules *Rules) string
}
