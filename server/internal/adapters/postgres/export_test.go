package postgres

// Test-only exports for package postgres_test.
var (
	ExportUIOverviewSessionsSQL = uiOverviewSessionsSQL
	ExportUISessionRepoSQLExpr  = uiSessionRepoSQLExpr
)

const ExportUIUserSeesThreadSQL = uiUserSeesThreadSQL

// MemoryDecisionsQuery is the statement of the decision search, for its plan test.
var MemoryDecisionsQuery = memoryDecisionsQuery
