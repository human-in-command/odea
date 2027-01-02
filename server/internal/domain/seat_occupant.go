package domain

import "time"

type SeatOccupant struct {
	CrewID          int64
	Seat            SeatKey
	SessionID       int64
	Code            string
	DisplayName     string
	Repo            string
	Machine         string
	Deliverer       *string
	HeartbeatAt     *time.Time
	LastSeenAt      time.Time
	EndedAt         *time.Time
	DeliveryBlocked string
	IsAsleep        bool
}
