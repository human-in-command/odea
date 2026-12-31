package installation

import "odea/connector/internal/contract"

// Displayed only when there is something to remove. A failure does not stop the
// installation.
func (in *installation) removeSkill(av *Progress) {
	for _, o := range theTools(in.o.Computer) {
		n, ok := o.(contract.InstallationCleanup)
		if !ok {
			continue
		}
		lines, err := n.CleanInstallation()
		if err == nil && len(lines) == 0 {
			continue
		}
		av.Start("Legacy skill cleanup")
		for _, l := range lines {
			av.Row(l)
		}
		if err != nil {
			av.Fail(err)
			continue
		}
		av.Succeed()
	}
}
