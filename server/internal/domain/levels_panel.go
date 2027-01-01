package domain

import "time"

type LevelsPanelLaunch struct {
	ActionID       int64
	At             time.Time
	Name           string
	Level          string
	RequestedLevel string
	Model          string
	Effort         string
	Fallback       bool
	ThreadID       *int64
	SessionID      *int64
}

type LevelsPanelHandoff struct {
	HandoffID  int64
	At         time.Time
	Name       string
	Trigger    string
	FromModel  string
	FromEffort string
	ToModel    string
	ToEffort   string
	ThreadID   *int64
	SessionID  *int64
}

type LevelsPanelSession struct {
	ID             int64
	Code           string
	Name           string
	Tool           string
	Model          string
	Effort         string
	RequestedLevel string
}
