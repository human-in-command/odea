package domain

func contentText(table, column string) StoredTextColumn {
	return StoredTextColumn{
		Table:   table,
		Column:  column,
		SQLType: StoredColumnText,
		Class:   ColumnClassContent,
	}
}

func contentJSONB(table, column string, clearKeys ...string) StoredTextColumn {
	return StoredTextColumn{
		Table:     table,
		Column:    column,
		SQLType:   StoredColumnJSONB,
		Class:     ColumnClassContent,
		ClearKeys: clearKeys,
	}
}

func clearText(table, column, reason string) StoredTextColumn {
	return StoredTextColumn{
		Table:       table,
		Column:      column,
		SQLType:     StoredColumnText,
		Class:       ColumnClassClear,
		ClearReason: reason,
	}
}

func clearJSONB(table, column, reason string) StoredTextColumn {
	return StoredTextColumn{
		Table:       table,
		Column:      column,
		SQLType:     StoredColumnJSONB,
		Class:       ColumnClassClear,
		ClearReason: reason,
	}
}
