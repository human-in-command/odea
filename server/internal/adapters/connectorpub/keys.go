package connectorpub

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxPrivateKeyBytes = 64 << 10

type KeyInfo struct {
	PublicKeyBase64 string
	KeyID           string
}

func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])[:16]
}

func SignedMessage(version, target, sha256Hex string) []byte {
	return []byte(SignedHeader + "\n" + version + "\n" + target + "\n" + sha256Hex + "\n")
}

func ParsePublicKeyBase64(raw string) (ed25519.PublicKey, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(decoded) != ed25519.PublicKeySize {
		return nil, errors.New("invalid ed25519 public key (expected 32 base64 bytes)")
	}
	return ed25519.PublicKey(decoded), nil
}

func CreateKey(keyPath string) (KeyInfo, error) {
	trimmed := strings.TrimSpace(keyPath)
	if trimmed == "" {
		return KeyInfo{}, errors.New("key path is required")
	}
	if _, err := os.Lstat(trimmed); err == nil {
		return KeyInfo{}, fmt.Errorf("%s already exists: refusing to overwrite an existing signing key", trimmed)
	} else if !errors.Is(err, os.ErrNotExist) {
		return KeyInfo{}, fmt.Errorf("stat key path: %w", err)
	}

	parent := filepath.Dir(trimmed)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return KeyInfo{}, fmt.Errorf("create key directory: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(parent, 0o700); err != nil && !errors.Is(err, os.ErrPermission) {
			return KeyInfo{}, fmt.Errorf("chmod key directory: %w", err)
		}
	}

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return KeyInfo{}, fmt.Errorf("generate ed25519 key: %w", err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return KeyInfo{}, fmt.Errorf("marshal pkcs8 key: %w", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: pkcs8,
	})

	file, err := os.OpenFile(trimmed, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return KeyInfo{}, fmt.Errorf("create key file: %w", err)
	}
	if _, err := file.Write(pemBytes); err != nil {
		_ = file.Close()
		_ = os.Remove(trimmed)
		return KeyInfo{}, fmt.Errorf("write key file: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(trimmed)
		return KeyInfo{}, fmt.Errorf("sync key file: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(trimmed)
		return KeyInfo{}, fmt.Errorf("close key file: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(trimmed, 0o600); err != nil {
			_ = os.Remove(trimmed)
			return KeyInfo{}, fmt.Errorf("chmod key file: %w", err)
		}
	}

	return KeyInfo{
		PublicKeyBase64: base64.StdEncoding.EncodeToString(pub),
		KeyID:           KeyID(pub),
	}, nil
}

func LoadPrivateKey(keyPath string) (ed25519.PrivateKey, ed25519.PublicKey, error) {
	trimmed := strings.TrimSpace(keyPath)
	if trimmed == "" {
		return nil, nil, errors.New("key path is required")
	}
	lstatInfo, err := os.Lstat(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("private key not found: %s", trimmed)
		}
		return nil, nil, fmt.Errorf("stat private key: %w", err)
	}
	if lstatInfo.Mode()&os.ModeSymlink != 0 {
		return nil, nil, fmt.Errorf("private key must not be a symlink: %s", trimmed)
	}
	file, err := os.Open(trimmed)
	if err != nil {
		return nil, nil, fmt.Errorf("open private key: %w", err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("stat open private key: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("private key is not a regular file: %s", trimmed)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm&0o077 != 0 {
			return nil, nil, fmt.Errorf("%s is readable by others (mode %o): chmod 600", trimmed, perm)
		}
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxPrivateKeyBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read private key: %w", err)
	}
	if len(raw) > maxPrivateKeyBytes {
		return nil, nil, fmt.Errorf("private key exceeds maximum size: %s", trimmed)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, nil, fmt.Errorf("%s does not contain a PEM block", trimmed)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse pkcs8 private key: %w", err)
	}
	priv, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, nil, fmt.Errorf("%s is not an ed25519 private key", trimmed)
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok || len(pub) != ed25519.PublicKeySize {
		return nil, nil, fmt.Errorf("%s has invalid ed25519 public key", trimmed)
	}
	return priv, pub, nil
}

func PublicKeyFromFile(keyPath string) (KeyInfo, error) {
	_, pub, err := LoadPrivateKey(keyPath)
	if err != nil {
		return KeyInfo{}, err
	}
	return KeyInfo{
		PublicKeyBase64: base64.StdEncoding.EncodeToString(pub),
		KeyID:           KeyID(pub),
	}, nil
}
