package apiv3

type ThreadLaunchNode struct {
	SessionID     int64              `json:"session_id"`
	Code          string             `json:"code"`
	Handle        string             `json:"handle"`
	Role          *string            `json:"role"`
	Tool          string             `json:"tool"`
	Level         *CognitiveLevel    `json:"level"`
	State         SessionState       `json:"state"`
	Hibernated    bool               `json:"hibernated"`
	Launcher      *string            `json:"launcher"`
	LauncherHuman bool               `json:"launcher_human"`
	WorkThread    *PulseLaunchThread `json:"work_thread"`
	Children      []ThreadLaunchNode `json:"children"`
}
