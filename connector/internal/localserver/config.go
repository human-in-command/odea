package localserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"odea/connector/internal/machine"
)

const (
	ConfigFormat     = 1
	DefaultPort      = 7820
	DefaultPGPort    = 54320
	DefaultDatabase  = "odea"
	DefaultAdminRole = "odea_admin"
	DefaultAppRole   = "odea_app"
)

type ServerConfig struct {
	Format         int    `json:"format"`
	ListenAddr     string `json:"listen_addr"`
	PGPort         int    `json:"pg_port"`
	PGDatabase     string `json:"pg_database"`
	PGAdminRole    string `json:"pg_admin_role"`
	PGAppRole      string `json:"pg_app_role"`
	OdeaVersion    string `json:"odea_version"`
	PGVersion      string `json:"pg_version"`
	PGReleaseTag   string `json:"pg_release_tag"`
	Target         string `json:"target"`
	ServiceEnabled bool   `json:"service_enabled"`
}

func LoopbackListenAddr(port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid port %d: expected 1..65535", port)
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), nil
}

func ValidateListenAddr(raw string) (string, int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", 0, errors.New("listen address is required")
	}
	host, portText, err := net.SplitHostPort(trimmed)
	if err != nil {
		return "", 0, fmt.Errorf("invalid listen address %q: %w", raw, err)
	}
	if !isLoopbackHost(host) {
		return "", 0, fmt.Errorf("listen address %q must bind to loopback (127.0.0.1 or ::1)", raw)
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("invalid port in listen address %q", raw)
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), port, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func LoadServerConfig(path string) (ServerConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ServerConfig{}, err
	}
	var cfg ServerConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ServerConfig{}, fmt.Errorf("decode %s: %w", path, err)
	}
	if cfg.Format != ConfigFormat {
		return ServerConfig{}, fmt.Errorf("unsupported config format %d in %s", cfg.Format, path)
	}
	canonicalListen, _, err := ValidateListenAddr(cfg.ListenAddr)
	if err != nil {
		return ServerConfig{}, err
	}
	cfg.ListenAddr = canonicalListen
	if cfg.PGDatabase == "" {
		cfg.PGDatabase = DefaultDatabase
	}
	if cfg.PGAdminRole == "" {
		cfg.PGAdminRole = DefaultAdminRole
	}
	if cfg.PGAppRole == "" {
		cfg.PGAppRole = DefaultAppRole
	}
	return cfg, nil
}

func SaveServerConfig(path string, cfg ServerConfig) error {
	if cfg.Format == 0 {
		cfg.Format = ConfigFormat
	}
	canonicalListen, _, err := ValidateListenAddr(cfg.ListenAddr)
	if err != nil {
		return err
	}
	cfg.ListenAddr = canonicalListen
	encoded, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := machine.WriteAtomic(path, encoded, 0o600); err != nil {
		return err
	}
	return machine.ProtectDir(filepath.Dir(path))
}
