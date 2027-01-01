package domain

import (
	"strings"
)

const structureCrewName = "{name}"

func FillCrewName(text, crew string) string {
	return strings.ReplaceAll(text, structureCrewName, crew)
}
