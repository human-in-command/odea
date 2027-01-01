package zcode

func (z *ZCode) WireApproval(checked func(repo string) bool) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.checked = checked
}

// Without a judge, nothing is approved.
func (z *ZCode) ApprovalJudge() func(string) bool {
	z.mu.Lock()
	checked := z.checked
	z.mu.Unlock()
	return func(repo string) bool { return checked != nil && checked(repo) }
}
