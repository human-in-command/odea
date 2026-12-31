package postgres

import (
	"slices"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestContentReencryptCoversEntireStoredTextInventory(t *testing.T) {
	t.Parallel()

	inventoryTables := domain.ContentKeyTableNames()

	var usageTables []string
	for _, spec := range contentUsageTableSpecs {
		usageTables = append(usageTables, spec.table)
	}
	slices.Sort(usageTables)
	if !slices.Equal(usageTables, inventoryTables) {
		t.Fatalf("usage tables = %v, want inventory tables = %v", usageTables, inventoryTables)
	}

	handled := make([]string, 0, len(contentTableBatchHandlers)+1)
	for table := range contentTableBatchHandlers {
		handled = append(handled, table)
	}
	handled = append(handled, "attachments")
	slices.Sort(handled)
	if !slices.Equal(handled, inventoryTables) {
		t.Fatalf("reencrypt handlers = %v, want inventory tables = %v", handled, inventoryTables)
	}

	sql := contentEncryptionUsageQuerySQL()
	for _, table := range append(slices.Clone(inventoryTables), "secret_plaintexts", "tool_account_credentials") {
		if !strings.Contains(sql, "'"+table+"'::text") {
			t.Errorf("usage SQL missing table %q", table)
		}
	}
}

func TestActionableContentFilterSQL(t *testing.T) {
	t.Parallel()

	ring, err := domain.NewSecretKeyRingFromHex("v2", strings.Repeat("b2", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := ring.AddFormerKeys("v1:" + strings.Repeat("a1", 32)); err != nil {
		t.Fatal(err)
	}

	whereEnc, argsEnc := actionableContentFilterSQL("m", "", domain.ContentReencryptTargetEncrypt, ring, true, 3)
	if !strings.Contains(whereEnc, "m.content_key_id IS NULL") || !strings.Contains(whereEnc, "m.content_key_id = ANY($3::text[])") {
		t.Fatalf("encrypt actionable filter = %q", whereEnc)
	}
	if len(argsEnc) != 1 || !slices.Equal(argsEnc[0].([]string), []string{"v1"}) {
		t.Fatalf("encrypt actionable args = %#v", argsEnc)
	}

	wherePlain, argsPlain := actionableContentFilterSQL("m", "", domain.ContentReencryptTargetPlain, ring, true, 3)
	if !strings.Contains(wherePlain, "m.content_key_id = ANY($3::text[])") {
		t.Fatalf("plain actionable filter = %q", wherePlain)
	}
	if len(argsPlain) != 1 || !slices.Equal(argsPlain[0].([]string), []string{"v1", "v2"}) {
		t.Fatalf("plain actionable args = %#v", argsPlain)
	}

	wherePlainFull, argsPlainFull := actionableContentFilterSQL("", "", domain.ContentReencryptTargetPlain, ring, false, 3)
	if wherePlainFull != " AND content_key_id IS NOT NULL" || len(argsPlainFull) != 0 {
		t.Fatalf("plain full filter = (%q, %#v)", wherePlainFull, argsPlainFull)
	}
}
