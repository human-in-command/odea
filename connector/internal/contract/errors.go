package contract

import (
	"errors"
	"fmt"
	"time"

	"odea/shared/apiv3"
)

type ErrNotSupported struct{ What string }

func (e *ErrNotSupported) Error() string { return e.What + ": not supported on this platform" }

func NotSupported(what string) error { return &ErrNotSupported{What: what} }

func IsNotSupported(err error) bool {
	var e *ErrNotSupported
	return errors.As(err, &e)
}

// Kind tells apart a family of structurally identical refusals without a type each; errors.Is matches on Kind.
// An empty Kind is an ordinary refusal.
type Refusal struct {
	Reason string
	Kind   string
	// Sent as the action result's reason_code: the interface writes its own translated sentence from it.
	// Empty when the Reason is all there is.
	Code apiv3.RefusalCode
}

func (e *Refusal) Error() string { return e.Reason }

func (e *Refusal) Is(target error) bool {
	c, ok := target.(*Refusal)
	return ok && e.Kind != "" && e.Kind == c.Kind
}

type Failure struct {
	Reason       string
	RetryAfter   time.Duration
	Code         apiv3.QuotaReadCode
	Unauthorized bool
}

func (e *Failure) Error() string { return e.Reason }

func NewRefusal(format string, a ...any) error { return &Refusal{Reason: fmt.Sprintf(format, a...)} }

func NewCodedRefusal(code apiv3.RefusalCode, format string, a ...any) error {
	return &Refusal{Reason: fmt.Sprintf(format, a...), Code: code}
}

func NewFailure(format string, a ...any) error { return &Failure{Reason: fmt.Sprintf(format, a...)} }

// Matched by errors.Is on Kind "deja_livree", so adapters report it without depending on the exact text of the reason.
var AlreadyDeliveredRefusal = &Refusal{Kind: "deja_livree"}

func NewAlreadyDeliveredRefusal(reason string) error {
	return &Refusal{Reason: reason, Kind: "deja_livree"}
}

// Matched by Kind "project_not_approved", never by its text. The kind stays inside the connector and is never sent.
var ProjectNotApprovedRefusal = &Refusal{Kind: "project_not_approved"}

func NewProjectNotApprovedRefusal(reason string) error {
	return &Refusal{Reason: reason, Kind: "project_not_approved"}
}

// Matched by Kind "session_ended". Nothing is lost: the message was not taken and stays to deliver; say 'session ended', not a delivery failure.
var SessionEndedRefusal = &Refusal{Kind: "session_ended"}

func NewSessionEndedRefusal(reason string) error {
	return &Refusal{Reason: reason, Kind: "session_ended"}
}

var ProjectCommandsRefusal = &Refusal{Kind: "project_commands_not_approved"}

func NewProjectCommandsRefusal(reason string) error {
	return &Refusal{Reason: reason, Kind: ProjectCommandsRefusal.Kind, Code: apiv3.CodeProjectCommandsNotApproved}
}

func ProjectMCPFailure(folder string, err error) error {
	if errors.Is(err, ProjectCommandsRefusal) {
		return err
	}
	return NewRefusal("project MCP in %s: %v", folder, err)
}
