package domain

const SessionShadePaletteSize = 12

func LeastUsedSessionShade(used []int) int {
	usage := make([]int, SessionShadePaletteSize)
	for _, s := range used {
		if s >= 0 {
			usage[s%SessionShadePaletteSize]++
		}
	}
	shade := 0
	for i := 1; i < SessionShadePaletteSize; i++ {
		if usage[i] < usage[shade] {
			shade = i
		}
	}
	return shade
}
