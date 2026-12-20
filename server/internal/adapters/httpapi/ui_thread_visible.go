package httpapi

import (
	"context"
	"errors"
)

type uiThreadMeta struct {
	ID             int64
	Subject        string
	Goal           *string
	State          string
	Scope          string
	OwnerUserID    *int64
	TeamID         *int64
	TeamVisibility string
	Access         string
	CreatedBy      int64
}

func (rt *Router) loadVisibleThread(ctx context.Context, userID, threadID int64) (uiThreadMeta, error) {
	if rt.deps.Messaging == nil {
		return uiThreadMeta{}, errors.New("messaging service not configured")
	}
	m, err := rt.deps.Messaging.LoadVisibleThread(ctx, userID, threadID)
	if err != nil {
		return uiThreadMeta{}, err
	}
	return uiThreadMeta{
		ID:             m.ID,
		Subject:        m.Subject,
		Goal:           m.Goal,
		State:          m.State,
		Scope:          m.Scope,
		OwnerUserID:    m.OwnerUserID,
		TeamID:         m.TeamID,
		TeamVisibility: m.TeamVisibility,
		Access:         m.Access,
		CreatedBy:      m.CreatedBy,
	}, nil
}
