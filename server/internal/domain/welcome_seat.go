package domain

import (
	"slices"
	"strings"
)

const welcomeSeatRank = "the brief of your seat, below: what you answer for, whatever the task"

type WelcomeSeat struct {
	Structure      string
	Crew           string
	Plan           StructurePlan
	Seat           SeatKey
	Holders        map[SeatKey][]string
	PendingHolders map[SeatKey]int
	Load           WelcomeSeatLoad
}

func ApplyWelcomeSeat(data *WelcomeData, held *WelcomeSeat) {
	data.Seat = held
	if held == nil || len(data.BaseRules) == 0 {
		return
	}
	if seat, planned := held.Plan.SeatOf(held.Seat); planned && strings.TrimSpace(seat.Brief) != "" {
		data.BaseRules = slices.Insert(slices.Clone(data.BaseRules), 1, welcomeSeatRank)
	}
}
