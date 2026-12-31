package orchestration

import (
	"encoding/json"

	"odea/shared/apiv3"
)

// The bodies of the connector's inventory routes that are not declared beside
// their handler.

type (
	capabilityMap      = map[string]capabilityShape
	stringMap          = map[string]string
	quotaReadCode      = apiv3.QuotaReadCode
	launchConsentShape = struct {
		Kind  apiv3.LaunchConsentKind  `json:"kind" api:"required,title=-"`
		State apiv3.LaunchConsentState `json:"state" api:"required,title=-"`
	}
)

// Named by tags only.
var (
	_ quotaReadCode
	_ launchConsentShape
	_ = []any{acceptedAccessShape{}, managedAccountModelsShape{}, repositoryShape{}, modelShape{}, staleShape{}, gapShape{}, connectorShape{}, machineShape{}}
)

type accountsBody struct {
	_            struct{}                   `api:"name=AccountsIn"`
	ToolAccounts []connectorToolAccountBody `json:"tool_accounts" api:"required,max=20"`
}

type quotasBody struct {
	Quotas []struct {
		Provider     string   `json:"provider"`
		AccountKey   string   `json:"account_key"`
		AccountLabel string   `json:"account_label"`
		Scope        string   `json:"scope"`
		WindowName   string   `json:"window_name"`
		Window       string   `json:"window"`
		Utilization  *float64 `json:"utilization"`
		ResetsAt     string   `json:"resets_at"`
		MeasuredAt   string   `json:"measured_at"`
		Source       string   `json:"source"`
		Reliability  string   `json:"reliability"`
	} `json:"quotas"`
}

type toolConnectionsBody struct {
	_               struct{}             `api:"name=ConnectionsIn,open"`
	ToolConnections []toolConnectionBody `json:"tool_connections" api:"required,max=20"`
}

type toolConnectionBody struct {
	_         struct{} `api:"name=ConnectionIn,open"`
	Tool      string   `json:"tool" api:"required,max=40,min=1"`
	State     string   `json:"state" api:"required,enum=connected|disconnected|unknown"`
	Since     string   `json:"since" api:"null,max=40"`
	ExpiresOn string   `json:"expires_on" api:"null,max=40"`
	Reconnect bool     `json:"reconnect" api:"null"`
	Reason    string   `json:"reason" api:"null,max=300"`
	Source    string   `json:"source" api:"null,max=200"`
	Pending   *int     `json:"pending" api:"max=100000.0,min=0.0"`
}

// The shapes below are the documented form of what the inventory routes read as
// raw JSON or store whole: tags name them, no code decodes into them.

type capabilityShape struct {
	_           struct{} `api:"name=CapabilityConnectorIn"`
	Via         string   `json:"via" api:"null,max=200"`
	Reliability string   `json:"reliability" api:"null,enum=official|observed|assumed"`
	Precision   string   `json:"precision" api:"null,max=200"`
	Modes       []string `json:"modes" api:"null,max=8"`
}

type repositoryShape struct {
	_         struct{} `api:"name=RepositoryIn"`
	Name      string   `json:"name" api:"required,max=100,min=1"`
	Path      string   `json:"path" api:"null,max=1024"`
	Source    string   `json:"source" api:"null,enum=configuration|session|root"`
	ToApprove bool     `json:"to_approve" api:"default=false"`
}

type modelShape struct {
	_       struct{} `api:"name=ModelIn"`
	ID      string   `json:"id" api:"required,max=100,min=1"`
	Label   string   `json:"label" api:"null,max=60,min=1"`
	Default bool     `json:"default" api:"default=false"`
	Window  *int     `json:"window" api:"max=100000000.0,min=1.0"`
}

type staleShape struct {
	_          struct{} `api:"name=StaleIn"`
	Kind       string   `json:"kind" api:"required,enum=skill|guide"`
	Path       string   `json:"path" api:"required,max=1000,min=1"`
	Repository string   `json:"repository" api:"null,max=1000"`
	Lines      []int    `json:"lines" api:"max=10,itemmin=1.0"`
	Reasons    []string `json:"reasons" api:"max=20,itemmax=60,itemmin=1"`
}

type acceptedAccessShape struct {
	_          struct{}                   `api:"name=AcceptedAccessIn"`
	Provider   string                     `json:"provider" api:"required,max=40,min=1"`
	AccessMode apiv3.AccessMode           `json:"access_mode" api:"required"`
	Delivery   apiv3.KeyDeliveryMechanism `json:"delivery" api:"required"`
}

type managedAccountModelsShape struct {
	_             struct{}          `api:"name=ManagedAccountModelsIn"`
	ToolAccountID int64             `json:"tool_account_id" api:"required"`
	Models        []json.RawMessage `json:"models" api:"required,items=string|@modelShape"`
}

type gapShape struct {
	_           struct{} `api:"name=GapIn"`
	Instruction string   `json:"instruction" api:"required,max=300,min=1"`
	Reading     string   `json:"reading" api:"required,max=300,min=1"`
	When        string   `json:"when" api:"required,enum=always|launched"`
}

type connectorShape struct {
	_           struct{} `api:"name=ConnectorIn"`
	Version     string   `json:"version" api:"null,max=20"`
	Fingerprint string   `json:"fingerprint" api:"null,max=20"`
}

type machineShape struct {
	_            struct{}      `api:"name=MachineDeclIn"`
	Present      capabilityMap `json:"present"`
	Missing      stringMap     `json:"missing"`
	MissingKinds stringMap     `json:"missing_kinds" api:"hidden"`
}
