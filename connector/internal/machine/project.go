package machine

// Pure: git, symlink resolution and the approval judge are injected.

import (
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"odea/connector/internal/contract"
)

type ProjectKind string

const (
	ProjectGit    ProjectKind = "git"
	ProjectFolder ProjectKind = "folder"
)

type Project struct {
	Root string
	Work string
	Kind ProjectKind
}

type ProjectRules struct {
	Home     string
	Goos     string
	GitRoot  func(folder string) string
	WorkRoot func(folder string) string
	Real     func(path string) string
	Approved func(path string) bool
	Roots    func() []string
}

// Does not check approval (CheckProject does): it refuses a folder where no project can exist, such as the home directory, a disk root,
// or a folder that holds a confirmed root.
func ResolveProject(folder string, r ProjectRules) (Project, error) {
	if folder == "" || !filepath.IsAbs(folder) {
		return Project{}, contract.NewRefusal("folder not found on this machine: %q", folder)
	}
	real := r.real(folder)
	p := Project{Kind: ProjectGit}
	if p.Root = enclosingProject(r.callGit(r.GitRoot, real)); p.Root != "" {
		if p.Work = r.callGit(r.WorkRoot, real); p.Work == "" {
			p.Work = p.Root
		}
	} else {
		p.Kind, p.Root = ProjectFolder, r.approvedAbove(real)
		p.Work = p.Root
	}
	for _, x := range []string{p.Root, p.Work} {
		if r.samePath(x, r.Home) || filepath.Dir(filepath.Clean(x)) == filepath.Clean(x) {
			return Project{}, contract.NewRefusal("never launch an agent on %s: the home directory or a disk root "+
				"would include the entire profile", x)
		}
	}
	if p.Kind == ProjectFolder {
		if RootConflict(r.Goos, p.Root, r.confirmedRoots()) {
			return Project{}, contract.NewRefusal("%s is a folder Odea scans for projects (or holds one): "+
				"approve a project folder inside it, not the root", p.Root)
		}
	}
	return p, nil
}

// A trusted root may grant approval to new git repositories, but never to a plain folder, which needs its own explicit tick.
func CheckProject(p Project, approved func(string) bool) error {
	if approved == nil || !approved(p.Root) {
		return contract.NewProjectNotApprovedRefusal(contract.RefusalRepositoryNotApproved + " — " + p.Root)
	}
	return nil
}

func (r ProjectRules) real(p string) string {
	if r.Real == nil {
		return filepath.Clean(p)
	}
	return r.Real(p)
}

func (r ProjectRules) callGit(f func(string) string, folder string) string {
	if f == nil {
		return ""
	}
	return f(folder)
}

func (r ProjectRules) confirmedRoots() []string {
	if r.Roots == nil {
		return nil
	}
	out := make([]string, 0, 4)
	for _, x := range r.Roots() {
		out = append(out, r.real(x))
	}
	return out
}

func (r ProjectRules) samePath(x, y string) bool { return samePathOn(r.Goos, x, y) }

func samePathOn(goos, x, y string) bool {
	x, y = filepath.Clean(x), filepath.Clean(y)
	if goos == "windows" {
		return strings.EqualFold(x, y)
	}
	return x == y
}

// A root is where Odea looks for projects, never a project itself. Roots are compared as given: the caller resolves symlinks first.
func RootConflict(goos, folder string, roots []string) bool {
	folder = foldPath(goos, folder)
	for _, root := range roots {
		root = foldPath(goos, root)
		if folder == root || strings.HasPrefix(root, strings.TrimSuffix(folder, "/")+"/") {
			return true
		}
	}
	return false
}

func foldPath(goos, p string) string {
	if goos == "windows" {
		return path.Clean(strings.ToLower(strings.ReplaceAll(p, `\`, "/")))
	}
	return path.Clean(filepath.ToSlash(p))
}

func (r ProjectRules) approvedAbove(folder string) string {
	if r.Approved == nil {
		return folder
	}
	for d := filepath.Clean(folder); ; {
		if r.Approved(d) {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return folder
		}
		d = parent
	}
}

func enclosingProject(root string) string {
	if i := strings.Index(filepath.ToSlash(root), "/.git/modules/"); i > 0 {
		return root[:i]
	}
	return root
}

func HostProjectRules(gitRoot func(string) string, approved func(string) bool) ProjectRules {
	if gitRoot == nil {
		gitRoot = GitRoot
	}
	return ProjectRules{Home: PersonalFolder(), Goos: runtime.GOOS, GitRoot: gitRoot, WorkRoot: WorkRoot,
		Real: RealPath, Approved: approved}
}

func CheckedProject(folder string, r ProjectRules, judge func(string) bool) (Project, error) {
	p, err := ResolveProject(folder, r)
	if err != nil {
		return Project{}, err
	}
	return p, CheckProject(p, judge)
}
