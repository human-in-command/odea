package reaper

// Windows has no zombies: a finished process only keeps its handle, and the update starts a new process, not exec.
func children() []int { return nil }

func waitNonBlocking(int) bool { return true }
