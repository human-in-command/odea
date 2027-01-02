package structures

import "odea/server/internal/domain"

type linkThreadBody struct {
	ThreadID        int64                 `json:"thread_id" api:"required"`
	StructureID     int64                 `json:"structure_id" api:"required"`
	Version         int                   `json:"version" api:"required"`
	Readers         []domain.ThreadReader `json:"readers" api:"required"`
	Participants    []int64               `json:"participants" api:"required"`
	LostInvitations int                   `json:"lost_invitations" api:"required"`
}

type threadLinkJSON struct {
	ThreadID        int64                       `json:"thread_id"`
	Subject         string                      `json:"subject"`
	Access          domain.ThreadAccess         `json:"access"`
	CrewID          int64                       `json:"crew_id"`
	StructureID     int64                       `json:"structure_id"`
	Version         int                         `json:"version"`
	Key             domain.PlanThreadKey        `json:"key"`
	Readers         []threadLinkReaderJSON      `json:"readers"`
	Participants    []threadLinkParticipantJSON `json:"participants"`
	LostInvitations int                         `json:"lost_invitations"`
	ReplacedThread  *replacedThreadJSON         `json:"replaced_thread,omitempty"`
}

type threadLinkReaderJSON struct {
	Party    domain.PlanParty            `json:"party"`
	Seat     domain.SeatKey              `json:"seat,omitempty"`
	SeatName string                      `json:"seat_name,omitempty"`
	Entry    domain.PlanParticipantEntry `json:"entry"`
	Sessions []string                    `json:"sessions"`
}

type threadLinkParticipantJSON struct {
	ID       int64            `json:"id"`
	Handle   string           `json:"handle"`
	Party    domain.PlanParty `json:"party"`
	Foreseen bool             `json:"foreseen"`
}

type replacedThreadJSON struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
	Closes  bool   `json:"closes"`
}

func threadLinkToJSON(card domain.ThreadLinkCard) threadLinkJSON {
	shown := threadLinkJSON{
		ThreadID: card.ThreadID, Subject: card.Subject, Access: card.Access, CrewID: card.CrewID, StructureID: card.StructureID,
		Version: card.Version, Key: card.Key, LostInvitations: card.LostInvitations,
		Readers: make([]threadLinkReaderJSON, 0, len(card.Readers)), Participants: make([]threadLinkParticipantJSON, 0, len(card.Participants)),
	}
	for _, reader := range card.Readers {
		shown.Readers = append(shown.Readers, threadLinkReaderJSON{
			Party: reader.Party, Seat: reader.Seat, SeatName: reader.SeatName, Entry: reader.Entry, Sessions: reader.Sessions,
		})
	}
	for _, participant := range card.Participants {
		shown.Participants = append(shown.Participants, threadLinkParticipantJSON{
			ID: participant.ID, Handle: participant.Handle, Party: participant.Party, Foreseen: participant.IsForeseen,
		})
	}
	if card.Replaced != nil {
		shown.ReplacedThread = &replacedThreadJSON{ID: card.Replaced.ID, Subject: card.Replaced.Subject, Closes: card.Replaced.Closes}
	}
	return shown
}
