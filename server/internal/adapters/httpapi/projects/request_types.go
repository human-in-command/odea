package projects

import "encoding/json"

// The request bodies of this package: openapi.v3.yaml is written from them.

// driftDetails documents the free object a drift carries as `details`.
type driftDetails = map[string]json.RawMessage

var _ driftDetails

type repositoryCreateBody struct {
	_           struct{} `api:"name=RepositoryCreateIn" apiui:"name=UiRepositoryCreateIn"`
	DisplayName string   `json:"display_name" api:"required,max=200,min=1"`
	Remote      string   `json:"remote" api:"max=512,default="`
	Path        string   `json:"path" api:"max=1024,default="`
	Role        string   `json:"role" api:"max=1000,default="`
	Machine     string   `json:"machine" api:"max=100,default="`
	Status      string   `json:"status" api:"max=20,default=active"`
	Spaces      []string `json:"spaces" api:"null" apiui:"null"`
	AllSpaces   bool     `json:"all_spaces" api:"default=false" apiui:"default=false"`
}

type declareSameBody struct {
	_                  struct{} `api:"name=DeclareSameIn"`
	FirstRepositoryID  int64    `json:"first_repository_id" api:"required,min=1.0"`
	SecondRepositoryID int64    `json:"second_repository_id" api:"required,min=1.0"`
}

type disputeSheetBody struct {
	_      struct{} `api:"name=DisputeSheetIn"`
	Reason string   `json:"reason" api:"required,max=300,min=1"`
}

type serviceCreateBody struct {
	_              struct{} `api:"name=ServiceCreateIn"`
	RepositoryID   int64    `json:"repository_id" api:"required,min=1.0"`
	PublicName     string   `json:"public_name" api:"required,max=160,min=1"`
	Description    string   `json:"description" api:"max=4000,default="`
	AudienceKind   string   `json:"audience_kind" api:"required,max=20,min=1"`
	AudienceTarget string   `json:"audience_target" api:"max=200,default="`
}

type resolveAlertBody struct {
	_      struct{} `api:"name=ResolveAlertIn"`
	Action string   `json:"action" api:"required,max=20,min=1"`
	Reason string   `json:"reason" api:"max=300,default="`
}

type repositoryMandateBody struct {
	_          struct{} `api:"name=RepositoryMandateIn"`
	Scope      string   `json:"scope" api:"required,max=2000,min=1"`
	Exceptions string   `json:"exceptions" api:"max=4000,default="`
}

type restoreVersionBody struct {
	_      struct{} `api:"name=RestoreVersionIn"`
	Reason string   `json:"reason" api:"max=300,default="`
}

type servicePublishBody struct {
	_      struct{} `api:"name=ServicePublishIn"`
	Action string   `json:"action" api:"required,enum=withdraw"`
}

type threadSheetVisibilityBody struct {
	_      struct{} `api:"name=ThreadSheetVisibilityIn"`
	Action string   `json:"action" api:"required,max=20,min=1"`
}

type presenceBody struct {
	_         struct{} `api:"name=PresenceIn"`
	Path      string   `json:"path" api:"required,max=1024,min=1"`
	Role      string   `json:"role" api:"max=1000,default="`
	Confirmed bool     `json:"confirmed" api:"default=false"`
}

type measuredPresenceBody struct {
	_             struct{} `api:"name=MeasuredPresenceIn"`
	SystemdUnits  []string `json:"systemd_units"`
	Timers        []string `json:"timers"`
	K3sNamespaces []string `json:"k3s_namespaces" api:"title=K3S Namespaces"`
	Ports         []any    `json:"ports" api:"items=string|integer"`
	Domains       []string `json:"domains"`
	Path          string   `json:"path" api:"max=1024,default="`
	MeasuredAt    string   `json:"measured_at" api:"null,max=64"`
}

type serviceExposureBody struct {
	_            struct{} `api:"name=ServiceExposureIn"`
	Public       bool     `json:"public" api:"default=false"`
	AuthRequired bool     `json:"auth_required" api:"default=false"`
	BindScope    string   `json:"bind_scope" api:"max=32,default="`
	Endpoints    []string `json:"endpoints"`
	Notes        string   `json:"notes" api:"max=1000,default="`
	MeasuredAt   string   `json:"measured_at" api:"null,max=64"`
}

type repositoryKeysBody struct {
	_            struct{} `api:"name=RepositoryKeysIn"`
	CanonicalKey string   `json:"canonical_key" api:"required,max=512,min=1"`
	KeyAliases   []string `json:"key_aliases"`
}

type clientZDRBody struct {
	_         struct{} `api:"name=ClientZDRIn"`
	ClientZDR *bool    `json:"client_zdr" api:"required,nonnull"`
}

type noSupervisedBody struct {
	_            struct{} `api:"name=NoSupervisedIn"`
	NoSupervised *bool    `json:"no_supervised" api:"required,nonnull"`
}

type spaceLabelBody struct {
	Label string `json:"label"`
}

type projectSpacesBody struct {
	Spaces    []string `json:"spaces"`
	AllSpaces bool     `json:"all_spaces"`
}

type projectStatusBody struct {
	Status string `json:"status"`
}

type driftsPushBody struct {
	_       struct{}        `api:"name=DriftsPushIn"`
	Machine string          `json:"machine" api:"max=100,default="`
	Drifts  []driftItemBody `json:"drifts"`
}

type driftItemBody struct {
	_            struct{}        `api:"name=DriftItemIn"`
	RepositoryID *int64          `json:"repository_id" api:"min=1.0"`
	CanonicalKey string          `json:"canonical_key" api:"max=512,default="`
	DisplayName  string          `json:"display_name" api:"max=200,default="`
	Path         string          `json:"path" api:"max=1024,default="`
	Kind         string          `json:"kind" api:"required,max=40,min=1"`
	Subject      string          `json:"subject" api:"required,max=255,min=1"`
	Fingerprint  string          `json:"fingerprint" api:"max=255,default="`
	Summary      string          `json:"summary" api:"max=500,default="`
	Details      json.RawMessage `json:"details" api:"type=@driftDetails"`
	DetectedAt   string          `json:"detected_at" api:"null,max=64"`
}
