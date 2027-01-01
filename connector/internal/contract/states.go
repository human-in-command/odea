package contract

import (
	"strings"

	"odea/shared/apiv3"
)

type State interface{ isState() }

type Yes struct {
	Via         string
	Reliability string
	Detail      string
	Modes       []string
}

type No struct {
	Reason string
	Kind   apiv3.CapabilityAbsenceKind
	Code   apiv3.QuotaReadCode
}

func (Yes) isState() {}

func (No) isState() {}

func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func Prefix(s string, n int) string { return Truncate(s, n) }

func Contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

type YesView struct {
	Via         string   `json:"via"`
	Reliability string   `json:"reliability"`
	Precision   string   `json:"precision,omitempty"`
	Modes       []string `json:"modes,omitempty"`
}

func (o Yes) View() YesView {
	v := YesView{
		Via:         Truncate(o.Via, MaxText),
		Reliability: o.Reliability,
	}
	if o.Detail != "" {
		v.Precision = Truncate(o.Detail, MaxText)
	}
	if len(o.Modes) > 0 {
		v.Modes = append([]string(nil), o.Modes...)
	}
	return v
}

func (o Yes) HasMode(m string) bool { return Contains(o.Modes, m) }

type Declaration struct {
	Present      map[string]YesView `json:"present"`
	Missing      map[string]string  `json:"missing"`
	MissingKinds map[string]string  `json:"missing_kinds,omitempty"`
}

func ToDeclaration(states map[string]State) Declaration {
	d := Declaration{Present: map[string]YesView{}, Missing: map[string]string{}}
	for id, e := range states {
		switch x := e.(type) {
		case Yes:
			d.Present[id] = x.View()
		case No:
			r := Truncate(strings.Join(strings.Fields(x.Reason), " "), MaxReason)
			if r == "" {
				r = "non"
			}
			d.Missing[id] = r
			if k := apiv3.NormalizeCapabilityAbsenceKind(string(x.Kind)); k != "" {
				if d.MissingKinds == nil {
					d.MissingKinds = map[string]string{}
				}
				d.MissingKinds[id] = string(k)
			}
		}
	}
	return d
}
