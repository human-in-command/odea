package postgres

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryAccountLoaderReadsWhatTheAccountReports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "orchestration_account_pauses.go" {
			continue
		}
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		loads := strings.Count(string(source), "tool_account_capabilities(")
		reads := strings.Count(string(source), "accountReadingsSQL") + strings.Count(string(source), "accountShareReadSQL")
		if name == "ui_quotas_repo.go" {
			// ComputeQuotaAccounts derives share_read and shareless_read directly from ListUIQuotaWindows;
			// ListUIQuotaAccounts still reads accountKeyTermsSQL for credit terms.
			reads += strings.Count(string(source), "accountKeyTermsSQL")
		}
		if loads > reads {
			t.Errorf("%s loads %d account(s) with their pauses and reads the reports of %d: add accountReadingsSQL and mark them", name, loads, reads)
		}
	}
}
