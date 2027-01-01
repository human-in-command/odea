package domain

type KeptCall string

const (
	KeptCallCreateThread      KeptCall = "create_thread"
	KeptCallJoinThread        KeptCall = "join_thread"
	KeptCallInviteParticipant KeptCall = "invite_participant"
	KeptCallRemoveParticipant KeptCall = "remove_participant"
	KeptCallLeaveThread       KeptCall = "leave_thread"
	KeptCallCloseThread       KeptCall = "close_thread"
	KeptCallReopenThread      KeptCall = "reopen_thread"
	KeptCallRenameThread      KeptCall = "rename_thread"
	KeptCallSetThreadGoal     KeptCall = "set_thread_goal"
	KeptCallCreateWakeup      KeptCall = "create_wakeup"
	KeptCallSendSignal        KeptCall = "send_signal"
	KeptCallPostRequest       KeptCall = "post_request"
	KeptCallLaunchSession     KeptCall = "launch_session"
)

func AllKeptCalls() []KeptCall {
	return []KeptCall{
		KeptCallCreateThread, KeptCallJoinThread, KeptCallInviteParticipant, KeptCallRemoveParticipant, KeptCallLeaveThread,
		KeptCallCloseThread, KeptCallReopenThread, KeptCallRenameThread, KeptCallSetThreadGoal, KeptCallCreateWakeup,
		KeptCallSendSignal, KeptCallPostRequest, KeptCallLaunchSession,
	}
}

func (value KeptCall) Valid() bool { return inList(value, AllKeptCalls()) }
