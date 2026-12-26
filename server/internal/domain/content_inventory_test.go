package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestStoredTextInventoryIsValid(t *testing.T) {
	t.Parallel()

	inv := StoredTextInventory()
	if len(inv) == 0 {
		t.Fatal("stored text inventory must not be empty")
	}
	if err := ValidateStoredTextInventory(inv); err != nil {
		t.Fatalf("ValidateStoredTextInventory: %v", err)
	}

	for _, want := range []struct {
		table, column string
		class         ColumnTextClass
		sqlType       StoredColumnType
	}{
		{"messages", "content", ColumnClassContent, StoredColumnText},
		{"messages", "event_data", ColumnClassContent, StoredColumnJSONB},
		{"messages", "answer_options", ColumnClassClear, StoredColumnJSONB},
		{"threads", "subject", ColumnClassContent, StoredColumnText},
		{"documents", "content", ColumnClassContent, StoredColumnText},
		{"attachments", "name", ColumnClassContent, StoredColumnText},
		{"sessions", "task_contract", ColumnClassContent, StoredColumnJSONB},
		{"schema_migrations", "version", ColumnClassClear, StoredColumnText},
	} {
		col, ok := LookupStoredTextColumn(want.table, want.column)
		if !ok {
			t.Errorf("LookupStoredTextColumn(%q, %q): not found", want.table, want.column)
			continue
		}
		if col.Class != want.class || col.SQLType != want.sqlType {
			t.Errorf("%s.%s = (%q, %q), want (%q, %q)", want.table, want.column, col.Class, col.SQLType, want.class, want.sqlType)
		}
	}
}

func TestValidateStoredTextInventoryRefusals(t *testing.T) {
	t.Parallel()

	cases := map[string][]StoredTextColumn{
		"clear without reason": {
			{Table: "users", Column: "login", SQLType: StoredColumnText, Class: ColumnClassClear},
		},
		"content with clear reason": {
			{Table: "messages", Column: "content", SQLType: StoredColumnText, Class: ColumnClassContent, ClearReason: "should be empty"},
		},
		"clear keys on text column": {
			{Table: "messages", Column: "content", SQLType: StoredColumnText, Class: ColumnClassContent, ClearKeys: []string{"id"}},
		},
		"clear keys on clear jsonb": {
			{Table: "machines", Column: "system", SQLType: StoredColumnJSONB, Class: ColumnClassClear, ClearReason: "host metadata", ClearKeys: []string{"os"}},
		},
		"duplicate clear keys": {
			{Table: "messages", Column: "event_data", SQLType: StoredColumnJSONB, Class: ColumnClassContent, ClearKeys: []string{"action", "action"}},
		},
		"duplicate column": {
			clearText("users", "login", "handle"),
			clearText("users", "login", "handle"),
		},
		"unsorted entries": {
			clearText("users", "state", "enum"),
			clearText("users", "login", "handle"),
		},
		"invalid table name": {
			clearText("Users", "login", "handle"),
		},
		"invalid sql type": {
			{Table: "users", Column: "login", SQLType: "varchar", Class: ColumnClassClear, ClearReason: "handle"},
		},
		"invalid class": {
			{Table: "users", Column: "login", SQLType: StoredColumnText, Class: "unknown"},
		},
	}

	for name, entries := range cases {
		if err := ValidateStoredTextInventory(entries); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: error = %v, want ErrInvalidInput", name, err)
		}
	}
}

func TestDiffStoredTextInventory(t *testing.T) {
	t.Parallel()

	inv := []StoredTextColumn{
		contentText("messages", "content"),
		clearJSONB("messages", "answer_options", "option indices"),
		clearText("threads", "state", "lifecycle enum"),
	}

	exact := []SchemaTextColumn{
		{Table: "messages", Column: "content", SQLType: StoredColumnText},
		{Table: "messages", Column: "answer_options", SQLType: StoredColumnJSONB},
		{Table: "threads", Column: "state", SQLType: StoredColumnText},
	}
	if diff := DiffStoredTextInventory(exact, inv); !diff.Empty() {
		t.Fatalf("expected empty diff, got %s", diff.Error())
	}

	drifted := []SchemaTextColumn{
		{Table: "messages", Column: "content", SQLType: StoredColumnJSONB},
		{Table: "messages", Column: "undeclared_note", SQLType: StoredColumnText},
		{Table: "threads", Column: "state", SQLType: StoredColumnText},
	}
	diff := DiffStoredTextInventory(drifted, inv)
	if diff.Empty() {
		t.Fatal("expected non-empty diff")
	}
	if len(diff.Missing) != 1 || diff.Missing[0].Column != "undeclared_note" {
		t.Errorf("Missing = %+v, want messages.undeclared_note", diff.Missing)
	}
	if len(diff.Extra) != 1 || diff.Extra[0].Column != "answer_options" {
		t.Errorf("Extra = %+v, want messages.answer_options", diff.Extra)
	}
	if len(diff.TypeMismatch) != 1 || diff.TypeMismatch[0].Column != "content" {
		t.Errorf("TypeMismatch = %+v, want messages.content", diff.TypeMismatch)
	}
	msg := diff.Error()
	for _, needle := range []string{"messages.undeclared_note", "messages.answer_options", "messages.content"} {
		if !strings.Contains(msg, needle) {
			t.Errorf("diff error %q missing %q", msg, needle)
		}
	}
}
