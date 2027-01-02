package localserver

import (
	"fmt"
	"os"
	"path/filepath"

	"odea/connector/internal/machine"
)

const defaultRootFolderName = ".odea-server"

type Layout struct {
	GOOS               string
	Root               string
	ConfigPath         string
	SecretsPath        string
	BinDir             string
	ServerBinary       string
	ConnectorBinary    string
	WebDir             string
	PGDir              string
	PGBinDir           string
	PGDataDir          string
	AttachmentsDir     string
	ThumbnailsDir      string
	BinariesDir        string
	KeysDir            string
	ConnectorKeyPath   string
	RunDir             string
	PGSocketDir        string
	LockPath           string
	ServerPIDPath      string
	SupervisorPIDPath  string
	LogsDir            string
	SupervisorLogPath  string
	ServerLogPath      string
	PGLogPath          string
	TmpDir             string
	ServiceDir         string
	WindowsTaskXMLPath string
}

func DefaultRootDir(homeDir string) string {
	return filepath.Join(homeDir, defaultRootFolderName)
}

func NewLayout(rootDir, goos string) Layout {
	cleanRoot := filepath.Clean(rootDir)
	exeSuffix := ""
	if goos == "windows" {
		exeSuffix = ".exe"
	}
	binDir := filepath.Join(cleanRoot, "bin")
	pgDir := filepath.Join(cleanRoot, "pg")
	runDir := filepath.Join(cleanRoot, "run")
	logsDir := filepath.Join(cleanRoot, "logs")
	keysDir := filepath.Join(cleanRoot, "keys")
	serviceDir := filepath.Join(cleanRoot, "service")
	return Layout{
		GOOS:               goos,
		Root:               cleanRoot,
		ConfigPath:         filepath.Join(cleanRoot, "config.json"),
		SecretsPath:        filepath.Join(cleanRoot, "secrets.json"),
		BinDir:             binDir,
		ServerBinary:       filepath.Join(binDir, "odea-server"+exeSuffix),
		ConnectorBinary:    filepath.Join(binDir, "odea"+exeSuffix),
		WebDir:             filepath.Join(cleanRoot, "web"),
		PGDir:              pgDir,
		PGBinDir:           filepath.Join(pgDir, "bin"),
		PGDataDir:          filepath.Join(cleanRoot, "pgdata"),
		AttachmentsDir:     filepath.Join(cleanRoot, "attachments"),
		ThumbnailsDir:      filepath.Join(cleanRoot, "thumbnails"),
		BinariesDir:        filepath.Join(cleanRoot, "binaries"),
		KeysDir:            keysDir,
		ConnectorKeyPath:   filepath.Join(keysDir, "connector-signing.pem"),
		RunDir:             runDir,
		PGSocketDir:        filepath.Join(runDir, "pg"),
		LockPath:           filepath.Join(runDir, "supervisor.lock"),
		ServerPIDPath:      filepath.Join(runDir, "server.pid"),
		SupervisorPIDPath:  filepath.Join(runDir, "supervisor.pid"),
		LogsDir:            logsDir,
		SupervisorLogPath:  filepath.Join(logsDir, "supervisor.log"),
		ServerLogPath:      filepath.Join(logsDir, "odea-server.log"),
		PGLogPath:          filepath.Join(logsDir, "postgres.log"),
		TmpDir:             filepath.Join(cleanRoot, "tmp"),
		ServiceDir:         serviceDir,
		WindowsTaskXMLPath: filepath.Join(serviceDir, "odea-server-task.xml"),
	}
}

func (l Layout) PostgresBinary(name string) string {
	if l.GOOS == "windows" {
		return filepath.Join(l.PGBinDir, name+".exe")
	}
	return filepath.Join(l.PGBinDir, name)
}

func (l Layout) IsInstalled() bool {
	return machine.IsRegularFile(l.ConfigPath) &&
		machine.IsRegularFile(l.ServerBinary) &&
		machine.IsRegularFile(l.PostgresBinary("postgres"))
}

func (l Layout) HasData() bool {
	return machine.IsDir(l.PGDataDir) ||
		machine.IsDir(l.AttachmentsDir) ||
		machine.IsRegularFile(l.SecretsPath) ||
		machine.IsRegularFile(l.ConfigPath)
}

func (l Layout) EnsureDirectories() error {
	dirs := []string{
		l.Root,
		l.BinDir,
		l.AttachmentsDir,
		l.ThumbnailsDir,
		l.BinariesDir,
		l.KeysDir,
		l.RunDir,
		l.PGSocketDir,
		l.LogsDir,
		l.TmpDir,
		l.ServiceDir,
	}
	for _, dirPath := range dirs {
		if err := os.MkdirAll(dirPath, 0o700); err != nil {
			return fmt.Errorf("create %s: %w", dirPath, err)
		}
		if l.GOOS != "windows" {
			if err := os.Chmod(dirPath, 0o700); err != nil {
				return fmt.Errorf("chmod 0700 %s: %w", dirPath, err)
			}
		}
	}
	if err := machine.ProtectDir(l.Root); err != nil {
		return fmt.Errorf("protect %s: %w", l.Root, err)
	}
	return nil
}
