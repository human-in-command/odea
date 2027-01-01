package apiv3

type MachineLaunchState string

const (
	MachineLaunchAll  MachineLaunchState = "all"
	MachineLaunchSome MachineLaunchState = "some"
	MachineLaunchNone MachineLaunchState = "none"
)

func AllMachineLaunchStates() []MachineLaunchState {
	return []MachineLaunchState{MachineLaunchAll, MachineLaunchSome, MachineLaunchNone}
}

func (s MachineLaunchState) Valid() bool {
	switch s {
	case MachineLaunchAll, MachineLaunchSome, MachineLaunchNone:
		return true
	default:
		return false
	}
}
