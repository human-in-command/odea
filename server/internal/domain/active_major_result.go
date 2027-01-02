package domain

import "time"

type ActiveMajorResult struct {
	ActiveMajor     string
	SelectedMajorBy string
	SelectedMajorAt time.Time
}
