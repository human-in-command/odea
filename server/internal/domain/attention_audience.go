package domain

import "slices"

func (plan StructurePlan) AttentionSeenFrom(seat SeatKey, found []Attention) []Attention {
	return slices.DeleteFunc(slices.Clone(found), func(attention Attention) bool {
		isBelowOrOwn := seat != "" && attention.Seat != "" && (attention.Seat == seat || plan.isAbove(seat, attention.Seat))
		return attention.Kind == AttentionGestureRepeated || !isBelowOrOwn
	})
}
