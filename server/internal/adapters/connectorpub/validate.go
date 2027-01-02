package connectorpub

import "strings"

const (
	ManifestFormat   = 1
	ManifestFilename = "manifeste.json"
	SignedHeader     = "agora-poste"
)

var allowedTargets = []string{
	"linux-amd64",
	"linux-arm64",
	"darwin-amd64",
	"darwin-arm64",
	"windows-amd64",
	"windows-arm64",
}

func IsValidTarget(target string) bool {
	for _, allowed := range allowedTargets {
		if target == allowed {
			return true
		}
	}
	return false
}

func TargetFilename(target string) string {
	return targetFilenameWithPrefix("odea-", target)
}

func LegacyTargetFilename(target string) string {
	return targetFilenameWithPrefix("agora-", target)
}

func targetFilenameWithPrefix(prefix, target string) string {
	if strings.HasPrefix(target, "windows-") {
		return prefix + target + ".exe"
	}
	return prefix + target
}

func IsValidVersion(version string) bool {
	core, pre, hasPre := strings.Cut(version, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if len(part) < 1 || len(part) > 4 || !allASCIIDigits(part) {
			return false
		}
	}
	if !hasPre {
		return true
	}
	if len(pre) < 1 || len(pre) > 31 || !isASCIIAlnum(pre[0]) {
		return false
	}
	for idx := 1; idx < len(pre); idx++ {
		if !isASCIIAlnum(pre[idx]) && pre[idx] != '.' {
			return false
		}
	}
	return true
}

func IsValidSHA256(digest string) bool {
	if len(digest) != 64 {
		return false
	}
	for idx := 0; idx < len(digest); idx++ {
		ch := digest[idx]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	return true
}

func IsValidMachineName(name string) bool {
	if len(name) < 1 || len(name) > 63 {
		return false
	}
	if !isLowerAlnum(name[0]) {
		return false
	}
	for idx := 1; idx < len(name); idx++ {
		if !isLowerAlnum(name[idx]) && name[idx] != '-' {
			return false
		}
	}
	return true
}

func allASCIIDigits(text string) bool {
	for idx := 0; idx < len(text); idx++ {
		if text[idx] < '0' || text[idx] > '9' {
			return false
		}
	}
	return true
}

func isASCIIAlnum(ch byte) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

func isLowerAlnum(ch byte) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'z')
}
