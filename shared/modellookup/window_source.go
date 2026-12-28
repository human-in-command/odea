package modellookup

type WindowSource string

const (
	WindowSourceSuffix  WindowSource = "modele"
	WindowSourceCatalog WindowSource = "catalogue"
	WindowSourceFamily  WindowSource = "family"
)

func AllWindowSources() []WindowSource {
	return []WindowSource{
		WindowSourceSuffix,
		WindowSourceCatalog,
		WindowSourceFamily,
	}
}

func (s WindowSource) Valid() bool {
	switch s {
	case WindowSourceSuffix, WindowSourceCatalog, WindowSourceFamily:
		return true
	default:
		return false
	}
}
