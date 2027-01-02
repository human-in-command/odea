package localstore

import (
	"fmt"
	"path/filepath"
	"strings"

	"odea/server/internal/domain"
)

const (
	objectsDirName = "objects"
	metaDirName    = "meta"
	tmpDirName     = ".tmp"
	metaFileSuffix = ".json"
)

var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true,
	"COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true,
	"LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func validateObjectKey(key string) ([]string, error) {
	if key == "" || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") {
		return nil, fmt.Errorf("localstore: invalid object key %q: %w", key, domain.ErrInvalidInput)
	}
	if strings.ContainsAny(key, "\\:\x00") {
		return nil, fmt.Errorf("localstore: invalid characters in object key %q: %w", key, domain.ErrInvalidInput)
	}
	for idx := 0; idx < len(key); idx++ {
		if key[idx] < 0x20 || key[idx] == 0x7f {
			return nil, fmt.Errorf("localstore: control character in object key %q: %w", key, domain.ErrInvalidInput)
		}
	}
	segments := strings.Split(key, "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return nil, fmt.Errorf("localstore: path traversal in object key %q: %w", key, domain.ErrInvalidInput)
		}
		if isWindowsReservedSegment(seg) {
			return nil, fmt.Errorf("localstore: reserved segment in object key %q: %w", key, domain.ErrInvalidInput)
		}
	}
	return segments, nil
}

func isWindowsReservedSegment(segment string) bool {
	if strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") {
		return true
	}
	base, _, _ := strings.Cut(segment, ".")
	return windowsReservedNames[strings.ToUpper(base)]
}

func objectRelativePaths(segments []string) (string, string) {
	dataParts := make([]string, 0, len(segments)+1)
	dataParts = append(dataParts, objectsDirName)
	dataParts = append(dataParts, segments...)

	metaParts := make([]string, 0, len(segments)+1)
	metaParts = append(metaParts, metaDirName)
	metaParts = append(metaParts, segments...)

	return filepath.Join(dataParts...), filepath.Join(metaParts...) + metaFileSuffix
}
