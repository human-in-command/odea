package domain

import "odea/shared/apiv3"

func QuestionCloserOf(withdrawnBy, reader, author int64) apiv3.QuestionCloser {
	switch withdrawnBy {
	case 0:
		return ""
	case reader:
		return apiv3.QuestionCloserReader
	case author:
		return apiv3.QuestionCloserAuthor
	}
	return ""
}
