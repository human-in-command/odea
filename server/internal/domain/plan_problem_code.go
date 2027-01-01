package domain

type PlanProblemCode string

const (
	PlanProblemTextUnreadable            PlanProblemCode = "text_unreadable"
	PlanProblemTooMany                   PlanProblemCode = "too_many"
	PlanProblemReasonTooLong             PlanProblemCode = "reason_too_long"
	PlanProblemStructureName             PlanProblemCode = "structure_name"
	PlanProblemStructurePurpose          PlanProblemCode = "structure_purpose"
	PlanProblemNoTopSeat                 PlanProblemCode = "no_top_seat"
	PlanProblemTwoTopSeats               PlanProblemCode = "two_top_seats"
	PlanProblemSeatLoop                  PlanProblemCode = "seat_loop"
	PlanProblemSeatAboveUnknown          PlanProblemCode = "seat_above_unknown"
	PlanProblemSeatApartFromSeatAbove    PlanProblemCode = "seat_apart_from_seat_above"
	PlanProblemSeatApartFromOwner        PlanProblemCode = "seat_apart_from_owner"
	PlanProblemSeatKey                   PlanProblemCode = "seat_key"
	PlanProblemSeatKeyTaken              PlanProblemCode = "seat_key_taken"
	PlanProblemSeatName                  PlanProblemCode = "seat_name"
	PlanProblemSeatBriefTooLong          PlanProblemCode = "seat_brief_too_long"
	PlanProblemSeatLevels                PlanProblemCode = "seat_levels"
	PlanProblemSeatHeldBy                PlanProblemCode = "seat_held_by"
	PlanProblemSeatReinforceAt           PlanProblemCode = "seat_reinforce_at"
	PlanProblemSeatSessionsUnder         PlanProblemCode = "seat_sessions_under"
	PlanProblemSeatAnswerWithin          PlanProblemCode = "seat_answer_within"
	PlanProblemSeatSessionsEnd           PlanProblemCode = "seat_sessions_end"
	PlanProblemOpeningTotal              PlanProblemCode = "opening_total"
	PlanProblemOpeningTemplateUnknown    PlanProblemCode = "opening_template_unknown"
	PlanProblemOpeningTemplateRepeated   PlanProblemCode = "opening_template_repeated"
	PlanProblemOpeningTemplateNumber     PlanProblemCode = "opening_template_number"
	PlanProblemRequesterList             PlanProblemCode = "requester_list"
	PlanProblemRequesterWithoutTemplate  PlanProblemCode = "requester_without_template"
	PlanProblemRequesterSeveralTemplates PlanProblemCode = "requester_several_templates"
	PlanProblemThreadKey                 PlanProblemCode = "thread_key"
	PlanProblemThreadKeyTaken            PlanProblemCode = "thread_key_taken"
	PlanProblemThreadName                PlanProblemCode = "thread_name"
	PlanProblemThreadGoal                PlanProblemCode = "thread_goal"
	PlanProblemThreadDocument            PlanProblemCode = "thread_document"
	PlanProblemParticipantKind           PlanProblemCode = "participant_kind"
	PlanProblemParticipantSeatUnknown    PlanProblemCode = "participant_seat_unknown"
	PlanProblemParticipantSeatNeedless   PlanProblemCode = "participant_seat_needless"
	PlanProblemParticipantRepeated       PlanProblemCode = "participant_repeated"
	PlanProblemOwnerThreadOutside        PlanProblemCode = "owner_thread_outside"
	PlanProblemEndMissing                PlanProblemCode = "end_missing"
	PlanProblemEndUnfit                  PlanProblemCode = "end_unfit"
	PlanProblemEndAnswerers              PlanProblemCode = "end_answerers"
	PlanProblemEndOwnerAbsent            PlanProblemCode = "end_owner_absent"
	PlanProblemEndSeatAbsent             PlanProblemCode = "end_seat_absent"
	PlanProblemEndSeatRepeated           PlanProblemCode = "end_seat_repeated"
	PlanProblemEndOnlyOpener             PlanProblemCode = "end_only_opener"
	PlanProblemWakeupMoment              PlanProblemCode = "wakeup_moment"
	PlanProblemWakeupAfterInStanding     PlanProblemCode = "wakeup_after_in_standing"
	PlanProblemWakeupDaysInTemplate      PlanProblemCode = "wakeup_days_in_template"
	PlanProblemWakeupDelay               PlanProblemCode = "wakeup_delay"
	PlanProblemWakeupDays                PlanProblemCode = "wakeup_days"
	PlanProblemWakeupNoSeat              PlanProblemCode = "wakeup_no_seat"
	PlanProblemWakeupSeatAbsent          PlanProblemCode = "wakeup_seat_absent"
	PlanProblemWakeupSeatRepeated        PlanProblemCode = "wakeup_seat_repeated"
	PlanProblemWakeupText                PlanProblemCode = "wakeup_text"
	PlanProblemDocumentUnnamed           PlanProblemCode = "document_unnamed"
	PlanProblemDocumentNotFound          PlanProblemCode = "document_not_found"
	PlanProblemPositionKey               PlanProblemCode = "position_key"
	PlanProblemPositionOutside           PlanProblemCode = "position_outside"
	PlanProblemCrewName                  PlanProblemCode = "crew_name"
	PlanProblemCrewMode                  PlanProblemCode = "crew_mode"
)

func AllPlanProblemCodes() []PlanProblemCode {
	return []PlanProblemCode{
		PlanProblemTextUnreadable,
		PlanProblemTooMany,
		PlanProblemReasonTooLong,
		PlanProblemStructureName,
		PlanProblemStructurePurpose,
		PlanProblemNoTopSeat,
		PlanProblemTwoTopSeats,
		PlanProblemSeatLoop,
		PlanProblemSeatAboveUnknown,
		PlanProblemSeatApartFromSeatAbove,
		PlanProblemSeatApartFromOwner,
		PlanProblemSeatKey,
		PlanProblemSeatKeyTaken,
		PlanProblemSeatName,
		PlanProblemSeatBriefTooLong,
		PlanProblemSeatLevels,
		PlanProblemSeatHeldBy,
		PlanProblemSeatReinforceAt,
		PlanProblemSeatSessionsUnder,
		PlanProblemSeatAnswerWithin,
		PlanProblemSeatSessionsEnd,
		PlanProblemOpeningTotal,
		PlanProblemOpeningTemplateUnknown,
		PlanProblemOpeningTemplateRepeated,
		PlanProblemOpeningTemplateNumber,
		PlanProblemRequesterList,
		PlanProblemRequesterWithoutTemplate,
		PlanProblemRequesterSeveralTemplates,
		PlanProblemThreadKey,
		PlanProblemThreadKeyTaken,
		PlanProblemThreadName,
		PlanProblemThreadGoal,
		PlanProblemThreadDocument,
		PlanProblemParticipantKind,
		PlanProblemParticipantSeatUnknown,
		PlanProblemParticipantSeatNeedless,
		PlanProblemParticipantRepeated,
		PlanProblemOwnerThreadOutside,
		PlanProblemEndMissing,
		PlanProblemEndUnfit,
		PlanProblemEndAnswerers,
		PlanProblemEndOwnerAbsent,
		PlanProblemEndSeatAbsent,
		PlanProblemEndSeatRepeated,
		PlanProblemEndOnlyOpener,
		PlanProblemWakeupMoment,
		PlanProblemWakeupAfterInStanding,
		PlanProblemWakeupDaysInTemplate,
		PlanProblemWakeupDelay,
		PlanProblemWakeupDays,
		PlanProblemWakeupNoSeat,
		PlanProblemWakeupSeatAbsent,
		PlanProblemWakeupSeatRepeated,
		PlanProblemWakeupText,
		PlanProblemDocumentUnnamed,
		PlanProblemDocumentNotFound,
		PlanProblemPositionKey,
		PlanProblemPositionOutside,
		PlanProblemCrewName,
		PlanProblemCrewMode,
	}
}

func (value PlanProblemCode) Valid() bool { return inList(value, AllPlanProblemCodes()) }
