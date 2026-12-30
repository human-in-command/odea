package providers

import "odea/connector/internal/contract"

var (
	_ contract.ReadsSlots    = (*LocalOpenAI)(nil)
	_ contract.NotApplicable = (*LocalOpenAI)(nil)
)

func (*LocalOpenAI) ReadSlotsCondition(account contract.LocalAccount) string {
	if account.LocalStatus == nil || account.LocalStatus.MaxSlots == nil {
		return "the local server does not report its slots"
	}
	return ""
}

func (*LocalOpenAI) NotApplicable() map[string]string {
	return map[string]string{"odea/account.balance.read": "a local server has no balance"}
}
