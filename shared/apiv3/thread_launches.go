package apiv3

type ThreadLaunches struct {
	Sessions []ThreadLaunchNode `json:"sessions"`
	Ended    int                `json:"ended"`
	Hidden   int                `json:"hidden"`
	Omitted  int                `json:"omitted"`
	Unread   []UnreadPart       `json:"unread,omitempty"`
}
