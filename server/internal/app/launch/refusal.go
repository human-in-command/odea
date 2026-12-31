package launch

import (
	"errors"

	"odea/server/internal/domain"
)

func asRefusal(err error) *domain.Refusal {
	var ref *domain.Refusal
	if errors.As(err, &ref) {
		return ref
	}
	return nil
}
