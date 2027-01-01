package domain

type AttentionNextStep string

const (
	AttentionPlaceSession    AttentionNextStep = "place_session"
	AttentionLaunchSession   AttentionNextStep = "launch_session"
	AttentionOpenThread      AttentionNextStep = "open_thread"
	AttentionAnswerAgreement AttentionNextStep = "answer_agreement"
	AttentionChangeStructure AttentionNextStep = "change_structure"
)

func AllAttentionNextSteps() []AttentionNextStep {
	return []AttentionNextStep{
		AttentionPlaceSession, AttentionLaunchSession, AttentionOpenThread,
		AttentionAnswerAgreement, AttentionChangeStructure,
	}
}

func (value AttentionNextStep) Valid() bool { return inList(value, AllAttentionNextSteps()) }
