package apiv3

type CredentialLeaseRequest struct {
	_         struct{}               `api:"name=CredentialLeaseIn"`
	Purpose   CredentialLeasePurpose `json:"purpose" api:"required,enum=launch|wake|quota_read|probe"`
	ActionID  int64                  `json:"action_id,omitempty" api:"min=1.0"`
	SessionID int64                  `json:"session_id,omitempty" api:"min=1.0"`
	Tool      string                 `json:"tool,omitempty" api:"max=40"`
}
