package structures

import (
	"net/http"
	"testing"

	"odea/server/internal/domain"
)

func TestOnlyASignedInOwnerPlacesASession(t *testing.T) {
	for name, actor := range map[string]domain.Actor{
		"an agent": {Kind: domain.ActorSession, UserID: 1, SessionID: 9},
		"a guest":  {Kind: domain.ActorGateway, UserID: 1},
	} {
		resp := call(&oneStructure{}, actor, http.MethodPost, "/crews/8/seats/desk/sessions", `{"session_id":9}`)
		if resp.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", name, resp.Code, resp.Body)
		}
	}
	if resp := call(&oneStructure{}, domain.Actor{}, http.MethodPost, "/crews/8/seats/desk/sessions", `{"session_id":9}`); resp.Code != http.StatusUnauthorized {
		t.Errorf("nobody: %d %s", resp.Code, resp.Body)
	}
}
