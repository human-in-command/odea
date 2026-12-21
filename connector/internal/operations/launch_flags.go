package operations

// confirmFlags extracts the confirmation flags of a launch or handoff body:
// --confirm (long brief on spawn, arbitration pre-flight on handoff),
// --confirm-exhausted (launch anyway on a subscription exhausted or paused
// for quota, refused with 409 account_exhausted otherwise, #912), and
// --confirm-running (launch anyway while a chain is alive for the same thread
// and role, refused with 409 launch_chain_running otherwise, #1007 C). The
// flags are separate: confirming one never confirms the other.
func confirmFlags(a A) (confirm, confirmExhausted, confirmRunning bool) {
	return a.Bool("confirm"), a.Bool("confirm_exhausted"), a.Bool("confirm_running")
}
