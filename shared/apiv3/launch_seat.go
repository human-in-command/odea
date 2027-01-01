package apiv3

type LaunchSeat struct {
	Held         string `json:"held"`
	CountsFor    string `json:"counts_for"`
	LevelUnknown bool   `json:"level_unknown,omitempty"`
}
