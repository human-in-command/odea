package domain

import "odea/shared/apiv3"

type OriginAgreement struct {
	CrewID       int64
	StructureID  int64
	Version      int
	AskedBy      string
	AskerSeat    SeatKey
	AcceptedBy   string
	AcceptedSeat SeatKey
	Audience     CrewAudience
	WakeupNumber int64
}

func ShownOriginAgreements(agreements []OriginAgreement) []apiv3.StructureAgreement {
	var shown []apiv3.StructureAgreement
	for _, agreement := range agreements {
		shown = append(shown, apiv3.StructureAgreement{
			CrewID: agreement.CrewID, StructureID: agreement.StructureID, Version: agreement.Version,
			AskedBy: agreement.AskedBy, AskerSeat: string(agreement.AskerSeat),
			AcceptedBy: agreement.AcceptedBy, AcceptedSeat: string(agreement.AcceptedSeat),
		})
	}
	return shown
}
