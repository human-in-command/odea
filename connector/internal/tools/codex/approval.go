package codex

import "odea/connector/internal/machine"

func (c *Codex) WireApproval(checked func(repo string) bool) {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	c.checked = checked
}

func (c *Codex) ApprovalJudge() func(string) bool {
	c.cmu.Lock()
	checked := c.checked
	c.cmu.Unlock()
	return func(repo string) bool { return checked != nil && checked(repo) }
}

func (c *Codex) checkedRepo(folder string) error {
	judge := c.ApprovalJudge()
	_, err := machine.CheckedProject(folder, machine.HostProjectRules(nil, judge), judge)
	return err
}
