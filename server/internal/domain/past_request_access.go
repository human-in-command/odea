package domain

import "slices"

type PastRequestAccess struct {
	IsBeforeLink   bool
	ApprovedSeats  []SeatKey
	ReaderLineages []int64
}

func (access PastRequestAccess) MaySeatRead(seat SeatKey) bool {
	return !access.IsBeforeLink || slices.Contains(access.ApprovedSeats, seat)
}

func (access PastRequestAccess) MaySessionRead(session CrewSession) bool {
	return access.MaySeatRead(session.Seat) || slices.Contains(access.ReaderLineages, session.Lineage)
}
