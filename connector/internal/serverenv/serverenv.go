package serverenv

import "strings"

var secretKeys = []string{
	"ODEA_DATABASE_URL",
	"ODEA_SECRET_KEY",
	"ODEA_SECRET_FORMER_KEYS",
	"ODEA_S3_SECRET_KEY",
	"ODEA_S3_ACCESS_KEY",
	"PGPASSWORD",
}

func IsSecretKey(name string) bool {
	for _, secretKey := range secretKeys {
		if strings.EqualFold(name, secretKey) {
			return true
		}
	}
	return false
}

func StripSecrets(base []string) []string {
	cleaned := make([]string, 0, len(base))
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		if IsSecretKey(key) {
			continue
		}
		cleaned = append(cleaned, entry)
	}
	return cleaned
}
