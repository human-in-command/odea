package connectorpub

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type PublishOptions struct {
	Version    string
	KeyPath    string
	DestDir    string
	FromDir    string
	Machines   []string
	NotCurrent bool
	Partial    bool
	Now        time.Time
}

func Publish(opts PublishOptions) (Manifest, error) {
	if !IsValidVersion(opts.Version) {
		return Manifest{}, fmt.Errorf("unreadable version %q", opts.Version)
	}
	if strings.TrimSpace(opts.DestDir) == "" {
		return Manifest{}, errors.New("destination directory is required")
	}
	if strings.TrimSpace(opts.FromDir) == "" {
		return Manifest{}, errors.New("source directory is required")
	}
	priv, pub, err := LoadPrivateKey(opts.KeyPath)
	if err != nil {
		return Manifest{}, err
	}
	machines, err := sanitizeMachines(opts.Machines)
	if err != nil {
		return Manifest{}, err
	}
	found, err := discoverBinaries(opts.FromDir)
	if err != nil {
		return Manifest{}, err
	}

	finalDir := filepath.Join(opts.DestDir, opts.Version)
	if _, err := os.Stat(finalDir); err == nil {
		return Manifest{}, fmt.Errorf("%s already exists: a published version is never overwritten", finalDir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Manifest{}, fmt.Errorf("stat version directory: %w", err)
	}
	if err := checkMissingTargets(opts.DestDir, found, opts.Partial); err != nil {
		return Manifest{}, err
	}
	if err := os.MkdirAll(opts.DestDir, 0o755); err != nil {
		return Manifest{}, fmt.Errorf("create destination directory: %w", err)
	}

	stagingDir, err := os.MkdirTemp(opts.DestDir, "."+opts.Version+".")
	if err != nil {
		return Manifest{}, fmt.Errorf("create staging directory: %w", err)
	}
	cleanupStaging := true
	defer func() {
		if cleanupStaging {
			_ = os.RemoveAll(stagingDir)
		}
	}()
	if runtime.GOOS != "windows" {
		if err := os.Chmod(stagingDir, 0o755); err != nil {
			return Manifest{}, fmt.Errorf("chmod staging directory: %w", err)
		}
	}

	targets, err := signTargetsIntoStaging(opts.Version, priv, pub, found, stagingDir)
	if err != nil {
		return Manifest{}, err
	}
	publishedAt := opts.Now
	if publishedAt.IsZero() {
		publishedAt = time.Now().UTC()
	}
	manifest := Manifest{
		Format:      ManifestFormat,
		Version:     opts.Version,
		PublishedAt: publishedAt.UTC().Format("2006-01-02T15:04:05Z"),
		KeyID:       KeyID(pub),
		PublicKey:   base64.StdEncoding.EncodeToString(pub),
		Machines:    machines,
		Targets:     targets,
	}
	encoded, err := EncodeManifest(manifest)
	if err != nil {
		return Manifest{}, err
	}
	if err := writeAtomicFile(filepath.Join(stagingDir, ManifestFilename), encoded, 0o644); err != nil {
		return Manifest{}, err
	}
	if err := os.Rename(stagingDir, finalDir); err != nil {
		return Manifest{}, fmt.Errorf("publish version directory: %w", err)
	}
	cleanupStaging = false

	if !opts.NotCurrent {
		if err := writeAtomicFile(filepath.Join(opts.DestDir, ManifestFilename), encoded, 0o644); err != nil {
			return Manifest{}, err
		}
	}
	return manifest, nil
}

func Verify(destDir, version, keyPath, publicKeyB64 string) error {
	if !IsValidVersion(version) {
		return fmt.Errorf("unreadable version %q", version)
	}
	if strings.TrimSpace(destDir) == "" {
		return errors.New("destination directory is required")
	}
	manifest, err := LoadManifestFile(filepath.Join(destDir, version, ManifestFilename))
	if err != nil {
		return err
	}
	if manifest.Version != version {
		return fmt.Errorf("manifest version %q does not match requested %q", manifest.Version, version)
	}
	pub, err := resolveVerifyPublicKey(keyPath, publicKeyB64)
	if err != nil {
		return err
	}
	if manifest.KeyID != KeyID(pub) {
		return fmt.Errorf("manifest key id %s does not match key %s", manifest.KeyID, KeyID(pub))
	}
	if manifest.PublicKey != "" {
		manifestPub, err := ParsePublicKeyBase64(manifest.PublicKey)
		if err != nil {
			return fmt.Errorf("manifest public key: %w", err)
		}
		if !bytes.Equal(manifestPub, pub) {
			return fmt.Errorf("manifest public key does not match verification key %s", KeyID(pub))
		}
	}
	for target, entry := range manifest.Targets {
		binPath := filepath.Join(destDir, version, entry.File)
		size, digest, err := hashRegularFile(binPath)
		if err != nil {
			return fmt.Errorf("target %s binary: %w", target, err)
		}
		if size != entry.Size || digest != entry.SHA256 {
			return fmt.Errorf("target %s binary digest or size mismatch", target)
		}
		sigBytes, err := base64.StdEncoding.DecodeString(entry.Signature)
		if err != nil || len(sigBytes) != ed25519.SignatureSize {
			return fmt.Errorf("target %s unreadable signature", target)
		}
		if !ed25519.Verify(pub, SignedMessage(manifest.Version, target, entry.SHA256), sigBytes) {
			return fmt.Errorf("target %s invalid signature", target)
		}
	}
	return nil
}

func resolveVerifyPublicKey(keyPath, publicKeyB64 string) (ed25519.PublicKey, error) {
	if strings.TrimSpace(publicKeyB64) != "" {
		return ParsePublicKeyBase64(publicKeyB64)
	}
	_, pub, err := LoadPrivateKey(keyPath)
	return pub, err
}

func sanitizeMachines(raw []string) ([]string, error) {
	var cleaned []string
	seen := make(map[string]bool)
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if !IsValidMachineName(name) {
			return nil, fmt.Errorf("unreadable machine name %q", name)
		}
		if !seen[name] {
			seen[name] = true
			cleaned = append(cleaned, name)
		}
	}
	return cleaned, nil
}

func discoverBinaries(fromDir string) (map[string]string, error) {
	info, err := os.Stat(fromDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("no such source directory: %s", fromDir)
	}
	found := make(map[string]string)
	for _, target := range allowedTargets {
		candidate := filepath.Join(fromDir, TargetFilename(target))
		stat, statErr := os.Stat(candidate)
		if statErr == nil && stat.Mode().IsRegular() {
			found[target] = candidate
		}
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("no connector binaries found in %s", fromDir)
	}
	return found, nil
}

func checkMissingTargets(destDir string, found map[string]string, partial bool) error {
	servedPath := filepath.Join(destDir, ManifestFilename)
	if _, err := os.Stat(servedPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat served manifest: %w", err)
	}
	served, err := LoadManifestFile(servedPath)
	if err != nil {
		return fmt.Errorf("unreadable served manifest: %w", err)
	}
	var missing []string
	for target := range served.Targets {
		if _, ok := found[target]; !ok {
			missing = append(missing, target)
		}
	}
	if len(missing) == 0 || partial {
		return nil
	}
	sort.Strings(missing)
	return fmt.Errorf("target(s) from served version missing: %s (use --partial to force)", strings.Join(missing, ", "))
}

func signTargetsIntoStaging(version string, priv ed25519.PrivateKey, pub ed25519.PublicKey, found map[string]string, stagingDir string) (map[string]TargetEntry, error) {
	targets := make(map[string]TargetEntry, len(found))
	for _, target := range allowedTargets {
		srcPath, ok := found[target]
		if !ok {
			continue
		}
		fileName := TargetFilename(target)
		dstPath := filepath.Join(stagingDir, fileName)
		if err := copyBinaryFile(srcPath, dstPath); err != nil {
			return nil, fmt.Errorf("copy %s: %w", target, err)
		}
		size, digest, err := hashRegularFile(dstPath)
		if err != nil {
			return nil, fmt.Errorf("hash %s: %w", target, err)
		}
		if size <= 0 {
			return nil, fmt.Errorf("target %s binary is empty", target)
		}
		msg := SignedMessage(version, target, digest)
		sigBytes := ed25519.Sign(priv, msg)
		if !ed25519.Verify(pub, msg, sigBytes) {
			return nil, fmt.Errorf("target %s signature self-verification failed", target)
		}
		targets[target] = TargetEntry{
			File:      fileName,
			SHA256:    digest,
			Size:      size,
			Signature: base64.StdEncoding.EncodeToString(sigBytes),
		}
	}
	return targets, nil
}

func copyBinaryFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	dst, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Chmod(dstPath, 0o644)
	}
	return nil
}

func hashRegularFile(filePath string) (int64, string, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return 0, "", err
	}
	if !info.Mode().IsRegular() {
		return 0, "", fmt.Errorf("%s is not a regular file", filePath)
	}
	file, err := os.Open(filePath)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = file.Close() }()

	hasher := sha256.New()
	written, err := io.Copy(hasher, file)
	if err != nil {
		return 0, "", err
	}
	return written, hex.EncodeToString(hasher.Sum(nil)), nil
}

func writeAtomicFile(destPath string, data []byte, mode os.FileMode) error {
	parent := filepath.Dir(destPath)
	tmpFile, err := os.CreateTemp(parent, "."+filepath.Base(destPath)+".*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, mode); err != nil {
			_ = os.Remove(tmpPath)
			return fmt.Errorf("chmod temp file: %w", err)
		}
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace %s: %w", destPath, err)
	}
	return nil
}
