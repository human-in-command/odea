package apiv3

import (
	"encoding/json"
	"reflect"
	"strings"
)

// The actions a server queues for a machine, and their parameters. The server
// stores the JSON of one of these structs and the connector decodes the same
// struct, so a name is spelled once.
//
// Fields are in alphabetical order of their JSON names, the order the stored
// parameters have always been written in. A pointer field is absent when nil and
// written when it points to an empty value: queries test presence
// (`parameters ? 'machine_id'`).

// The actions a connector claims and executes; ActionLaunchConsentGive has its
// own file.
const (
	ActionSessionSpawn     = "odea/host.session.spawn"
	ActionSessionTerminate = "odea/session.terminate"
	ActionSessionEffortSet = "odea/session.effort.set"
	ActionHostFSBrowse     = "odea/host.fs.browse"
	ActionHostToolUpdate   = "odea/host.tool.update"
)

// MachineActionTypes is the closed list of the actions a server queues for a
// machine. A connector that meets another type answers that it does not support
// it.
func MachineActionTypes() []string {
	return []string{
		ActionSessionSpawn,
		ActionSessionTerminate,
		ActionSessionEffortSet,
		ActionHostFSBrowse,
		ActionLaunchConsentGive,
		ActionHostToolUpdate,
		ActionAccountCredentialProbe,
		ActionAccountCredentialEntrust,
	}
}

// The parameter names a query reads in `actions.parameters`. Each is a JSON name
// of one of the structs below.
const (
	ParamBrief            = "brief"
	ParamBriefMessageID   = "brief_message_id"
	ParamChoice           = "choice"
	ParamCreditSwitch     = "credit_switch"
	ParamHandoffID        = "handoff_id"
	ParamLevel            = "level"
	ParamLevelFallback    = "level_fallback"
	ParamMachineID        = "machine_id"
	ParamModel            = "model"
	ParamRank             = "rank"
	ParamReasoning        = "reasoning"
	ParamRole             = "role"
	ParamSessionID        = "session_id"
	ParamSessionKey       = "session_key"
	ParamTeamThread       = "team_thread"
	ParamOriginThreadID   = "origin_thread_id"
	ParamPromptCacheTTL   = "prompt_cache_ttl"
	ParamThreadID         = "thread_id"
	ParamTool             = "tool"
	ParamUnavailableCause = "unavailable_cause"
)

// SpawnParameters are the parameters of an ActionSessionSpawn, whoever queued
// it: a launch, the successor of a handoff, a credit switch or a retry.
type SpawnParameters struct {
	AccessMode        AccessMode           `json:"access_mode,omitempty"`
	AccountKey        string               `json:"account_key,omitempty"`
	AccountLabel      string               `json:"account_label,omitempty"`
	AccountType       string               `json:"account_type,omitempty"`
	ApprovedBy        int64                `json:"approved_by,omitempty"`
	AttachedDocs      []AttachedDocSummary `json:"attached_docs,omitempty"`
	AvailabilityID    int64                `json:"availability_id,omitempty"`
	Because           string               `json:"because,omitempty"`
	Brief             *string              `json:"brief,omitempty"`
	BriefMessageID    *int64               `json:"brief_message_id,omitempty"`
	Choice            *string              `json:"choice,omitempty"`
	CredentialCustody CredentialCustody    `json:"credential_custody,omitempty"`
	CreditSwitch      bool                 `json:"credit_switch,omitempty"`
	CWD               *string              `json:"cwd,omitempty"`
	FallbackCredit    bool                 `json:"fallback_credit,omitempty"`
	Folder            *string              `json:"folder,omitempty"`
	FromProvider      *string              `json:"from_provider,omitempty"`
	HandoffID         *int64               `json:"handoff_id,omitempty"`
	HandoffNoteLen    *int                 `json:"handoff_note_len,omitempty"`
	Instruction       *string              `json:"instruction,omitempty"`
	Isolation         string               `json:"isolation,omitempty"`
	Level             *string              `json:"level,omitempty"`
	LevelFallback     *LevelFallback       `json:"level_fallback,omitempty"`
	Machine           *string              `json:"machine,omitempty"`
	MachineID         *int64               `json:"machine_id,omitempty"`
	// Mode is the launch mode of a server from before modes were removed; no
	// server writes it now.
	Mode                 string               `json:"mode,omitempty"`
	Model                *string              `json:"model,omitempty"`
	Name                 *string              `json:"name,omitempty"`
	OriginThreadID       int64                `json:"origin_thread_id,omitempty"`
	OriginalBrief        string               `json:"original_brief,omitempty"`
	OriginalRole         string               `json:"original_role,omitempty"`
	Payer                AllowancePayer       `json:"payer,omitempty"`
	PredecessorID        *int64               `json:"predecessor_id,omitempty"`
	PredecessorSessionID *int64               `json:"predecessor_session_id,omitempty"`
	PromptCacheTTL       string               `json:"prompt_cache_ttl,omitempty"`
	PromptCacheOrigin    PromptCacheOrigin    `json:"prompt_cache_origin,omitempty"`
	Provider             string               `json:"provider,omitempty"`
	Rank                 *int                 `json:"rank,omitempty"`
	Reasoning            string               `json:"reasoning,omitempty"`
	Refusals             []LaunchRefusalEntry `json:"refusals,omitempty"`
	Repo                 *string              `json:"repo,omitempty"`
	Repository           *string              `json:"repository,omitempty"`
	Rescue               bool                 `json:"rescue,omitempty"`
	Role                 *string              `json:"role,omitempty"`
	Starter              bool                 `json:"starter,omitempty"`
	TaskContract         *TaskContract        `json:"task_contract,omitempty"`
	TeamThread           bool                 `json:"team_thread,omitempty"`
	ThreadID             *int64               `json:"thread_id,omitempty"`
	ThreadSubject        string               `json:"thread_subject,omitempty"`
	Tool                 string               `json:"tool"`
	ToolAccountID        int64                `json:"tool_account_id,omitempty"`
	Tried                []LaunchTriedAttempt `json:"tried,omitempty"`
	UnavailableCause     *string              `json:"unavailable_cause,omitempty"`
	Warning              string               `json:"warning,omitempty"`
}

// LaunchRefusalEntry is one subscription that refused a launch of a retry chain.
type LaunchRefusalEntry struct {
	Provider string `json:"provider"`
	Label    string `json:"label,omitempty"`
	Cause    string `json:"cause"`
}

// LaunchTriedAttempt is one account a retry chain already tried; an empty Model
// rules the whole account out.
type LaunchTriedAttempt struct {
	Account int64  `json:"account"`
	Model   string `json:"model,omitempty"`
}

// TerminateParameters are the parameters of an ActionSessionTerminate. An end
// the server settles alone (mode agora_seul) records the same struct.
type TerminateParameters struct {
	Code           string  `json:"code,omitempty"`
	Comment        string  `json:"comment,omitempty"`
	CWD            string  `json:"cwd,omitempty"`
	EndReason      string  `json:"end_reason,omitempty"`
	HandoffID      int64   `json:"handoff_id,omitempty"`
	Job            *string `json:"job,omitempty"`
	Launch         int64   `json:"launch,omitempty"`
	LaunchActionID int64   `json:"launch_action_id,omitempty"`
	MachineID      *int64  `json:"machine_id,omitempty"`
	Mode           string  `json:"mode,omitempty"`
	PID            int     `json:"pid,omitempty"`
	Reason         *string `json:"reason,omitempty"`
	SessionID      *int64  `json:"session_id,omitempty"`
	SessionKey     *string `json:"session_key,omitempty"`
	Tool           *string `json:"tool,omitempty"`
	Via            string  `json:"via,omitempty"`
	// WithoutSession: the launch has no session yet.
	WithoutSession bool `json:"without_session,omitempty"`
}

// EffortParameters are the parameters of an ActionSessionEffortSet.
type EffortParameters struct {
	MachineID  int64  `json:"machine_id"`
	Reasoning  string `json:"reasoning"`
	SessionID  int64  `json:"session_id"`
	SessionKey string `json:"session_key"`
	Tool       string `json:"tool"`
}

// BrowseParameters are the parameters of an ActionHostFSBrowse; a null path asks
// for the roots.
type BrowseParameters struct {
	Machine string  `json:"machine"`
	Path    *string `json:"path"`
	Reread  bool    `json:"reread"`
	Tool    string  `json:"tool"`
}

// ConsentParameters are the parameters of an ActionLaunchConsentGive.
type ConsentParameters struct {
	MachineID int64  `json:"machine_id"`
	Tool      string `json:"tool"`
}

// DecodeActionParameters reads stored parameters field by field: a field of
// another type is left empty and the others are kept, so an action queued by
// another version is still executed. It returns the values as received, for a
// message that quotes one.
func DecodeActionParameters[T any](raw []byte) (T, map[string]json.RawMessage) {
	var out T
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return out, nil
	}
	target := reflect.ValueOf(&out).Elem()
	for i := range target.NumField() {
		name, _, _ := strings.Cut(target.Type().Field(i).Tag.Get("json"), ",")
		value, ok := values[name]
		if !ok {
			continue
		}
		field := reflect.New(target.Field(i).Type())
		if json.Unmarshal(value, field.Interface()) == nil {
			target.Field(i).Set(field.Elem())
		}
	}
	return out, values
}
