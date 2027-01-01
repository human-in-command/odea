package operations

// Each confirmation flag answers one 409 only, and confirming one never confirms another:
// --confirm-exhausted for 409 account_exhausted (#912), --confirm-running for 409 launch_chain_running (#1007 C).
func confirmFlags(a A) (confirm, confirmExhausted, confirmRunning bool) {
	return a.Bool("confirm"), a.Bool("confirm_exhausted"), a.Bool("confirm_running")
}
