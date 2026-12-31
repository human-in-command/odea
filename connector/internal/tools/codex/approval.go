package codex

import "odea/connector/internal/machine"

func (c *Codex) WireApproval(checked func(repo string) bool) {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	c.checked = checked
}

// Without a judge, nothing is approved: the project's tick box in Odea decides.
func (c *Codex) ApprovalJudge() func(string) bool {
	c.cmu.Lock()
	checked := c.checked
	c.cmu.Unlock()
	return func(repo string) bool { return checked != nil && checked(repo) }
}

// Every tool refuses a folder whose project is not ticked in Odea.
func (c *Codex) checkedRepo(folder string) error {
	judge := c.ApprovalJudge()
	_, err := machine.CheckedProject(folder, machine.HostProjectRules(nil, judge), judge)
	return err
}
