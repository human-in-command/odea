package machine

import (
	"strings"
	"testing"

	"odea/connector/internal/serverenv"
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
		if serverenv.IsSecretKey(key) {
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
