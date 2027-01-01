package machine

// Declared without a build tag: Pair, Row and the bounds are used outside `machine` on all three systems.

const (
	DiscoveryS    = 60.0 // a scan costs about 25 ms of CPU; the minimum period is 60 s.
	MinDiscoveryS = 60.0
	Depth         = 4
	MaxDepth      = 8
	MaxVisits     = 20000
	MaxEntries    = 500
)

var Exclusions = []string{"node_modules", "__pycache__", "venv", "site-packages", "snap", "target",
	"dist", "build", "vendor", "Trash", "lost+found"}

type Pair struct{ Name, Path string }

type Row struct {
	Name      string
	Path      string
	Source    string
	ToApprove bool
}
