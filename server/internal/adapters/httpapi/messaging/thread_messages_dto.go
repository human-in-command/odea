package messaging

import (
	"encoding/json"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// messageItemResponse is one message of a page of messages on the wire. Fields
// follow the sorted JSON names, the order the former map encoder used. The
// fields marked omitempty are absent unless the message has them.
type messageItemResponse struct {
	Attachment       *messageAttachmentResponse   `json:"attachment,omitempty"`
	Author           *httpx.AgentIdentityResponse `json:"author"`
	Automatic        *bool                        `json:"automatic,omitempty"`
	Carrier          bool                         `json:"carrier"`
	Confidences      []int                        `json:"confidences,omitempty"`
	Content          string                       `json:"content"`
	CreatedAt        string                       `json:"created_at"`
	Deleted          bool                         `json:"deleted"`
	DeletedAt        *string                      `json:"deleted_at"`
	DeletedBy        *string                      `json:"deleted_by"`
	DeletedReason    *string                      `json:"deleted_reason"`
	Delivery         *messageDeliveryResponse     `json:"delivery,omitempty"`
	Display          domain.MessageDisplay        `json:"display,omitempty"`
	Event            domain.MessageEvent          `json:"event,omitempty"`
	EventData        httpx.ServedEventData        `json:"event_data,omitempty"`
	Evidence         []messageEvidenceJSON        `json:"evidence"`
	External         *messageExternalResponse     `json:"external,omitempty"`
	Files            []messageFileResponse        `json:"files"`
	For              *httpx.AgentIdentityResponse `json:"for"`
	Hidden           bool                         `json:"hidden"`
	HiddenAt         *string                      `json:"hidden_at"`
	HiddenBy         *string                      `json:"hidden_by"`
	ID               int64                        `json:"id"`
	Kind             domain.MessageKind           `json:"kind"`
	Options          json.RawMessage              `json:"options"`
	Project          *int64                       `json:"project,omitempty"`
	Reactions        []httpx.ReactionGroupJSON    `json:"reactions"`
	Recommended      *int                         `json:"recommended"`
	RemovedAt        *string                      `json:"removed_at"`
	ReplyTo          *int64                       `json:"reply_to"`
	ReplyToDefaulted bool                         `json:"reply_to_defaulted"`
	ReplyToFile      *apiv3.ReplyFile             `json:"reply_to_file,omitempty"`
	Request          *messageRequestResponse      `json:"request"`
	Secret           *messageSecretResponse       `json:"secret,omitempty"`
	SecretLike       []string                     `json:"secret_like"`
	Stakes           apiv3.CardStakes             `json:"stakes,omitempty"`
	Summary          *string                      `json:"summary"`
	ThreadID         int64                        `json:"thread_id"`
	WithdrawnAt      *string                      `json:"withdrawn_at"`
}

type messageEvidenceJSON = apiv3.MessageEvidence

type messageAttachmentResponse = apiv3.MessageAttachment

type messageFileResponse = apiv3.MessagePageFile

// messageSecretResponse is the metadata of a secret entrusted in a message;
// never the plaintext.
type messageSecretResponse struct {
	ErasedAt   *string                   `json:"erased_at"`
	ExpiresAt  string                    `json:"expires_at"`
	Reason     *string                   `json:"reason"`
	Received   int                       `json:"received"`
	Recipients int                       `json:"recipients"`
	State      domain.MessageSecretState `json:"state"`
}

type messageDeliveryResponse = apiv3.MessageDelivery

type messageExternalResponse = apiv3.MessageExternal

type messageRequestResponse = apiv3.MessagePageRequest

// messagesPageResponse is a page of messages on the wire. delivery, refs and
// secrets are absent for a session; delivery is present even when empty.
type messagesPageResponse struct {
	Delivery     *map[string]messageDeliveryResponse  `json:"delivery,omitempty"`
	HasMore      bool                                 `json:"has_more"`
	Items        []messageItemResponse                `json:"items"`
	NextCursor   *string                              `json:"next_cursor"`
	Reactions    map[string][]httpx.ReactionGroupJSON `json:"reactions"`
	ReadsFrom    int64                                `json:"reads_from"`
	ReceivedUpto *int64                               `json:"received_upto"`
	Refs         *httpx.TextRefsResponse              `json:"refs,omitempty"`
	Secrets      map[string]messageSecretResponse     `json:"secrets,omitempty"`
	Total        int                                  `json:"total"`
}
