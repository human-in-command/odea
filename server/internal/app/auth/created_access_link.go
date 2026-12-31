package auth

import "odea/server/internal/domain"

type CreatedAccessLink struct {
	Link  domain.AccessLink
	Login string
	Token string
}
