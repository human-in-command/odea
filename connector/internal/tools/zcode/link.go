package zcode

func (z *ZCode) nascentHold(key string) string {
	z.lmu.Lock()
	defer z.lmu.Unlock()
	r := z.byKey(key)
	if r == nil || r.Terminated || !r.Hold {
		return ""
	}
	return r.Folder
}

func (z *ZCode) WokenByConnector(key string) bool {
	z.lmu.Lock()
	defer z.lmu.Unlock()
	r := z.byKey(key)
	return r != nil && !r.Terminated
}
