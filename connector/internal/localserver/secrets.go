package localserver

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"odea/connector/internal/machine"
)

const (
	SecretsFormat      = 1
	DefaultSecretKeyID = "v1"
	secretRandomBytes  = 32
	secretHexLength    = secretRandomBytes * 2
)

type ServerSecrets struct {
	Format          int    `json:"format"`
	PGAdminPassword string `json:"pg_admin_password"`
	PGAppPassword   string `json:"pg_app_password"`
	SecretKey       string `json:"secret_key"`
	SecretKeyID     string `json:"secret_key_id"`
}

func GenerateServerSecrets(randReader io.Reader) (ServerSecrets, error) {
	source := randReader
	if source == nil {
		source = rand.Reader
	}
	adminPass, err := randomHex256(source)
	if err != nil {
		return ServerSecrets{}, fmt.Errorf("generate pg_admin_password: %w", err)
	}
	appPass, err := randomHex256(source)
	if err != nil {
		return ServerSecrets{}, fmt.Errorf("generate pg_app_password: %w", err)
	}
	secretKey, err := randomHex256(source)
	if err != nil {
		return ServerSecrets{}, fmt.Errorf("generate secret_key: %w", err)
	}
	return ServerSecrets{
		Format:          SecretsFormat,
		PGAdminPassword: adminPass,
		PGAppPassword:   appPass,
		SecretKey:       secretKey,
		SecretKeyID:     DefaultSecretKeyID,
	}, nil
}

func randomHex256(source io.Reader) (string, error) {
	buf := make([]byte, secretRandomBytes)
	if _, err := io.ReadFull(source, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func validateSecrets(sec ServerSecrets) error {
	if sec.Format != SecretsFormat {
		return fmt.Errorf("unsupported secrets format %d", sec.Format)
	}
	if !isHexString(sec.PGAdminPassword, secretHexLength) {
		return errors.New("invalid pg_admin_password in secrets.json")
	}
	if !isHexString(sec.PGAppPassword, secretHexLength) {
		return errors.New("invalid pg_app_password in secrets.json")
	}
	if !isHexString(sec.SecretKey, secretHexLength) {
		return errors.New("invalid secret_key in secrets.json")
	}
	if sec.SecretKeyID == "" {
		return errors.New("missing secret_key_id in secrets.json")
	}
	return nil
}

func isHexString(value string, wantLen int) bool {
	if len(value) != wantLen {
		return false
	}
	for idx := 0; idx < len(value); idx++ {
		char := value[idx]
		isDigit := char >= '0' && char <= '9'
		isLowerHex := char >= 'a' && char <= 'f'
		if !isDigit && !isLowerHex {
			return false
		}
	}
	return true
}

func LoadServerSecrets(path string) (ServerSecrets, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ServerSecrets{}, err
	}
	var sec ServerSecrets
	if err := json.Unmarshal(raw, &sec); err != nil {
		return ServerSecrets{}, fmt.Errorf("decode %s: %w", path, err)
	}
	if err := validateSecrets(sec); err != nil {
		return ServerSecrets{}, err
	}
	return sec, nil
}

func SaveServerSecrets(path string, sec ServerSecrets) error {
	if sec.Format == 0 {
		sec.Format = SecretsFormat
	}
	if sec.SecretKeyID == "" {
		sec.SecretKeyID = DefaultSecretKeyID
	}
	if err := validateSecrets(sec); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(sec, "", "  ")
	if err != nil {
		return fmt.Errorf("encode secrets: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := machine.WriteAtomic(path, encoded, 0o600); err != nil {
		return err
	}
	return machine.ProtectDir(filepath.Dir(path))
}
