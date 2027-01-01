package connector

import (
	"os"
	"path/filepath"
	"runtime"

	"odea/connector/internal/machine"
)

// A plain folder is a project only by its own explicit tick, never by a trusted root (which grants
// new git repositories only), and never when it is a confirmed root or holds one. The starter folder
// counts as ticked.
func (c *Connector) FolderApproved(folder string) bool {
	if c.starterStore().is(folder) {
		return true
	}
	k := machine.RepositoryKey(folder)
	if k == "" {
		return false
	}
	c.mu.Lock()
	ticked := c.choices["repositories"][k] == "confirmed"
	c.mu.Unlock()
	return ticked && !machine.RootConflict(runtime.GOOS, folder, c.confirmedRoots())
}

func (c *Connector) ProjectApproved(root string) bool {
	if hasGitMarker(root) {
		return c.RepositoryApproved(root) || c.starterStore().is(root)
	}
	return c.FolderApproved(root)
}

func (c *Connector) ProjectRules() machine.ProjectRules {
	return machine.ProjectRules{
		Home: machine.PersonalFolder(), Goos: runtime.GOOS,
		GitRoot: machine.GitRoot, WorkRoot: machine.WorkRoot, Real: machine.RealPath,
		Approved: c.FolderApproved, Roots: c.confirmedRoots,
	}
}

func (c *Connector) confirmedRoots() []string {
	r := c.Rules()
	if r == nil {
		return nil
	}
	return r.Roots
}

func hasGitMarker(folder string) bool {
	_, err := os.Lstat(filepath.Join(folder, ".git"))
	return err == nil
}

// A plain folder counts only when the owner ticked it: otherwise the session is not declared, so it
// never wakes up. "" where no project can exist (home directory, disk root, a root).
func (c *Connector) DeclaredProjectRoot(cwd string) string {
	p, err := machine.ResolveProject(cwd, c.ProjectRules())
	if err != nil || (p.Kind == machine.ProjectFolder && !c.FolderApproved(p.Root)) {
		return ""
	}
	return p.Root
}
