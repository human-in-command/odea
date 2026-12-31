// The PID fallback (ZCode < 0.18, or an environment purged by a subshell) is published ONLY when no other active conversation
// shares the directory: one may wake on its own on a `run_in_background` task without appearing in `mt.fins`.
// Otherwise identification goes through `-s` and ZCODE_SESSION_ID.
package zcode

type carrierPID interface{ PID() int }

type engineFolder struct {
	folder string
	mt     *heldEngine
}

func (z *ZCode) ProcessSessions() map[int]string {
	out := map[int]string{}
	z.lmu.Lock()
	var activeOnes []*launchedConversation
	for _, r := range z.launchedList {
		if r != nil && !r.Terminated && !r.Abandoned {
			cp := *r
			activeOnes = append(activeOnes, &cp)
		}
	}
	z.lmu.Unlock()

	otherActive := func(folder, session string) bool {
		for _, r := range activeOnes {
			if r.Folder == folder && r.Key != session {
				return true
			}
		}
		return false
	}

	z.holding.mu.Lock()
	engines := make([]engineFolder, 0, len(z.holding.byFolder))
	for folder, mt := range z.holding.byFolder {
		engines = append(engines, engineFolder{folder: folder, mt: mt})
	}
	z.holding.mu.Unlock()
	for _, md := range engines {
		mt := md.mt
		p, ok := mt.m.(carrierPID)
		if !ok || p.PID() <= 0 || !mt.m.Alive() {
			continue
		}
		session := ""
		mt.mu.Lock()
		if len(mt.ends) == 1 {
			for s := range mt.ends {
				session = s
			}
		}
		mt.mu.Unlock()
		if session != "" && !otherActive(md.folder, session) {
			out[p.PID()] = session
		}
	}
	return out
}
