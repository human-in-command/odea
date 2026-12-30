package domain

import "time"

type ThreadStepsView struct {
	Version    string
	Items      []ThreadStep
	Visible    []ThreadStep
	HiddenDone int
	Stale      bool
	UpdatedAt  *time.Time
}
