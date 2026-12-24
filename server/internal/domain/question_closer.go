package domain

import "odea/shared/apiv3"

// QuestionCloserOf tells who withdrew a question from the agent recorded as the
// withdrawer, the agent the question was addressed to and the agent that asked
// it. Zero means nothing was recorded, or the recorded agent is neither of them.
func QuestionCloserOf(withdrawnBy, reader, author int64) apiv3.QuestionCloser {
	switch {
	case withdrawnBy == 0:
		return ""
	case withdrawnBy == reader:
		return apiv3.QuestionCloserReader
	case withdrawnBy == author:
		return apiv3.QuestionCloserAuthor
	}
	return ""
}
