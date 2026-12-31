package domain

import "time"

type ToolAccountCredentialWrite struct {
	OwnerUserID int64
	DecidedAt   time.Time
	Seal        func(acc ToolAccount) (SealedToolAccountCredential, error)
}
