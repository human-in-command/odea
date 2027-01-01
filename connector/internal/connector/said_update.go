package connector

// The long poll repeats the served version (field version_servie) until the machine declares it or a rollback refuses it.
// The update loop is woken once per said version, not at each response; its schedule and guards are kept.

func (c *Connector) SayServedVersion(v string) {
	if v == "" {
		return
	}
	c.mu.Lock()
	if v == c.saidUpdate {
		c.mu.Unlock()
		return
	}
	c.saidUpdate = v
	c.mu.Unlock()
	c.wakeUpdate()
}

// A wake-up already waiting is enough: the round it triggers reads the last said version.
func (c *Connector) wakeUpdate() {
	select {
	case c.updateWake <- struct{}{}:
	default:
	}
}

func (c *Connector) UpdateWakeup() <-chan struct{} { return c.updateWake }
