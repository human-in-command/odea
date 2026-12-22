package apiv3

// The capabilities of a tool: what a connector declares, and the document the
// server keeps of it in the `capabilities` columns (machines, tool accounts,
// installations, sessions).

import (
	"encoding/json"
	"reflect"
	"strings"
)

// PresentCapability describes a supported capability in a declaration.
type PresentCapability struct {
	Via         string   `json:"via"`
	Reliability string   `json:"reliability"`
	Precision   string   `json:"precision,omitempty"`
	Modes       []string `json:"modes,omitempty"`
}

// CapabilityBlock is the present and missing capabilities of one declaration.
// The connector instantiates it with ordered maps, so that the order of the
// vocabulary is kept on the wire.
type CapabilityBlock[P, R any] struct {
	Present      P `json:"present"`
	Missing      R `json:"missing"`
	MissingKinds R `json:"missing_kinds,omitempty"`
}

// DeclaredModel is the described form of a model entry; a model with nothing
// to describe is declared as its bare identifier.
type DeclaredModel struct {
	ID      string `json:"id"`
	Label   string `json:"label,omitempty"`
	Default bool   `json:"default,omitempty"`
	Window  int    `json:"window,omitempty"`
}

// DeclaredRepository is a repository an installation found.
type DeclaredRepository struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Source    string `json:"source"`
	ToApprove bool   `json:"to_approve"`
}

// DeclaredGap is a deviation a tool adapter declares.
type DeclaredGap struct {
	Instruction string `json:"instruction"`
	Reading     string `json:"reading"`
	When        string `json:"when"`
}

// DeclaredStaleFile is an outdated file an installation found.
type DeclaredStaleFile struct {
	Kind       string   `json:"kind"`
	Path       string   `json:"path"`
	Repository *string  `json:"repository"`
	Lines      []int    `json:"lines"`
	Reasons    []string `json:"reasons"`
}

// DeclaredMissingCodes says by code why an account capability is missing.
type DeclaredMissingCodes struct {
	Quota string `json:"odea/account.quota.read,omitempty"`
}

// DeclaredTool is a tool of a machine's inventory.
type DeclaredTool struct {
	Tool          string  `json:"tool"`
	State         string  `json:"state"`
	Installed     bool    `json:"installed"`
	Version       *string `json:"version"`
	SourceVersion *string `json:"source_version"`
}

// DeclaredRoot is a candidate root of a machine's inventory.
type DeclaredRoot struct {
	Path  string `json:"path"`
	State string `json:"state"`
}

// DeclaredAccount is a detected account of a machine's inventory.
type DeclaredAccount struct {
	Provider         string `json:"provider"`
	Label            string `json:"label"`
	State            string `json:"state"`
	StableIdentifier bool   `json:"stable_identifier"`
}

// DeclaredInventory is what a connector found on its machine.
type DeclaredInventory struct {
	Tools        []DeclaredTool    `json:"tools"`
	Roots        []DeclaredRoot    `json:"roots"`
	ToolAccounts []DeclaredAccount `json:"tool_accounts"`
}

// DeclaredConnector identifies the connector binary.
type DeclaredConnector struct {
	Version     string `json:"version"`
	Fingerprint string `json:"fingerprint"`
}

// StoredInventory is the inventory as stored: its entries are read one by one,
// so that a malformed one does not lose the others.
type StoredInventory struct {
	Tools        []json.RawMessage `json:"tools"`
	Roots        []json.RawMessage `json:"roots"`
	ToolAccounts []json.RawMessage `json:"tool_accounts"`
}

// AccountMachine is what one machine declared of a tool account. The raw
// fields are forwarded to the screens as they were stored.
type AccountMachine struct {
	Key       string          `json:"key"`
	Tools     json.RawMessage `json:"tools"`
	State     string          `json:"state"`
	SeenAt    json.RawMessage `json:"seen_at"`
	Error     json.RawMessage `json:"error"`
	ErrorCode string          `json:"error_code"`
}

// StoredBackoff is a pause the server keeps on a tool account.
type StoredBackoff struct {
	N      int    `json:"n"`
	Until  string `json:"until"`
	Reason string `json:"reason"`
	Stated bool   `json:"stated"`
	At     string `json:"at"`
}

// Capabilities is the stored document. Every field is optional: each column
// holds the part that concerns its object.
type Capabilities struct {
	// Declaration block, with the reasons of absence.
	Present      map[string]json.RawMessage       `json:"present"`
	Missing      map[string]string                `json:"missing"`
	MissingKinds map[string]CapabilityAbsenceKind `json:"missing_kinds"`
	MissingCodes map[string]QuotaReadCode         `json:"missing_codes"`
	// Who declared it.
	Tool       string          `json:"tool"`
	Version    string          `json:"version"`
	DeclaredAt string          `json:"declared_at"`
	Contract   json.RawMessage `json:"contract"`
	// Nested declarations of a machine.
	Host    *Capabilities `json:"host"`
	Machine *Capabilities `json:"machine"`
	// Installation facts.
	LaunchConsent      *LaunchConsent    `json:"launch_consent"`
	State              ToolAccountState  `json:"state"`
	Synthetic          bool              `json:"synthetic"`
	CredentialMissing  bool              `json:"credential_missing"`
	Subscription       string            `json:"subscription"`
	Permission         string            `json:"permission"`
	Models             []json.RawMessage `json:"models"`
	Repositories       []json.RawMessage `json:"repositories"`
	RepositoriesDetail []json.RawMessage `json:"repositories_detail"`
	Stale              []json.RawMessage `json:"stale"`
	Gaps               []json.RawMessage `json:"gaps"`
	MCP                json.RawMessage   `json:"mcp"`
	// Machine facts.
	Connector              *DeclaredConnector `json:"connector"`
	Roots                  []json.RawMessage  `json:"roots"`
	Inventory              *StoredInventory   `json:"inventory"`
	LocalAllowedGlobalMCPs *[]string          `json:"local_allowed_global_mcps"`
	Scopes                 *MachineScopes     `json:"scopes"`
	// Tool account facts.
	Identifier    json.RawMessage            `json:"identifier"`
	ProviderLabel string                     `json:"provider_label"`
	Plan          string                     `json:"plan"`
	Main          string                     `json:"main"`
	Machines      map[string]json.RawMessage `json:"machines"`
	Backoff       *StoredBackoff             `json:"backoff"`
	ReadBackoff   *StoredBackoff             `json:"read_backoff"`
	Trial         *StoredBackoff             `json:"trial"`

	// ParallelAccounts: whether the tool runs several accounts at once on this
	// installation, as its connector declares it; nil when it does not say yet.
	ParallelAccounts *bool `json:"parallel_accounts"`
}

var capabilitiesKeys = jsonKeys(reflect.TypeOf(Capabilities{}))

func jsonKeys(t reflect.Type) map[string]bool {
	out := make(map[string]bool, t.NumField())
	for i := range t.NumField() {
		out[jsonName(t.Field(i))] = true
	}
	return out
}

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

// DecodeObject reads a stored JSON object into the struct v points to, and in
// the same way the structs its pointer fields hold. A key is read only under
// its exact name, where encoding/json would also take another letter case. A
// field of an unexpected type is left empty and the others are read. ok is
// false, and v untouched, when raw is not an object.
func DecodeObject(raw []byte, v any) (keys map[string]json.RawMessage, ok bool) {
	if json.Unmarshal(raw, &keys) != nil || keys == nil {
		return nil, false
	}
	target := reflect.ValueOf(v).Elem()
	for i := range target.NumField() {
		value, found := keys[jsonName(target.Type().Field(i))]
		if !found {
			continue
		}
		field := target.Field(i)
		if field.Kind() == reflect.Pointer && field.Type().Elem().Kind() == reflect.Struct {
			nested := reflect.New(field.Type().Elem())
			if _, object := DecodeObject(value, nested.Interface()); object {
				field.Set(nested)
			}
			continue
		}
		// The only errors are type mismatches, which leave the field empty.
		_ = json.Unmarshal(value, field.Addr().Interface())
	}
	return keys, true
}

// DecodeCapabilities reads a stored document; anything but a JSON object gives
// an empty one. unknown counts the keys of the document no field reads.
func DecodeCapabilities(raw []byte) (caps Capabilities, unknown int) {
	keys, _ := DecodeObject(raw, &caps)
	for k := range keys {
		if !capabilitiesKeys[k] {
			unknown++
		}
	}
	return caps, unknown
}

// StoredRepository is a repository entry of a stored document. ToApprove is the
// flag every connector declares (`to_approve`): the project is not approved on
// its machine.
type StoredRepository struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	ToApprove   bool   `json:"to_approve"`
	RequestedAt string `json:"requested_at"`
}

// DecodeStoredRepository reads a repository entry: an object, or a bare text
// whose meaning (name or path) is the reader's. An entry stored before the
// English keys carries `needs_approval` instead of `to_approve`, read only when
// `to_approve` is absent.
func DecodeStoredRepository(raw json.RawMessage) (repo StoredRepository, text string) {
	if json.Unmarshal(raw, &text) == nil {
		return StoredRepository{}, text
	}
	keys, _ := DecodeObject(raw, &repo)
	if _, declared := keys["to_approve"]; !declared {
		_ = json.Unmarshal(keys["needs_approval"], &repo.ToApprove)
	}
	return repo, ""
}

// RepositoryEntries returns every repository entry, detailed ones first.
func (c Capabilities) RepositoryEntries() []json.RawMessage {
	return append(append([]json.RawMessage(nil), c.RepositoriesDetail...), c.Repositories...)
}
