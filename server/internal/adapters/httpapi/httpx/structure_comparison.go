package httpx

import "odea/server/internal/domain"

type StructureComparisonJSON struct {
	Effect  domain.StructureEffect    `json:"effect"`
	Changes []structureDifferenceJSON `json:"changes"`
	Ready   []structureReadySeatJSON  `json:"ready"`
}

type structureDifferenceJSON struct {
	Kind   domain.StructureChangeKind `json:"kind"`
	Object domain.StructureObject     `json:"object"`
	Key    string                     `json:"key,omitempty"`
	Field  string                     `json:"field,omitempty"`
	Effect domain.StructureEffect     `json:"effect"`
}

type structureReadySeatJSON struct {
	Seat     domain.SeatKey                `json:"seat"`
	Sessions domain.StructureReadySessions `json:"sessions"`
}

func StructureComparisonOf(comparison domain.StructureComparison) StructureComparisonJSON {
	shown := StructureComparisonJSON{
		Effect:  comparison.Effect,
		Changes: make([]structureDifferenceJSON, 0, len(comparison.Changes)),
		Ready:   make([]structureReadySeatJSON, 0, len(comparison.Ready)),
	}
	for _, change := range comparison.Changes {
		shown.Changes = append(shown.Changes, structureDifferenceJSON{
			Kind: change.Kind, Object: change.Object, Key: change.Key, Field: change.Field, Effect: change.Effect,
		})
	}
	for _, seat := range comparison.Ready {
		shown.Ready = append(shown.Ready, structureReadySeatJSON{Seat: seat.Seat, Sessions: seat.Sessions})
	}
	return shown
}
