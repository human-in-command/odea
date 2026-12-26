package mcpconf

// GlobalSyntax is the closed list of syntaxes of a global configuration file.
type GlobalSyntax int

const (
	// SyntaxJSON: a JSON object.
	SyntaxJSON GlobalSyntax = iota
	// SyntaxTOML: a TOML document.
	SyntaxTOML
)
