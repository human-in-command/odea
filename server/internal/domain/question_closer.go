package domain

import "odea/shared/apiv3"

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
