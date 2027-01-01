package apiv3

import "slices"

type AgreementGesture string

const (
	AgreementGestureOpenThread    AgreementGesture = "open_thread"
	AgreementGestureEnterThread   AgreementGesture = "enter_thread"
	AgreementGestureLeaveThread   AgreementGesture = "leave_thread"
	AgreementGestureLaunchSession AgreementGesture = "launch_session"
	AgreementGestureCloseThread   AgreementGesture = "close_thread"
	AgreementGestureWake          AgreementGesture = "wake"
	AgreementGestureRenameThread  AgreementGesture = "rename_thread"
	AgreementGestureReopenThread  AgreementGesture = "reopen_thread"
)

func AllAgreementGestures() []AgreementGesture {
	return []AgreementGesture{
		AgreementGestureOpenThread, AgreementGestureEnterThread, AgreementGestureLeaveThread, AgreementGestureLaunchSession,
		AgreementGestureCloseThread, AgreementGestureWake, AgreementGestureRenameThread, AgreementGestureReopenThread,
	}
}

func (value AgreementGesture) Valid() bool { return slices.Contains(AllAgreementGestures(), value) }
