package httpx

import (
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TakeoversByCode(list []domain.SessionTakeover) map[string]apiv3.SessionTakeover {
	out := make(map[string]apiv3.SessionTakeover, len(list))
	for _, t := range list {
		if _, ok := out[t.SuccessorCode]; !ok && t.PreviousCode != t.SuccessorCode {
			out[t.SuccessorCode] = apiv3.SessionTakeover{From: t.PreviousCode, Repo: t.PreviousRepo}
		}
	}
	return out
}
