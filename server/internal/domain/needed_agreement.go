package domain

type AgreementTarget struct {
	Asked     RecordedActor
	Address   string
	IsForeign bool
}

type NeededAgreement struct {
	OwnerUserID int64
	CrewID      int64
	StructureID int64
	Version     int
	Gesture     StructureGestureKind
	Ground      StructureGround
	Thread      int64
	Asker       CrewMember
	Approver    CrewMember
	Approvers   []int64
	Targets     []AgreementTarget
	Why         string
}
