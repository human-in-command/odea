package domain

import "slices"

type FeedbackAudience struct {
	Recipients []FeedbackRecipient
	Touched    []int64
}

func (audience FeedbackAudience) Concerned(blocks []Block) []Block {
	if len(audience.Recipients) == 0 {
		return blocks
	}
	return slices.DeleteFunc(slices.Clone(blocks), func(block Block) bool { return !slices.Contains(audience.Touched, block.ID) })
}

func (audience FeedbackAudience) SleepingLines() ([]int64, bool) {
	var sessions []int64
	for _, recipient := range audience.Recipients {
		if recipient.SessionID == 0 {
			return nil, false
		}
		sessions = append(sessions, recipient.SessionID)
	}
	return sessions, len(sessions) > 0
}
