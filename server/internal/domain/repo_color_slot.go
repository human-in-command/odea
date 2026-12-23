package domain

import "hash/fnv"

// RepoColorPaletteSize is the number of tints a repository (project) color is
// chosen from on the Network view.
const RepoColorPaletteSize = 14

// LeastUsedRepoColorSlot returns the palette slot used by the fewest
// repositories, counting every entry of usedSlots modulo the palette size;
// ties go to the lowest slot. It is the single rule that picks the color of a
// project nobody has chosen one for yet: the answer is stable for a given set
// of already-assigned slots, so the color never moves from one display to the
// next. Pure: the caller loads the assigned slots.
func LeastUsedRepoColorSlot(usedSlots []int) int {
	usage := make([]int, RepoColorPaletteSize)
	for _, s := range usedSlots {
		if s >= 0 {
			usage[s%RepoColorPaletteSize]++
		}
	}
	slot := 0
	for i := 1; i < RepoColorPaletteSize; i++ {
		if usage[i] < usage[slot] {
			slot = i
		}
	}
	return slot
}

// RepoColorSlotFromKey derives the fallback palette slot of a repository from
// its island key: stable from one display to the next and, most of the time,
// distinct from another unregistered repository's, without any write. A slot
// registered in repo_colors always wins over this derivation.
func RepoColorSlotFromKey(key string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum32() % RepoColorPaletteSize)
}
