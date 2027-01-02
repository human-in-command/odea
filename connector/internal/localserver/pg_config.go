package localserver

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

const pgUnixSocketProbeFile = ".s.PGSQL.5432"

type PostgresConfig struct {
	GOOS      string
	SocketDir string
	PGPort    int
	Database  string
	AdminRole string
	AppRole   string
}

func ValidateUnixSocketPath(socketDir, goos string) error {
	if goos == "windows" {
		return nil
	}
	probePath := filepath.Join(socketDir, pgUnixSocketProbeFile)
	limit := state.MaxSocket(goos)
	if len(probePath) >= limit {
		return fmt.Errorf("PostgreSQL Unix socket path %q (%d bytes) exceeds OS limit (%d bytes); use a shorter home directory", probePath, len(probePath), limit)
	}
	return nil
}

func RenderPGHBA(goos string) string {
	if goos == "windows" {
		return strings.Join([]string{
			"host    all             all             127.0.0.1/32            scram-sha-256",
			"host    all             all             ::1/128                 scram-sha-256",
			"",
		}, "\n")
	}
	return "local   all             all                                     scram-sha-256\n"
}

func RenderPostgresqlConf(goos, socketDir string, pgPort int) string {
	if goos == "windows" {
		return strings.Join([]string{
			"listen_addresses = '127.0.0.1'",
			"port = " + strconv.Itoa(pgPort),
			"password_encryption = 'scram-sha-256'",
			"jit = off",
			"logging_collector = off",
			"",
		}, "\n")
	}
	escapedSocket := strings.ReplaceAll(socketDir, "'", "''")
	return strings.Join([]string{
		"listen_addresses = ''",
		"unix_socket_directories = '" + escapedSocket + "'",
		"unix_socket_permissions = 0700",
		"password_encryption = 'scram-sha-256'",
		"jit = off",
		"logging_collector = off",
		"",
	}, "\n")
}

func isSafeSQLIdentifier(name string) bool {
	if len(name) == 0 || len(name) > 63 {
		return false
	}
	for idx := 0; idx < len(name); idx++ {
		char := name[idx]
		isLetter := char >= 'a' && char <= 'z'
		isDigit := char >= '0' && char <= '9'
		isUnder := char == '_'
		if idx == 0 && !isLetter && !isUnder {
			return false
		}
		if !isLetter && !isDigit && !isUnder {
			return false
		}
	}
	return true
}

func RenderBootstrapRoleSQL(appRole, appPassword, dbName string) (string, error) {
	if !isSafeSQLIdentifier(appRole) {
		return "", fmt.Errorf("invalid PostgreSQL role name %q", appRole)
	}
	if !isSafeSQLIdentifier(dbName) {
		return "", fmt.Errorf("invalid PostgreSQL database name %q", dbName)
	}
	if !isHexString(appPassword, secretHexLength) {
		return "", errors.New("invalid PostgreSQL app password format")
	}
	return fmt.Sprintf(`DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '%s') THEN
    CREATE ROLE %s WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION PASSWORD '%s';
  ELSE
    ALTER ROLE %s WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION PASSWORD '%s';
  END IF;
END
$$;
SELECT 'CREATE DATABASE %s OWNER %s ENCODING ''UTF8'''
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = '%s')\gexec
ALTER DATABASE %s OWNER TO %s;
`, appRole, appRole, appPassword, appRole, appPassword, dbName, appRole, dbName, dbName, appRole), nil
}

func RenderBootstrapExtensionSQL(appRole string) (string, error) {
	if !isSafeSQLIdentifier(appRole) {
		return "", fmt.Errorf("invalid PostgreSQL role name %q", appRole)
	}
	return fmt.Sprintf(`CREATE EXTENSION IF NOT EXISTS unaccent;
ALTER SCHEMA public OWNER TO %s;
GRANT ALL ON SCHEMA public TO %s;
`, appRole, appRole), nil
}

func BuildDatabaseURL(goos, socketDir string, pgPort int, dbName, appRole, appPassword string) string {
	userInfo := url.UserPassword(appRole, appPassword).String()
	if goos == "windows" {
		return fmt.Sprintf("postgres://%s@127.0.0.1:%d/%s?sslmode=disable", userInfo, pgPort, url.PathEscape(dbName))
	}
	return fmt.Sprintf("postgres://%s@/%s?host=%s", userInfo, url.PathEscape(dbName), url.QueryEscape(socketDir))
}

func BuildServerEnv(baseEnv []string, layout Layout, cfg ServerConfig, sec ServerSecrets) []string {
	cleaned := machine.StripServerSecrets(baseEnv)
	env := make([]string, 0, len(cleaned))
	for _, entry := range cleaned {
		key, _, _ := strings.Cut(entry, "=")
		if isManagedServerEnvKey(key) {
			continue
		}
		env = append(env, entry)
	}
	dbURL := BuildDatabaseURL(layout.GOOS, layout.PGSocketDir, cfg.PGPort, cfg.PGDatabase, cfg.PGAppRole, sec.PGAppPassword)
	managed := []string{
		"ODEA_LISTEN_ADDR=" + cfg.ListenAddr,
		"ODEA_PUBLIC_URL=http://" + cfg.ListenAddr,
		"ODEA_DATABASE_URL=" + dbURL,
		"ODEA_PROFILE=solo",
		"ODEA_MODE=all",
		"ODEA_AUTO_MIGRATE=true",
		"ODEA_ATTACHMENTS_DIR=" + layout.AttachmentsDir,
		"ODEA_STATIC_DIR=" + layout.WebDir,
		"ODEA_BINARIES_DIR=" + layout.BinariesDir,
		"ODEA_THUMBNAIL_CACHE_DIR=" + layout.ThumbnailsDir,
		"ODEA_SECRET_KEY=" + sec.SecretKey,
		"ODEA_SECRET_KEY_ID=" + sec.SecretKeyID,
		"ODEA_CONTENT_ENCRYPTION=on",
	}
	return append(env, managed...)
}

func isManagedServerEnvKey(key string) bool {
	managedKeys := []string{
		"ODEA_LISTEN_ADDR",
		"ODEA_LISTEN",
		"ODEA_PUBLIC_URL",
		"ODEA_DATABASE_URL",
		"ODEA_PROFILE",
		"ODEA_MODE",
		"ODEA_AUTO_MIGRATE",
		"ODEA_ATTACHMENTS_DIR",
		"ODEA_STATIC_DIR",
		"ODEA_BINARIES_DIR",
		"ODEA_THUMBNAIL_CACHE_DIR",
		"ODEA_SECRET_KEY",
		"ODEA_SECRET_KEY_ID",
		"ODEA_CONTENT_ENCRYPTION",
		"ODEA_S3_ENDPOINT",
		"ODEA_VALKEY_ADDR",
	}
	for _, name := range managedKeys {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}
