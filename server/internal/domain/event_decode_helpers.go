package domain

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

func isEmptyJSON(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func resolveActor(fa flexActor, rawBy, rawAltBy string, names ...string) EventActor {
	var out EventActor
	if fa.Set {
		out = fa.Actor
	}
	if out.Name == "" {
		out.Name = firstNonEmpty(names...)
	}
	if out.Kind == "" {
		if k, ok := ParseEventActorKind(firstNonEmpty(rawAltBy, rawBy)); ok {
			out.Kind = k
		}
	}
	return out
}

func applyCausedBy(a *EventActor, causedBy string) {
	if strings.TrimSpace(a.Name) == "" && strings.TrimSpace(causedBy) != "" {
		a.Name = strings.TrimSpace(causedBy)
	}
}

type flexActor struct {
	Actor EventActor
	Set   bool
}

func (a *flexActor) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		a.Actor.Name = strings.TrimSpace(s)
		a.Set = a.Actor.Name != ""
		return nil
	}
	var obj EventActor
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	obj.Name = strings.TrimSpace(obj.Name)
	if k, ok := ParseEventActorKind(string(obj.Kind)); ok {
		obj.Kind = k
	} else {
		obj.Kind = ""
	}
	a.Actor = obj
	a.Set = obj.Name != "" || obj.Kind != ""
	return nil
}

type flexLeftWho struct {
	Detail *LeftWhoDetail
	Name   string
	Set    bool
}

func (w *flexLeftWho) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		w.Name = strings.TrimSpace(s)
		w.Set = w.Name != ""
		return nil
	}
	var obj struct {
		Code       string `json:"code"`
		ColorHex   string `json:"color_hex"`
		ColorSlot  *int   `json:"color_slot"`
		FrenchName string `json:"nom"`
		Handle     string `json:"handle"`
		Name       string `json:"name"`
		Repo       string `json:"repo"`
		Role       string `json:"role"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	name := firstNonEmpty(obj.FrenchName, obj.Name)
	w.Name = name
	w.Detail = &LeftWhoDetail{
		Code:      strings.TrimSpace(obj.Code),
		ColorHex:  strings.TrimSpace(obj.ColorHex),
		ColorSlot: obj.ColorSlot,
		Handle:    strings.TrimSpace(obj.Handle),
		Name:      name,
		Repo:      strings.TrimSpace(obj.Repo),
		Role:      strings.TrimSpace(obj.Role),
	}
	w.Set = w.Name != "" || w.Detail.Handle != ""
	return nil
}

type flexOptString struct {
	Set bool
	Val string
}

func (s *flexOptString) UnmarshalJSON(b []byte) error {
	s.Set = true
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	s.Val = strings.TrimSpace(v)
	return nil
}

type flexDays struct {
	Days int
	Raw  string
	Set  bool
}

func (d *flexDays) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var n int
	if json.Unmarshal(b, &n) == nil {
		d.Days = n
		d.Set = true
		return nil
	}
	var f float64
	if json.Unmarshal(b, &f) == nil {
		d.Days = int(f)
		d.Set = true
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	d.Set = true
	if n, err := strconv.Atoi(s); err == nil {
		d.Days = n
		return nil
	}
	d.Raw = s
	return nil
}

type flexInt64 struct {
	Value int64
	Raw   string
	IsStr bool
	Set   bool
}

func (i *flexInt64) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var n int64
	if json.Unmarshal(b, &n) == nil {
		i.Value = n
		i.Set = true
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	i.Raw = s
	i.IsStr = true
	i.Set = true
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		i.Value = n
	}
	return nil
}

type flexHistory struct {
	Text   string
	Bool   bool
	IsBool bool
	Set    bool
}

func (h *flexHistory) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var v bool
	if json.Unmarshal(b, &v) == nil {
		h.Bool = v
		h.IsBool = true
		h.Set = true
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	h.Text = strings.TrimSpace(s)
	h.Set = h.Text != ""
	return nil
}

type flexBlocks struct {
	Count int
	IDs   []int64
	IsInt bool
	Set   bool
}

func (bl *flexBlocks) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var n int
	if json.Unmarshal(b, &n) == nil {
		bl.Count = n
		bl.IsInt = true
		bl.Set = true
		return nil
	}
	var ids []int64
	if err := json.Unmarshal(b, &ids); err != nil {
		return err
	}
	bl.IDs = ids
	bl.Set = true
	return nil
}

type flexGatewayRef struct {
	ID     int64
	Detail *GatewayEventDetail
}

func (g *flexGatewayRef) UnmarshalJSON(b []byte) error {
	t := bytes.TrimSpace(b)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var id int64
	if json.Unmarshal(b, &id) == nil {
		g.ID = id
		return nil
	}
	var d GatewayEventDetail
	if err := json.Unmarshal(b, &d); err != nil {
		return err
	}
	g.Detail = &d
	return nil
}
