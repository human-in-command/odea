package serverenv

import "testing"

func TestStripSecretsPreservesNonSecretEntries(t *testing.T) {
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
	cleaned := StripSecrets(input)
	if len(cleaned) != 2 || cleaned[0] != "PATH=/bin" || cleaned[1] != "ODEA_URL=http://127.0.0.1:7820" {
		t.Fatalf("StripSecrets = %v, want PATH and ODEA_URL only", cleaned)
	}
}
