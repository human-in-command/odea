package auth

import (
	"encoding/json"

	"odea/server/internal/domain"
)

// The request bodies of this package: openapi.v3.yaml is written from them.

// credentialObject documents the WebAuthn credential a browser builds as the
// free object the document accepts.
type credentialObject = map[string]json.RawMessage

var _ credentialObject

type labelBody struct {
	_     struct{} `api:"name=LabelBody"`
	Label string   `json:"label" api:"required,max=200"`
}

type accountCodeBody struct {
	_           struct{} `api:"name=AccountCodeBody"`
	CurrentCode string   `json:"current_code" api:"required"`
	NewCode     string   `json:"new_code" api:"required"`
}

type accountProfileBody struct {
	_           struct{} `api:"name=AccountProfileBody"`
	DisplayName *string  `json:"display_name" api:"max=100"`
	Email       *string  `json:"email" api:"max=254"`
	CurrentCode *string  `json:"current_code" api:"max=160"`
}

type accountStateBody struct {
	_       struct{}               `api:"name=AccountStateBody"`
	State   domain.OrgAccountState `json:"state" api:"required,enum=active|suspended"`
	Confirm bool                   `json:"confirm"`
}

type accessLinkCreateBody struct {
	_           struct{} `api:"name=AccessLinkCreateBody"`
	CurrentCode string   `json:"current_code" api:"required,max=160"`
}

type administrationAccountBody struct {
	_           struct{} `api:"name=AdministrationAccountBody"`
	Login       string   `json:"login" api:"required,max=63,min=2"`
	DisplayName string   `json:"display_name" api:"required,max=100"`
	CurrentCode string   `json:"current_code" api:"required,max=160"`
}

type administratorWithdrawalBody struct {
	_           struct{} `api:"name=AdministratorWithdrawalBody"`
	CurrentCode string   `json:"current_code" api:"required,max=160"`
}

type accessLinkBody struct {
	_       struct{} `api:"name=AccessLinkBody"`
	Token   string   `json:"token" api:"required,max=128"`
	NewCode string   `json:"new_code" api:"required,max=160"`
}

type loginBody struct {
	_     struct{} `api:"name=agora__v3__ui__access__LoginBody,title=LoginBody"`
	Login string   `json:"login" api:"null,max=254"`
	Code  string   `json:"code" api:"required,max=160"`
}

type ceremonyBody struct {
	_          struct{}           `api:"name=CeremonyBody"`
	Ceremony   string             `json:"ceremony" api:"required,max=64"`
	Credential webauthnCredential `json:"credential" api:"required,type=@credentialObject"`
}

type passkeyOptionsBody struct {
	_     struct{} `api:"name=OptionsBody"`
	Code  string   `json:"code" api:"required,max=160"`
	Label string   `json:"label" api:"null,max=200"`
}

type passkeyCodeBody struct {
	_    struct{} `api:"name=agora__v3__ui__passkeys__CodeBody,title=CodeBody"`
	Code string   `json:"code" api:"required,max=160"`
}

type setupBody struct {
	_                struct{} `api:"name=SetupBody"`
	Login            string   `json:"login" api:"required,max=63,min=2"`
	Email            string   `json:"email" api:"required,max=254,min=3"`
	DisplayName      string   `json:"display_name" api:"null,max=100"`
	OrganizationName string   `json:"organization_name" api:"null,max=100"`
	PersonalCode     string   `json:"personal_code" api:"required,max=160"`
}

type feedbackPatchBody struct {
	_          struct{} `api:"name=FeedbackPatchIn,optional"`
	Status     *string  `json:"status" api:"null,enum=open|triaged|resolved|wontfix"`
	TriageNote *string  `json:"triage_note" api:"null"`
}
