package apiv3

import "slices"

type InviteWarningCode string

const (
	InviteWarningHistoryWithheld                    InviteWarningCode = "history_withheld"
	InviteWarningAlreadyPresentWithoutHistory       InviteWarningCode = "already_present_without_history"
	InviteWarningWaitingForSession                  InviteWarningCode = "waiting_for_session"
	InviteWarningNonZDRInClientZDRThread            InviteWarningCode = "non_zdr_in_client_zdr_thread"
	InviteWarningNonZDRInClientZDRThreadWithHistory InviteWarningCode = "non_zdr_in_client_zdr_thread_with_history"
	InviteWarningClientZDRInNonZDRThread            InviteWarningCode = "client_zdr_in_non_zdr_thread"
)

func AllInviteWarningCodes() []InviteWarningCode {
	return []InviteWarningCode{
		InviteWarningHistoryWithheld,
		InviteWarningAlreadyPresentWithoutHistory,
		InviteWarningWaitingForSession,
		InviteWarningNonZDRInClientZDRThread,
		InviteWarningNonZDRInClientZDRThreadWithHistory,
		InviteWarningClientZDRInNonZDRThread,
	}
}

func (value InviteWarningCode) Valid() bool {
	return slices.Contains(AllInviteWarningCodes(), value)
}
