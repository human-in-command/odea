package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

const onboardingManifestFormat = 1

var (
	onboardingAllowedTargets = map[string]bool{
		"linux-amd64":   true,
		"linux-arm64":   true,
		"darwin-amd64":  true,
		"darwin-arm64":  true,
		"windows-amd64": true,
		"windows-arm64": true,
	}
	onboardingVersionRe = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-[0-9A-Za-z][0-9A-Za-z.]{0,30})?$`)
	onboardingSHA256Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	onboardingMachineRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	onboardingBaseURLRe = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)
)

// OnboardingManifest is the validated in-memory representation of a published
// connector release manifest read from disk.
type OnboardingManifest struct {
	Format      int
	Version     string
	PublishedAt string
	KeyID       string
	PublicKey   string
	Machines    []string
	Targets     map[string]onboardingTarget
}

type onboardingTarget struct {
	File      string
	SHA256    string
	Size      int64
	Signature string
}

type errInvalidManifest struct {
	reason string
}

func (e errInvalidManifest) Error() string { return e.reason }

func (h *handler) registerOnboardingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/onboarding/agora/versions", h.handleOnboardingVersions)
	// A connector's self-update never breaks (ADR 0001): the address and the
	// field names of connectors older than /api/v3. Nothing else of /v2 is served.
	mux.HandleFunc("GET /v2/onboarding/agora/versions", h.handleFormerOnboardingVersions)
	mux.HandleFunc("GET /api/v3/onboarding/odea/downloads/{filename}", h.handleOnboardingDownloadByFilename)
	mux.HandleFunc("GET /api/v3/onboarding/odea/{version}/{target}", h.handleOnboardingBinary)
	mux.HandleFunc("GET /api/v3/installer", h.handleInstallerScript)
}

func onboardingTargetFilenameWithPrefix(prefix, target string) string {
	if strings.HasPrefix(target, "windows-") {
		return prefix + target + ".exe"
	}
	return prefix + target
}

func firstForwardedValue(raw string) string {
	v := strings.TrimSpace(raw)
	if first, _, ok := strings.Cut(v, ","); ok {
		return strings.TrimSpace(first)
	}
	return v
}

func onboardingFallbackBase(r *http.Request) string {
	if r != nil && r.TLS != nil {
		return "https://localhost"
	}
	if httpx.IsTrustedProxyPeer(r) && strings.EqualFold(firstForwardedValue(r.Header.Get("X-Forwarded-Proto")), "https") {
		return "https://localhost"
	}
	return "http://localhost"
}

func resolveOnboardingBaseURL(publicURL string, r *http.Request) (string, error) {
	if origin, ok := domain.PublicOrigin(publicURL); ok && !strings.ContainsAny(origin, "'\"<>\\") {
		return html.EscapeString(origin), nil
	}
	scheme := "http"
	if r != nil && r.TLS != nil {
		scheme = "https"
	}
	host := ""
	if r != nil {
		host = strings.TrimSpace(r.Host)
	}
	if httpx.IsTrustedProxyPeer(r) {
		xfp := firstForwardedValue(r.Header.Get("X-Forwarded-Proto"))
		if strings.EqualFold(xfp, "https") {
			scheme = "https"
		} else if strings.EqualFold(xfp, "http") {
			scheme = "http"
		}
		if xfh := firstForwardedValue(r.Header.Get("X-Forwarded-Host")); xfh != "" {
			host = xfh
		}
	}
	base := strings.TrimRight(scheme+"://"+host, "/")
	if !onboardingBaseURLRe.MatchString(base) {
		return "", domain.NewRefusal(
			http.StatusBadRequest,
			apiv3.CodeUnreadableAddress,
			"The instance address cannot be used in a script.",
			"Reach Odea by its hostname or IP address, e.g. https://odea.example.com or http://localhost:7820.",
		)
	}
	return html.EscapeString(base), nil
}

func (h *handler) onboardingBaseURL(r *http.Request) (string, error) {
	return resolveOnboardingBaseURL(h.deps.PublicURL, r)
}

// ReadOnboardingManifestFromDir loads and validates manifest.json or manifeste.json from dir.
func ReadOnboardingManifestFromDir(dir string) (*OnboardingManifest, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	for _, name := range []string{"manifeste.json", "manifest.json"} {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, errInvalidManifest{reason: fmt.Sprintf("%s unreadable", name)}
		}
		if info.IsDir() {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, errInvalidManifest{reason: fmt.Sprintf("%s unreadable", name)}
		}
		return parseAndValidateManifest(raw)
	}
	return nil, nil
}

func parseManifestPublicKey(doc map[string]json.RawMessage) (string, error) {
	rawPK, exists := firstPresent(doc, "public_key", "cle_publique")
	if !exists || string(rawPK) == "null" {
		return "", nil
	}
	var pkStr string
	unmarshalErr := json.Unmarshal(rawPK, &pkStr)
	pkStr = strings.TrimSpace(pkStr)
	if unmarshalErr != nil || pkStr == "" {
		return "", errInvalidManifest{reason: "public_key must be non-empty base64"}
	}
	decoded, err := base64.StdEncoding.DecodeString(pkStr)
	if err != nil {
		return "", errInvalidManifest{reason: "public_key is invalid base64"}
	}
	if len(decoded) != 32 {
		return "", errInvalidManifest{reason: "public_key must decode to 32 bytes"}
	}
	return pkStr, nil
}

func parseManifestMachines(doc map[string]json.RawMessage) ([]string, error) {
	rawMachines, exists := doc["machines"]
	if !exists || string(rawMachines) == "null" {
		return nil, nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal(rawMachines, &list); err != nil || len(list) == 0 {
		return nil, errInvalidManifest{reason: "machines must be a non-empty list of machine names"}
	}
	machines := make([]string, 0, len(list))
	for _, item := range list {
		var name string
		if err := json.Unmarshal(item, &name); err != nil || !onboardingMachineRe.MatchString(name) {
			return nil, errInvalidManifest{reason: "machines must contain valid machine names"}
		}
		machines = append(machines, name)
	}
	return machines, nil
}

func parseManifestTargets(doc map[string]json.RawMessage) (map[string]onboardingTarget, error) {
	rawTargetsVal, _ := firstPresent(doc, "targets", "cibles")
	var rawTargets map[string]json.RawMessage
	if err := json.Unmarshal(rawTargetsVal, &rawTargets); err != nil || len(rawTargets) == 0 {
		return nil, errInvalidManifest{reason: "targets must contain at least one entry"}
	}
	targets := make(map[string]onboardingTarget, len(rawTargets))
	for targetName, rawEntry := range rawTargets {
		if !onboardingAllowedTargets[targetName] {
			return nil, errInvalidManifest{reason: fmt.Sprintf("unknown target %q", targetName)}
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(rawEntry, &entry); err != nil || entry == nil {
			return nil, errInvalidManifest{reason: fmt.Sprintf("target %s must be an object", targetName)}
		}
		fileName := firstString(entry, "file", "fichier")
		sha := firstString(entry, "sha256")
		sig := firstString(entry, "signature")
		sizeVal, sizeOK := asInt64(firstValue(entry, "size", "taille"))
		if (fileName != onboardingTargetFilenameWithPrefix("odea-", targetName) && fileName != onboardingTargetFilenameWithPrefix("agora-", targetName)) ||
			!onboardingSHA256Re.MatchString(sha) ||
			!sizeOK || sizeVal <= 0 ||
			sig == "" {
			return nil, errInvalidManifest{reason: fmt.Sprintf("target %s requires valid file, sha256, size, and signature", targetName)}
		}
		targets[targetName] = onboardingTarget{
			File:      fileName,
			SHA256:    sha,
			Size:      sizeVal,
			Signature: sig,
		}
	}
	return targets, nil
}

func parseAndValidateManifest(raw []byte) (*OnboardingManifest, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, errInvalidManifest{reason: "manifest JSON is unreadable"}
	}

	formatVal, ok := asInt64(doc["format"])
	if !ok || formatVal != onboardingManifestFormat {
		return nil, errInvalidManifest{reason: fmt.Sprintf("format %d expected", onboardingManifestFormat)}
	}

	var version string
	if rawVersion, exists := doc["version"]; exists {
		_ = json.Unmarshal(rawVersion, &version)
	}
	if !onboardingVersionRe.MatchString(version) {
		return nil, errInvalidManifest{reason: fmt.Sprintf("invalid version %q", version)}
	}

	publishedAt := firstString(doc, "published_at", "publie_le")
	keyID := firstString(doc, "key_id", "cle")
	if publishedAt == "" || keyID == "" {
		return nil, errInvalidManifest{reason: "published_at and key_id are required"}
	}

	publicKey, err := parseManifestPublicKey(doc)
	if err != nil {
		return nil, err
	}
	machines, err := parseManifestMachines(doc)
	if err != nil {
		return nil, err
	}
	targets, err := parseManifestTargets(doc)
	if err != nil {
		return nil, err
	}

	return &OnboardingManifest{
		Format:      int(formatVal),
		Version:     version,
		PublishedAt: publishedAt,
		KeyID:       keyID,
		PublicKey:   publicKey,
		Machines:    machines,
		Targets:     targets,
	}, nil
}

func firstPresent(m map[string]json.RawMessage, keys ...string) (json.RawMessage, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return v, true
		}
	}
	return nil, false
}

func firstValue(m map[string]json.RawMessage, keys ...string) json.RawMessage {
	v, _ := firstPresent(m, keys...)
	return v
}

func firstString(m map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && s != "" {
			return s
		}
	}
	return ""
}

func asInt64(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, false
	}
	i := int64(f)
	if float64(i) != f {
		return 0, false
	}
	return i, true
}

func (h *handler) currentOnboardingManifest() (*OnboardingManifest, error) {
	m, err := ReadOnboardingManifestFromDir(h.deps.BinariesDir)
	if err != nil {
		return nil, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeInvalidManifest,
			fmt.Sprintf("The published manifest is invalid: %s.", err.Error()),
			"Republish the connector binaries with the release publisher tool.",
		)
	}
	return m, nil
}

// publishedManifest returns the published manifest and the base address of the
// request, or writes the refusal and returns false.
func (h *handler) publishedManifest(w http.ResponseWriter, r *http.Request) (*OnboardingManifest, string, bool) {
	m, err := h.currentOnboardingManifest()
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return nil, "", false
	}
	if m == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(
			apiv3.CodeNoVersion,
			"No host client version is published.",
			"Publish connector binaries and configure ODEA_BINARIES_DIR.",
		))
		return nil, "", false
	}
	base, err := h.onboardingBaseURL(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return nil, "", false
	}
	return m, base, true
}

func onboardingBinaryURL(base, version, target string) string {
	return fmt.Sprintf("%s/api/v3/onboarding/odea/%s/%s", base, version, target)
}

// otherMachines stands for the machines a version is published for first, in the
// manifest of a reader that is not one of them. It is no machine name a release
// can be published for (onboardingMachineRe): a connector of any version reads
// that this one is not for it yet, and waits.
const otherMachines = "other machines"

func isPublicOrigin(ip string) bool { return authapp.ClassifyOrigin(ip) == "public" }

func extractCredentials(r *http.Request) authports.AuthCredentials {
	c := httpx.ExtractCredentials(r, isPublicOrigin)
	return authports.NewAuthCredentials(string(c.MachineToken), c.SessionRef, string(c.InterfaceCookie),
		c.HasInterfaceHdr, string(c.GatewayToken), c.RemoteIP, c.UserAgent)
}

// manifestMachines returns the `machines` field of the manifest as this reader
// sees it: nothing when the version is open to every machine, its own name when
// it is one of the first machines, otherMachines for everyone else. A token that
// is not accepted never refuses the manifest: it is a connector's way back.
func (h *handler) manifestMachines(r *http.Request, m *OnboardingManifest) []string {
	if len(m.Machines) == 0 {
		return nil
	}
	if h.deps.Auth != nil {
		actor, err := h.deps.Auth.ResolveActor(r.Context(), extractCredentials(r))
		if err == nil && actor.MachineName != "" && slices.Contains(m.Machines, actor.MachineName) {
			return []string{actor.MachineName}
		}
	}
	return []string{otherMachines}
}

func (h *handler) handleOnboardingVersions(w http.ResponseWriter, r *http.Request) {
	m, base, ok := h.publishedManifest(w, r)
	if !ok {
		return
	}
	targets := make(map[string]apiv3.OnboardingTarget, len(m.Targets))
	for targetName, t := range m.Targets {
		targets[targetName] = apiv3.OnboardingTarget{
			URL:       onboardingBinaryURL(base, m.Version, targetName),
			SHA256:    t.SHA256,
			Size:      t.Size,
			Signature: t.Signature,
		}
	}

	resp := apiv3.OnboardingVersions{
		Format:      m.Format,
		Version:     m.Version,
		PublishedAt: m.PublishedAt,
		KeyID:       m.KeyID,
		Targets:     targets,
	}
	if m.PublicKey != "" {
		resp.PublicKey = &m.PublicKey
	}
	if machines := h.manifestMachines(r, m); len(machines) > 0 {
		resp.Machines = &machines
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

type onboardingFormerTargetJSON struct {
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	Taille    int64  `json:"taille"`
	Signature string `json:"signature"`
}

type onboardingFormerVersionsResponseJSON struct {
	Format   int                                   `json:"format"`
	Version  string                                `json:"version"`
	PublieLe string                                `json:"publie_le"`
	Cle      string                                `json:"cle"`
	Machines *[]string                             `json:"machines,omitempty"`
	Cibles   map[string]onboardingFormerTargetJSON `json:"cibles"`
}

// handleFormerOnboardingVersions serves the same manifest to a connector older
// than /api/v3, under the field names it reads. The signature, the digest and
// the binary are the same: the connector checks them as for any update.
func (h *handler) handleFormerOnboardingVersions(w http.ResponseWriter, r *http.Request) {
	m, base, ok := h.publishedManifest(w, r)
	if !ok {
		return
	}
	targets := make(map[string]onboardingFormerTargetJSON, len(m.Targets))
	for targetName, t := range m.Targets {
		targets[targetName] = onboardingFormerTargetJSON{
			URL:       onboardingBinaryURL(base, m.Version, targetName),
			SHA256:    t.SHA256,
			Taille:    t.Size,
			Signature: t.Signature,
		}
	}
	resp := onboardingFormerVersionsResponseJSON{
		Format:   m.Format,
		Version:  m.Version,
		PublieLe: m.PublishedAt,
		Cle:      m.KeyID,
		Cibles:   targets,
	}
	if machines := h.manifestMachines(r, m); len(machines) > 0 {
		resp.Machines = &machines
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *handler) handleInstallerScript(w http.ResponseWriter, r *http.Request) {
	osParam := strings.TrimSpace(r.URL.Query().Get("os"))
	if osParam == "" {
		osParam = "unix"
	}
	if osParam != "unix" && osParam != "windows" {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Unsupported installer target OS.",
			"Use os=unix or os=windows.",
			apiv3.FieldProblem{Name: "os", Problem: "must be unix or windows"},
		))
		return
	}
	base, err := h.onboardingBaseURL(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	m, _ := ReadOnboardingManifestFromDir(h.deps.BinariesDir)
	var script string
	if osParam == "windows" {
		script = renderWindowsInstallerScript(base, m)
	} else {
		script = renderUnixInstallerScript(base, m)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(script))
}
