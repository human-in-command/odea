package domain

type PeriodFigures struct {
	Requests            int
	Answers             int
	Launches            int
	Refusals            int
	MedianAnswerSeconds *int64
}
