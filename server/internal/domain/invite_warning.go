package domain

import "odea/shared/apiv3"

type InviteWarningCode = apiv3.InviteWarningCode

const (
	InviteWarningHistoryWithheld                    = apiv3.InviteWarningHistoryWithheld
	InviteWarningAlreadyPresentWithoutHistory       = apiv3.InviteWarningAlreadyPresentWithoutHistory
	InviteWarningWaitingForSession                  = apiv3.InviteWarningWaitingForSession
	InviteWarningNonZDRInClientZDRThread            = apiv3.InviteWarningNonZDRInClientZDRThread
	InviteWarningNonZDRInClientZDRThreadWithHistory = apiv3.InviteWarningNonZDRInClientZDRThreadWithHistory
	InviteWarningClientZDRInNonZDRThread            = apiv3.InviteWarningClientZDRInNonZDRThread
)

func AllInviteWarningCodes() []InviteWarningCode {
	return apiv3.AllInviteWarningCodes()
}

func JoinInviteWarningCodes(codes ...InviteWarningCode) []InviteWarningCode {
	var joined []InviteWarningCode
	for _, code := range codes {
		if code != "" {
			joined = append(joined, code)
		}
	}
	return joined
}
