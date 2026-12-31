package toolaccounts

import (
	"odea/server/internal/domain"
)

type KeyEntrustment struct {
	domain.CredentialEntrustment
	Label   string
	Machine string
}
