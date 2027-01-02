package localserver

import (
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/machine"
)

func TestPostgresHardenedConfigsAndSQL(t *testing.T) {
	unixHBA := RenderPGHBA("linux")
	if !strings.Contains(unixHBA, "scram-sha-256") || strings.Contains(unixHBA, "trust") || strings.Contains(unixHBA, "peer") || strings.Contains(unixHBA, "host ") {
		t.Fatalf("unexpected Unix pg_hba.conf:\n%s", unixHBA)
	}
	winHBA := RenderPGHBA("windows")
	if !strings.Contains(winHBA, "127.0.0.1/32") || !strings.Contains(winHBA, "scram-sha-256") || strings.Contains(winHBA, "sspi") || strings.Contains(winHBA, "0.0.0.0") {
		t.Fatalf("unexpected Windows pg_hba.conf:\n%s", winHBA)
	}

	unixConf := RenderPostgresqlConf("linux", "/home/example/.odea-server/run/pg", 0)
	for _, want := range []string{"listen_addresses = ''", "unix_socket_permissions = 0700", "password_encryption = 'scram-sha-256'", "jit = off"} {
		if !strings.Contains(unixConf, want) {
			t.Fatalf("Unix postgresql.conf missing %q:\n%s", want, unixConf)
		}
	}
	winConf := RenderPostgresqlConf("windows", "", 54320)
	for _, want := range []string{"listen_addresses = '127.0.0.1'", "port = 54320", "password_encryption = 'scram-sha-256'", "jit = off"} {
		if !strings.Contains(winConf, want) {
			t.Fatalf("Windows postgresql.conf missing %q:\n%s", want, winConf)
		}
	}

	if err := ValidateUnixSocketPath(strings.Repeat("/a", 60), "darwin"); err == nil {
		t.Fatal("expected refusal for overly long Unix socket path on darwin")
	}

	appPass := strings.Repeat("a", 64)
	roleSQL, err := RenderBootstrapRoleSQL("odea_app", appPass, "odea")
	if err != nil {
		t.Fatalf("RenderBootstrapRoleSQL: %v", err)
	}
	for _, want := range []string{"NOSUPERUSER", "NOCREATEDB", "NOCREATEROLE", "NOINHERIT", "NOREPLICATION"} {
		if !strings.Contains(roleSQL, want) {
			t.Fatalf("role SQL missing %q:\n%s", want, roleSQL)
		}
	}
	if _, err := RenderBootstrapRoleSQL("bad;role", appPass, "odea"); err == nil {
		t.Fatal("expected refusal for unsafe SQL role identifier")
	}

	extSQL, err := RenderBootstrapExtensionSQL("odea_app")
	if err != nil || !strings.Contains(extSQL, "CREATE EXTENSION IF NOT EXISTS unaccent") {
		t.Fatalf("unexpected extension SQL: %q (%v)", extSQL, err)
	}
}

func TestBuildServerEnvAndSecrets(t *testing.T) {
	sec, err := GenerateServerSecrets(nil)
	if err != nil {
		t.Fatalf("GenerateServerSecrets: %v", err)
	}
	if len(sec.PGAdminPassword) != 64 || len(sec.PGAppPassword) != 64 || len(sec.SecretKey) != 64 {
		t.Fatalf("unexpected secret lengths: %d %d %d", len(sec.PGAdminPassword), len(sec.PGAppPassword), len(sec.SecretKey))
	}
	if sec.PGAdminPassword == sec.PGAppPassword || sec.PGAppPassword == sec.SecretKey {
		t.Fatal("expected independent random secrets")
	}

	tmp := t.TempDir()
	secPath := filepath.Join(tmp, "secrets.json")
	if err := SaveServerSecrets(secPath, sec); err != nil {
		t.Fatalf("SaveServerSecrets: %v", err)
	}
	loaded, err := LoadServerSecrets(secPath)
	if err != nil || loaded != sec {
		t.Fatalf("LoadServerSecrets = (%+v, %v), want %+v", loaded, err, sec)
	}

	layout := NewLayout(tmp, "linux")
	cfg := ServerConfig{
		Format:      ConfigFormat,
		ListenAddr:  "127.0.0.1:7820",
		PGDatabase:  DefaultDatabase,
		PGAdminRole: DefaultAdminRole,
		PGAppRole:   DefaultAppRole,
	}
	baseEnv := []string{
		"PATH=/usr/bin",
		"ODEA_S3_ENDPOINT=http://old-minio:9000",
		"ODEA_S3_SECRET_KEY=leaked",
		"PGPASSWORD=leaked",
	}
	env := BuildServerEnv(baseEnv, layout, cfg, sec)
	joined := strings.Join(env, "\n")
	for _, want := range []string{
		"ODEA_LISTEN_ADDR=127.0.0.1:7820",
		"ODEA_PUBLIC_URL=http://127.0.0.1:7820",
		"ODEA_AUTO_MIGRATE=true",
		"ODEA_ATTACHMENTS_DIR=" + layout.AttachmentsDir,
		"ODEA_STATIC_DIR=" + layout.WebDir,
		"ODEA_BINARIES_DIR=" + layout.BinariesDir,
		"ODEA_THUMBNAIL_CACHE_DIR=" + layout.ThumbnailsDir,
		"ODEA_SECRET_KEY=" + sec.SecretKey,
		"ODEA_SECRET_KEY_ID=v1",
		"ODEA_CONTENT_ENCRYPTION=on",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("BuildServerEnv missing %q", want)
		}
	}
	for _, forbidden := range []string{"ODEA_S3_ENDPOINT=", "ODEA_S3_SECRET_KEY=", "PGPASSWORD="} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("BuildServerEnv leaked %q", forbidden)
		}
	}
}

func TestServiceTemplatesAcrossThreeOS(t *testing.T) {
	home := "/home/example"
	layout := NewLayout(filepath.Join(home, ".odea-server"), "linux")
	unit, err := RenderSystemdUnit(filepath.ToSlash(layout.ConnectorBinary), home, filepath.ToSlash(layout.Root))
	if err != nil {
		t.Fatalf("RenderSystemdUnit: %v", err)
	}
	for _, want := range []string{"Type=notify", "KillMode=mixed", "ExecStart=%h/.odea-server/bin/odea server run", "WantedBy=default.target"} {
		if !strings.Contains(unit, want) {
			t.Fatalf("systemd unit missing %q:\n%s", want, unit)
		}
	}
	if strings.Contains(unit, "ODEA_SECRET_KEY") || strings.Contains(unit, "ODEA_DATABASE_URL") {
		t.Fatal("systemd unit must not contain secrets")
	}

	macLayout := NewLayout("/Users/example/.odea-server", "darwin")
	plist := RenderLaunchdPlist(macLayout.ConnectorBinary, "/Users/example", macLayout)
	for _, want := range []string{MacOSLaunchdLabel, "<key>RunAtLoad</key><true/>", "<key>KeepAlive</key><true/>", "<string>server</string>", "<string>run</string>"} {
		if !strings.Contains(plist, want) {
			t.Fatalf("launchd plist missing %q:\n%s", want, plist)
		}
	}

	winLayout := NewLayout(`C:\Users\example\.odea-server`, "windows")
	taskXML, err := RenderWindowsTaskXML(winLayout.ConnectorBinary, "S-1-5-21-1000", `C:\Windows\System32\conhost.exe`, `C:\Users\example`, winLayout)
	if err != nil {
		t.Fatalf("RenderWindowsTaskXML: %v", err)
	}
	for _, want := range []string{"<LogonTrigger>", "<UserId>S-1-5-21-1000</UserId>", "<RunLevel>LeastPrivilege</RunLevel>", "server run", "--headless"} {
		if !strings.Contains(taskXML, want) {
			t.Fatalf("windows task XML missing %q:\n%s", want, taskXML)
		}
	}
}

func TestWindowsTaskArgumentsCannotBeSplit(t *testing.T) {
	const binary, conhost, home = `C:\odea bin\odea.exe`, `C:\Windows\System32\conhost.exe`, `C:\Users\example`
	taskXML, err := RenderWindowsTaskXML(binary, "S-1-5-21-1000", conhost, home, Layout{Root: `D:\`})
	if err != nil {
		t.Fatalf("RenderWindowsTaskXML: %v", err)
	}
	if want := machine.XMLEscape(`--headless "C:\odea bin\odea.exe" server run --root "D:\\"`); !strings.Contains(taskXML, want) {
		t.Fatalf("task XML misses %q:\n%s", want, taskXML)
	}
	for _, bad := range []string{`C:\a" --evil "`, "C:\\a\rb", "C:\\a\nb", "C:\\a\x00b"} {
		if _, err := RenderWindowsTaskXML(bad, "", conhost, home, Layout{Root: `D:\data`}); err == nil {
			t.Fatalf("expected binary path %q to be refused", bad)
		}
		if _, err := RenderWindowsTaskXML(binary, "", conhost, home, Layout{Root: bad}); err == nil {
			t.Fatalf("expected root %q to be refused", bad)
		}
	}
}
