package auth

import (
	"context"

	"odea/server/internal/domain"
)

type AccessLinks interface {
	AccessLinkByID(ctx context.Context, linkID int64) (domain.AccessLink, error)
	AccessLinkByHash(ctx context.Context, tokenHash string) (domain.AccessLink, error)
	OpenAccessLink(ctx context.Context, userID int64) (*domain.AccessLink, error)
	ListAccessLinks(ctx context.Context) ([]domain.AccessLink, error)
	InsertAccessLink(ctx context.Context, link domain.AccessLink, tokenHash string) (int64, error)
	SaveAccessLinkEnd(ctx context.Context, link domain.AccessLink) error
}
