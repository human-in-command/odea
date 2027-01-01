package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

type ThreadLinkCard struct {
	ThreadID        int64
	Subject         string
	Access          ThreadAccess
	CrewID          int64
	StructureID     int64
	Version         int
	Key             PlanThreadKey
	Readers         []ThreadLinkReader
	Participants    []ThreadLinkParticipant
	LostInvitations int
	Replaced        *ReplacedThread
}

func (found ThreadToLink) CardFor(crew Crew, plan StructurePlan, key PlanThreadKey, people []ThreadLinkPerson) ThreadLinkCard {
	planned := findPlanThread(plan.Threads, key)
	card := ThreadLinkCard{
		ThreadID: found.Thread.ID, Subject: found.Thread.Subject, Access: ThreadAccess(found.Thread.Access),
		CrewID: crew.ID, StructureID: crew.StructureID, Version: crew.Version, Key: key,
		Readers: []ThreadLinkReader{}, Participants: []ThreadLinkParticipant{},
	}
	if !planned.hasParty(PlanPartyOutside) {
		card.LostInvitations = found.Invitations
	}
	var situation CrewSituation
	if found.Thread.OwnerUserID != nil {
		situation.Owner = *found.Thread.OwnerUserID
	}
	arriving := map[ThreadReader][]string{}
	for _, person := range people {
		member := situation.classify(person.Actor.memberOf(crew.ID))
		if person.ParticipantID == 0 || (person.ReadsFrom > 0 && member.Party == PlanPartySeat) {
			arriving[member.reader()] = append(arriving[member.reader()], person.Handle)
		}
		if person.ParticipantID == 0 {
			continue
		}
		card.Participants = append(card.Participants, ThreadLinkParticipant{
			ID: person.ParticipantID, Handle: person.Handle, Party: member.Party, IsForeseen: planned.lists(member),
		})
	}
	for _, participant := range planned.Participants {
		if participant.Party == PlanPartyOwner {
			continue
		}
		reader := ThreadReader{Party: participant.Party, Seat: participant.Seat}
		seat, _ := plan.seat(participant.Seat)
		card.Readers = append(card.Readers, ThreadLinkReader{
			ThreadReader: reader, SeatName: seat.Name, Entry: participant.Entry, Sessions: append([]string{}, arriving[reader]...),
		})
	}
	return card
}

func (card ThreadLinkCard) PastReaders() []ThreadReader {
	readers := make([]ThreadReader, 0, len(card.Readers))
	for _, reader := range card.Readers {
		readers = append(readers, reader.ThreadReader)
	}
	return readers
}

func (card ThreadLinkCard) CheckApproval(approval ThreadLinkApproval) *Refusal {
	present := make([]int64, 0, len(card.Participants))
	for _, participant := range card.Participants {
		present = append(present, participant.ID)
	}
	seen := slices.Clone(approval.Participants)
	slices.Sort(present)
	slices.Sort(seen)
	isSamePlan := card.StructureID == approval.StructureID && card.Version == approval.Version && card.LostInvitations == approval.LostInvitations
	if isSamePlan && areSameReaders(card.PastReaders(), approval.Readers) && slices.Equal(present, slices.Compact(seen)) {
		return nil
	}
	return Conflict(apiv3.CodeConfirmationRequired,
		fmt.Sprintf("You have not approved this list. Linking this thread lets them read its whole past: %s. The next agents of a seat will read it too.", card.describeReaders()),
		"Read the card again: it shows who will read the past and who is in the thread now. Then approve that list.")
}

func (card ThreadLinkCard) describeReaders() string {
	names := make([]string, 0, len(card.Readers))
	for _, reader := range card.Readers {
		if reader.SeatName != "" {
			names = append(names, fmt.Sprintf("seat %q", reader.SeatName))
			continue
		}
		names = append(names, CrewMember{Party: reader.Party, Seat: reader.Seat}.describe())
	}
	if len(names) == 0 {
		return "nobody new"
	}
	return strings.Join(names, ", ")
}
