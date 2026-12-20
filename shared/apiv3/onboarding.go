package apiv3

// OnboardingTarget is one published binary of the update manifest served by
// GET /api/v3/onboarding/agora/versions. The connector verifies the signature,
// the digest and the size before it installs the binary.
//
// Read by connectors already installed: add fields, never change the type or
// the meaning of an existing one.
type OnboardingTarget struct {
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`
}

// OnboardingVersions is the update manifest served by
// GET /api/v3/onboarding/agora/versions. Machines lists the machines a version
// is staged for first; absent when the version is for everybody.
//
// Read by connectors already installed: add fields, never change the type or
// the meaning of an existing one.
type OnboardingVersions struct {
	Format      int                         `json:"format"`
	Version     string                      `json:"version"`
	PublishedAt string                      `json:"published_at"`
	KeyID       string                      `json:"key_id"`
	PublicKey   *string                     `json:"public_key,omitempty"`
	Machines    *[]string                   `json:"machines,omitempty"`
	Targets     map[string]OnboardingTarget `json:"targets"`
}
