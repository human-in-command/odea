package connectorpub

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

type Manifest struct {
	Format      int                    `json:"format"`
	Version     string                 `json:"version"`
	PublishedAt string                 `json:"publie_le"`
	KeyID       string                 `json:"cle"`
	PublicKey   string                 `json:"cle_publique,omitempty"`
	Machines    []string               `json:"machines,omitempty"`
	Targets     map[string]TargetEntry `json:"cibles"`
}

func ValidateManifest(manifest Manifest) error {
	if manifest.Format != ManifestFormat {
		return fmt.Errorf("manifest format %d expected", ManifestFormat)
	}
	if !IsValidVersion(manifest.Version) {
		return fmt.Errorf("invalid manifest version %q", manifest.Version)
	}
	if strings.TrimSpace(manifest.PublishedAt) == "" || strings.TrimSpace(manifest.KeyID) == "" {
		return errors.New("manifest published timestamp and key id are required")
	}
	if manifest.PublicKey != "" {
		parsedPub, err := ParsePublicKeyBase64(manifest.PublicKey)
		if err != nil {
			return fmt.Errorf("manifest public key: %w", err)
		}
		if KeyID(parsedPub) != manifest.KeyID {
			return fmt.Errorf("manifest public key id %s does not match key id %s", KeyID(parsedPub), manifest.KeyID)
		}
	}
	if manifest.Machines != nil && len(manifest.Machines) == 0 {
		return errors.New("manifest machines must be non-empty when present")
	}
	for _, machine := range manifest.Machines {
		if !IsValidMachineName(machine) {
			return fmt.Errorf("invalid machine name %q", machine)
		}
	}
	if len(manifest.Targets) == 0 {
		return errors.New("manifest requires at least one target")
	}
	for target, entry := range manifest.Targets {
		if err := validateManifestTarget(target, entry); err != nil {
			return err
		}
	}
	return nil
}

func validateManifestTarget(target string, entry TargetEntry) error {
	if !IsValidTarget(target) {
		return fmt.Errorf("unknown target %q", target)
	}
	if entry.File != TargetFilename(target) && entry.File != LegacyTargetFilename(target) {
		return fmt.Errorf("target %s has invalid filename %q", target, entry.File)
	}
	if !IsValidSHA256(entry.SHA256) || entry.Size <= 0 || strings.TrimSpace(entry.Signature) == "" {
		return fmt.Errorf("target %s requires valid sha256, size, and signature", target)
	}
	sigBytes, err := base64.StdEncoding.DecodeString(entry.Signature)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return fmt.Errorf("target %s has unreadable signature", target)
	}
	return nil
}

func EncodeManifest(manifest Manifest) ([]byte, error) {
	if err := ValidateManifest(manifest); err != nil {
		return nil, err
	}
	encoded, err := json.MarshalIndent(manifest, "", " ")
	if err != nil {
		return nil, fmt.Errorf("encode manifest: %w", err)
	}
	return append(encoded, '\n'), nil
}

func LoadManifestFile(filePath string) (Manifest, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("parse manifest %s: %w", filePath, err)
	}
	if err := ValidateManifest(manifest); err != nil {
		return Manifest{}, fmt.Errorf("invalid manifest %s: %w", filePath, err)
	}
	return manifest, nil
}
