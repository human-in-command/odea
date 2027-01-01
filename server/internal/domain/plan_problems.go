package domain

type planProblems struct {
	first *Refusal
	wrong *Refusal
}

func (problems *planProblems) add(refusal *Refusal, wrong bool) {
	if refusal == nil {
		return
	}
	if problems.first == nil {
		problems.first = refusal
	}
	if wrong && problems.wrong == nil {
		problems.wrong = refusal
	}
}

func (problems *planProblems) addWrong(refusal *Refusal) { problems.add(refusal, true) }

func (problems *planProblems) addUnfinished(refusal *Refusal) { problems.add(refusal, false) }
