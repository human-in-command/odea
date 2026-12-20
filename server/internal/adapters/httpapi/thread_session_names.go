package httpapi

import (
	"context"
)

// sessionNames gives, by reference handle#code, the current name of the
// sessions the system lines of a thread designate: its own, else that of the
// session that took it over. Only a session of an owner present in the thread,
// whose agent and machine match the reference, gets a name.
func (rt *Router) sessionNames(ctx context.Context, threadID int64, refs map[string]string) map[string]string {
	if len(refs) == 0 || rt.deps.Messaging == nil {
		return nil
	}
	names, err := rt.deps.Messaging.ListThreadSessionNames(ctx, threadID, refs)
	if err != nil {
		if rt.deps.Logger != nil {
			rt.deps.Logger.WarnContext(ctx, "session names of system lines", "error", err)
		}
		return nil
	}
	return names
}
