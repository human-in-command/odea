package postgres

import (
	"slices"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestStartupCheckCoversEntireContentInventory(t *testing.T) {
	t.Parallel()

	inventoryTables := domain.ContentKeyTableNames()
	probeTables := make([]string, 0, len(contentProbeSpecs))
	for table := range contentProbeSpecs {
		probeTables = append(probeTables, table)
	}
	slices.Sort(probeTables)
	if !slices.Equal(probeTables, inventoryTables) {
		t.Fatalf("probe tables = %v, want inventory tables = %v", probeTables, inventoryTables)
	}

	sql := encryptedContentSamplesQuerySQL()
	for _, table := range inventoryTables {
		if !strings.Contains(sql, "'"+table+"'::text") {
			t.Errorf("sample SQL missing table %q", table)
		}
		if !strings.Contains(sql, "FROM "+table+" WHERE content_key_id IS NOT NULL") || !strings.Contains(sql, "GROUP BY content_key_id") {
			t.Errorf("sample SQL missing distinct key query for %q", table)
		}
	}
	if strings.Contains(sql, "COUNT(") {
		t.Fatalf("startup sample SQL must not count rows: %s", sql)
	}
}
