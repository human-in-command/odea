package httpx

type ForYouItemContext struct {
	ColorHex      *string `json:"color_hex"`
	ColorSlot     *int    `json:"color_slot"`
	ProjectName   *string `json:"project_name"`
	ThreadID      *int64  `json:"thread_id"`
	ThreadSubject *string `json:"thread_subject"`
}

func (c *ForYouItemContext) SetProject(name string, slot *int, hex *string) {
	if name == "" {
		c.ProjectName, c.ColorSlot, c.ColorHex = nil, nil, nil
		return
	}
	c.ProjectName, c.ColorSlot, c.ColorHex = &name, slot, hex
}

func (c *ForYouItemContext) SetThread(id int64, subject string) {
	if id == 0 {
		c.ThreadID, c.ThreadSubject = nil, nil
		return
	}
	c.ThreadID, c.ThreadSubject = &id, &subject
}

func (c ForYouItemContext) ThreadOrZero() int64 {
	if c.ThreadID == nil {
		return 0
	}
	return *c.ThreadID
}

func ThreadItemContext(threadID int64, subject string) ForYouItemContext {
	var c ForYouItemContext
	c.SetThread(threadID, subject)
	return c
}

func (id PermissionWaitID) ActionID() int64 { return id.action }
