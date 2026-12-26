package domain

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

type ColumnTextClass string

const (
	ColumnClassContent ColumnTextClass = "content"
	ColumnClassClear   ColumnTextClass = "clear"
)

type StoredColumnType string

const (
	StoredColumnText  StoredColumnType = "text"
	StoredColumnJSONB StoredColumnType = "jsonb"
)

type StoredTextColumn struct {
	Table       string
	Column      string
	SQLType     StoredColumnType
	Class       ColumnTextClass
	ClearReason string
	ClearKeys   []string
}

type SchemaTextColumn struct {
	Table   string
	Column  string
	SQLType StoredColumnType
}

type StoredTextTypeMismatch struct {
	Table    string
	Column   string
	Actual   StoredColumnType
	Declared StoredColumnType
}

type StoredTextInventoryDiff struct {
	Missing      []SchemaTextColumn
	Extra        []StoredTextColumn
	TypeMismatch []StoredTextTypeMismatch
}

func (d StoredTextInventoryDiff) Empty() bool {
	return len(d.Missing) == 0 && len(d.Extra) == 0 && len(d.TypeMismatch) == 0
}

func (d StoredTextInventoryDiff) Error() string {
	if d.Empty() {
		return ""
	}
	var parts []string
	if len(d.Missing) > 0 {
		items := make([]string, len(d.Missing))
		for i, c := range d.Missing {
			items[i] = fmt.Sprintf("%s.%s (%s)", c.Table, c.Column, c.SQLType)
		}
		parts = append(parts, "missing from inventory: "+strings.Join(items, ", "))
	}
	if len(d.Extra) > 0 {
		items := make([]string, len(d.Extra))
		for i, c := range d.Extra {
			items[i] = fmt.Sprintf("%s.%s (%s)", c.Table, c.Column, c.SQLType)
		}
		parts = append(parts, "absent from schema: "+strings.Join(items, ", "))
	}
	if len(d.TypeMismatch) > 0 {
		items := make([]string, len(d.TypeMismatch))
		for i, m := range d.TypeMismatch {
			items[i] = fmt.Sprintf("%s.%s (schema=%s, inventory=%s)", m.Table, m.Column, m.Actual, m.Declared)
		}
		parts = append(parts, "type mismatch: "+strings.Join(items, ", "))
	}
	return strings.Join(parts, "; ")
}

func StoredTextInventory() []StoredTextColumn {
	out := make([]StoredTextColumn, len(storedTextInventory))
	for i, entry := range storedTextInventory {
		if len(entry.ClearKeys) > 0 {
			entry.ClearKeys = slices.Clone(entry.ClearKeys)
		}
		out[i] = entry
	}
	return out
}

func LookupStoredTextColumn(table, column string) (StoredTextColumn, bool) {
	idx, found := slices.BinarySearchFunc(storedTextInventory, [2]string{table, column}, func(entry StoredTextColumn, target [2]string) int {
		if c := strings.Compare(entry.Table, target[0]); c != 0 {
			return c
		}
		return strings.Compare(entry.Column, target[1])
	})
	if !found {
		return StoredTextColumn{}, false
	}
	entry := storedTextInventory[idx]
	if len(entry.ClearKeys) > 0 {
		entry.ClearKeys = slices.Clone(entry.ClearKeys)
	}
	return entry, true
}

func ValidateStoredTextInventory(entries []StoredTextColumn) error {
	seen := make(map[string]struct{}, len(entries))
	for i, entry := range entries {
		if err := validateStoredTextColumn(entry); err != nil {
			return fmt.Errorf("entry %d (%s.%s): %w", i, entry.Table, entry.Column, err)
		}
		key := entry.Table + "." + entry.Column
		if _, dup := seen[key]; dup {
			return fmt.Errorf("duplicate inventory entry %s: %w", key, ErrInvalidInput)
		}
		seen[key] = struct{}{}
		if i > 0 && compareTableColumn(entries[i-1].Table, entries[i-1].Column, entry.Table, entry.Column) >= 0 {
			return fmt.Errorf("inventory not sorted at %s.%s (after %s.%s): %w",
				entry.Table, entry.Column, entries[i-1].Table, entries[i-1].Column, ErrInvalidInput)
		}
	}
	return nil
}

func validateStoredTextColumn(entry StoredTextColumn) error {
	if !isValidSQLIdentifier(entry.Table) {
		return fmt.Errorf("invalid table name %q: %w", entry.Table, ErrInvalidInput)
	}
	if !isValidSQLIdentifier(entry.Column) {
		return fmt.Errorf("invalid column name %q: %w", entry.Column, ErrInvalidInput)
	}
	if entry.SQLType != StoredColumnText && entry.SQLType != StoredColumnJSONB {
		return fmt.Errorf("invalid sql type %q: %w", entry.SQLType, ErrInvalidInput)
	}
	switch entry.Class {
	case ColumnClassClear:
		if strings.TrimSpace(entry.ClearReason) == "" {
			return fmt.Errorf("clear column requires a reason: %w", ErrInvalidInput)
		}
		if len(entry.ClearKeys) > 0 {
			return fmt.Errorf("clear column must not declare clear keys: %w", ErrInvalidInput)
		}
	case ColumnClassContent:
		if strings.TrimSpace(entry.ClearReason) != "" {
			return fmt.Errorf("content column must not set clear reason: %w", ErrInvalidInput)
		}
		if len(entry.ClearKeys) > 0 {
			if entry.SQLType != StoredColumnJSONB {
				return fmt.Errorf("clear keys apply only to jsonb columns: %w", ErrInvalidInput)
			}
			if err := validateClearKeys(entry.ClearKeys); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("invalid column class %q: %w", entry.Class, ErrInvalidInput)
	}
	return nil
}

func validateClearKeys(keys []string) error {
	seen := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		if strings.TrimSpace(k) == "" {
			return fmt.Errorf("clear key must not be empty: %w", ErrInvalidInput)
		}
		if _, dup := seen[k]; dup {
			return fmt.Errorf("duplicate clear key %q: %w", k, ErrInvalidInput)
		}
		seen[k] = struct{}{}
	}
	return nil
}

func DiffStoredTextInventory(actual []SchemaTextColumn, inventory []StoredTextColumn) StoredTextInventoryDiff {
	declared := make(map[string]StoredTextColumn, len(inventory))
	for _, entry := range inventory {
		declared[entry.Table+"."+entry.Column] = entry
	}
	present := make(map[string]SchemaTextColumn, len(actual))
	var diff StoredTextInventoryDiff
	for _, col := range actual {
		key := col.Table + "." + col.Column
		present[key] = col
		entry, ok := declared[key]
		if !ok {
			diff.Missing = append(diff.Missing, col)
			continue
		}
		if entry.SQLType != col.SQLType {
			diff.TypeMismatch = append(diff.TypeMismatch, StoredTextTypeMismatch{
				Table:    col.Table,
				Column:   col.Column,
				Actual:   col.SQLType,
				Declared: entry.SQLType,
			})
		}
	}
	for _, entry := range inventory {
		if _, ok := present[entry.Table+"."+entry.Column]; !ok {
			diff.Extra = append(diff.Extra, entry)
		}
	}
	sort.Slice(diff.Missing, func(i, j int) bool {
		return compareTableColumn(diff.Missing[i].Table, diff.Missing[i].Column, diff.Missing[j].Table, diff.Missing[j].Column) < 0
	})
	sort.Slice(diff.Extra, func(i, j int) bool {
		return compareTableColumn(diff.Extra[i].Table, diff.Extra[i].Column, diff.Extra[j].Table, diff.Extra[j].Column) < 0
	})
	sort.Slice(diff.TypeMismatch, func(i, j int) bool {
		return compareTableColumn(diff.TypeMismatch[i].Table, diff.TypeMismatch[i].Column, diff.TypeMismatch[j].Table, diff.TypeMismatch[j].Column) < 0
	})
	return diff
}

func compareTableColumn(t1, c1, t2, c2 string) int {
	if c := strings.Compare(t1, t2); c != 0 {
		return c
	}
	return strings.Compare(c1, c2)
}
