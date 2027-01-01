package httpx

import "odea/server/internal/domain"

type StructureAuthorJSON struct {
	SessionID   int64  `json:"session_id"`
	SessionCode string `json:"session_code"`
	Role        string `json:"role,omitempty"`
	Agent       string `json:"agent"`
}

func StructureAuthorOf(author *domain.StructureAuthor) *StructureAuthorJSON {
	if author == nil {
		return nil
	}
	return &StructureAuthorJSON{SessionID: author.SessionID, SessionCode: author.SessionCode, Role: author.Role, Agent: author.Agent}
}
