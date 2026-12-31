package domain

import "odea/shared/apiv3"

type MeasurementCapabilities struct {
	BalanceRead      CapabilityAnswerState
	SlotsRead        CapabilityAnswerState
	CredentialInject CapabilityAnswerState
}

func AccountMeasurementCapabilities(accountID int64, account apiv3.Capabilities, machines []MachineSnapshot) MeasurementCapabilities {
	answer := func(declared bool) CapabilityAnswerState {
		if declared {
			return CapabilityAnswerYes
		}
		return CapabilityAnswerNo
	}
	_, balance := account.Present["odea/account.balance.read"]
	_, slots := account.Present["odea/account.slots.read"]
	inject := false
	for _, machine := range machines {
		for _, inst := range machine.Installations {
			_, present := ReadCapabilities(inst.Capabilities).Present["odea/host.credential.inject"]
			inject = inject || present && InstallationBindsAccount(inst, accountID)
		}
	}
	return MeasurementCapabilities{BalanceRead: answer(balance), SlotsRead: answer(slots), CredentialInject: answer(inject)}
}
