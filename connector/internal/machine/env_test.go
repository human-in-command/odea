package machine

import (
	"strings"
	"testing"
)

func TestLaunchEnvStripsServerSecretsCaseInsensitively(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"ODEA_DATABASE_URL=postgres://odea_app:secret@127.0.0.1:5432/odea",
		"odea_secret_key=0123456789abcdef",
		"ODEA_SECRET_FORMER_KEYS=v0:abcdef",
		"ODEA_S3_SECRET_KEY=minio-secret",
		"odea_s3_access_key=minio-access",
		"PgPassword=supersecret",
		"HOME=/home/example",
	}
	extra := map[string]string{
		"CUSTOM_FLAG":       "1",
		"ODEA_DATABASE_URL": "postgres://leak",
		"pgpassword":        "leak",
	}
	got := LaunchEnv(base, nil, extra, "dev", [2]string{"ODEA_SECRET_KEY", "leak"}, [2]string{"ODEA_TOOL", "test"})

	for _, entry := range got {
		key, _, _ := strings.Cut(entry, "=")
		if isServerSecretEnvKey(key) {
			t.Fatalf("server secret leaked in LaunchEnv: %q", entry)
		}
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"PATH=/usr/bin", "HOME=/home/example", "CUSTOM_FLAG=1", "ODEA_ROLE=dev", "ODEA_TOOL=test"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing expected entry %q in %q", want, joined)
		}
	}
}

func TestStripServerSecretsPreservesNonSecretEntries(t *testing.T) {
	input := []string{
		"PATH=/bin",
		"ODEA_DATABASE_URL=postgres://x",
		"ODEA_SECRET_KEY=abc",
		"ODEA_SECRET_FORMER_KEYS=old",
		"ODEA_S3_SECRET_KEY=s3sec",
		"ODEA_S3_ACCESS_KEY=s3acc",
		"PGPASSWORD=pw",
		"ODEA_URL=http://127.0.0.1:7820",
	}
	cleaned := StripServerSecrets(input)
	if len(cleaned) != 2 || cleaned[0] != "PATH=/bin" || cleaned[1] != "ODEA_URL=http://127.0.0.1:7820" {
		t.Fatalf("StripServerSecrets = %v, want PATH and ODEA_URL only", cleaned)
	}
}
