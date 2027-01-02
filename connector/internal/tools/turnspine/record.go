package turnspine

// Same JSON tags for every tool: a state file written by an older connector reads back identical.
// The accessors are nil-safe: a typed nil in an interface is not nil.

import (
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type Record struct {
	Key                   string                  `json:"key"`
	Job                   string                  `json:"job"`
	Folder                string                  `json:"folder"`
	Repository            string                  `json:"repository,omitempty"`
	Role                  string                  `json:"role,omitempty"`
	Provider              string                  `json:"provider,omitempty"`
	AccountKey            string                  `json:"account_key,omitempty"`
	AccountType           string                  `json:"account_type,omitempty"`
	ToolAccountID         int64                   `json:"tool_account_id,omitempty"`
	AccessMode            apiv3.AccessMode        `json:"access_mode,omitempty"`
	Payer                 apiv3.AllowancePayer    `json:"payer,omitempty"`
	CredentialCustody     apiv3.CredentialCustody `json:"credential_custody,omitempty"`
	CredentialFingerprint string                  `json:"credential_fingerprint,omitempty"`
	Model                 string                  `json:"model,omitempty"`
	TurnModel             string                  `json:"turn_model,omitempty"`
	ToolVersionMajor      string                  `json:"tool_version_major,omitempty"`
	Binary                string                  `json:"binary,omitempty"`
	SID                   int64                   `json:"session_id,omitempty"`
	Code                  string                  `json:"code,omitempty"`
	TurnSince             string                  `json:"turn_since,omitempty"`
	TurnEnd               string                  `json:"turn_end,omitempty"`
	Persisted             *Persisted              `json:"persisted_turn,omitempty"`
	ToAcknowledge         []string                `json:"to_acknowledge,omitempty"`
	LastTool              string                  `json:"last_tool,omitempty"`
	Terminated            bool                    `json:"terminated,omitempty"`
	Scopes                []string                `json:"scopes,omitempty"`

	FirstDone chan struct{} `json:"-"`

	turn          Turn
	awaitsFirst   bool
	firstSignaled bool
}

func NewRecord(key, job, folder, repository, role, model string) Record {
	return Record{
		Key: key, Job: job, Folder: folder, Repository: repository, Role: role, Model: model,
		FirstDone: make(chan struct{}),
	}
}

func (r *Record) SignalFirstDone() {
	if r == nil || r.FirstDone == nil || r.firstSignaled {
		return
	}
	r.firstSignaled = true
	close(r.FirstDone)
}

func (r *Record) SpineKey() string {
	if r == nil {
		return ""
	}
	if r.Key != "" {
		return r.Key
	}
	return r.Job
}

func (r *Record) SpineName() string {
	if r == nil {
		return ""
	}
	if r.Job != "" {
		return r.Job
	}
	return r.Key
}

func (r *Record) SpineTerminated() bool { return r == nil || r.Terminated }

func (r *Record) SetSpineTerminated(v bool) {
	if r == nil {
		return
	}
	r.Terminated = v
}

func (r *Record) SpineTurn() Turn {
	if r == nil {
		return nil
	}
	return r.turn
}

func (r *Record) SetSpineTurn(t Turn) {
	if r == nil {
		return
	}
	r.turn = t
}

func (r *Record) SpinePersisted() *Persisted {
	if r == nil {
		return nil
	}
	return r.Persisted
}

func (r *Record) SetSpinePersisted(p *Persisted) {
	if r == nil {
		return
	}
	r.Persisted = p
}

func (r *Record) SpineAwaitsFirst() bool { return r != nil && r.awaitsFirst }

func (r *Record) SetSpineAwaitsFirst(v bool) {
	if r == nil {
		return
	}
	r.awaitsFirst = v
}

func (r *Record) SetSpineTurnSince(s string) {
	if r == nil {
		return
	}
	r.TurnSince = s
}

func (r *Record) SetSpineTurnEnd(s string) {
	if r == nil {
		return
	}
	r.TurnEnd = s
}

func (r *Record) SpineTurnSince() string {
	if r == nil {
		return ""
	}
	return r.TurnSince
}

func (r *Record) SpineAcks() []string {
	if r == nil {
		return nil
	}
	return r.ToAcknowledge
}

func (r *Record) SetSpineAcks(ids []string) {
	if r == nil {
		return
	}
	r.ToAcknowledge = ids
}

func (r *Record) SpineScopes() []string {
	if r == nil {
		return nil
	}
	return r.Scopes
}

func (r *Record) SetSpineScopes(names []string) {
	if r == nil {
		return
	}
	r.Scopes = names
}

func (r *Record) SpineJob() string {
	if r == nil {
		return ""
	}
	return r.Job
}

func (r *Record) SpineFolder() string {
	if r == nil {
		return ""
	}
	return r.Folder
}

func (r *Record) SpineRepository() string {
	if r == nil {
		return ""
	}
	return r.Repository
}

func (r *Record) SpineRole() string {
	if r == nil {
		return ""
	}
	return r.Role
}

func (r *Record) SpineProvider() string {
	if r == nil {
		return ""
	}
	return r.Provider
}

func (r *Record) SetSpineProvider(p string) {
	if r == nil {
		return
	}
	r.Provider = p
}

func (r *Record) SpineAccountKey() string {
	if r == nil {
		return ""
	}
	return r.AccountKey
}

func (r *Record) SetSpineAccountKey(k string) {
	if r == nil {
		return
	}
	r.AccountKey = k
}

func (r *Record) SpineAccountType() string {
	if r == nil {
		return ""
	}
	return r.AccountType
}

func (r *Record) SetSpineAccountType(t string) {
	if r == nil {
		return
	}
	r.AccountType = t
}

func (r *Record) SpineToolAccountID() int64 {
	if r == nil {
		return 0
	}
	return r.ToolAccountID
}

func (r *Record) SpineAccess() contract.AccountAccess {
	if r == nil {
		return contract.AccountAccess{}
	}
	return contract.AccountAccess{
		ToolAccountID: r.ToolAccountID, Provider: r.Provider, AccountKey: r.AccountKey, AccountType: r.AccountType,
		AccessMode: r.AccessMode, Payer: r.Payer, CredentialCustody: r.CredentialCustody,
	}
}

func (r *Record) SetSpineAccess(access contract.AccountAccess) {
	if r == nil {
		return
	}
	r.ToolAccountID, r.AccessMode, r.Payer, r.CredentialCustody = access.ToolAccountID, access.AccessMode, access.Payer, access.CredentialCustody
}

func (r *Record) SpineCredentialFingerprint() string {
	if r == nil {
		return ""
	}
	return r.CredentialFingerprint
}

func (r *Record) SetSpineCredentialFingerprint(fingerprint string) {
	if r == nil {
		return
	}
	r.CredentialFingerprint = fingerprint
}

func (r *Record) SpineSID() int64 {
	if r == nil {
		return 0
	}
	return r.SID
}

func (r *Record) SetSpineSID(v int64) {
	if r == nil {
		return
	}
	r.SID = v
}

func (r *Record) SpineCode() string {
	if r == nil {
		return ""
	}
	return r.Code
}

func (r *Record) SetSpineCode(v string) {
	if r == nil {
		return
	}
	r.Code = v
}

func (r *Record) SpineLastTool() string {
	if r == nil {
		return ""
	}
	return r.LastTool
}

func (r *Record) SetSpineLastTool(v string) {
	if r == nil {
		return
	}
	r.LastTool = v
}

func (r *Record) SpineToolVersionMajor() string {
	if r == nil {
		return ""
	}
	return r.ToolVersionMajor
}

func (r *Record) SetSpineToolVersionMajor(v string) {
	if r == nil {
		return
	}
	r.ToolVersionMajor = v
}

func (r *Record) SpineBinary() string {
	if r == nil {
		return ""
	}
	return r.Binary
}

func (r *Record) SetSpineBinary(v string) {
	if r == nil {
		return
	}
	r.Binary = v
}

func NowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000000Z") }
