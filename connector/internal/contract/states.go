// The states of a capability: State, Yes, No, and their declaration to
// Odea.
package contract

import (
	"strings"

	"odea/shared/apiv3"
)

// State is Yes or No.
type State interface{ isState() }

// Yes: the capability holds, by which means, with which reliability.
type Yes struct {
	Via         string
	Reliability string
	Detail      string
	// Modes: the sub-capabilities held (`odea/session.terminate` → `cle`,
	// `pid`), declared in the entry itself (`presentes.<id>.modes`); empty:
	// none, field omitted.
	Modes []string
}

// No: "no, because…", one line.
type No struct {
	Reason string
	Kind   apiv3.CapabilityAbsenceKind
	Code   apiv3.QuotaReadCode
}

func (Yes) isState() {}

func (No) isState() {}

// Truncate: the first n runes of s, s otherwise (a shared utility: there were
// 3 identical copies in fournisseurs, connecteur, here).
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// Prefix: like Truncate, named for a displayed start of key (2 identical
// copies were in tools/claude and livraison).
func Prefix(s string, n int) string { return Truncate(s, n) }

// Contains: is s in l (it was copied in machine and connecteur).
func Contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// YesView is the declared JSON form of a Yes capability.
type YesView struct {
	Via         string   `json:"via"`
	Reliability string   `json:"reliability"`
	Precision   string   `json:"precision,omitempty"`
	Modes       []string `json:"modes,omitempty"`
}

// View: the declared form of a Yes (`Yes.vue`): `via`, `reliability` (texts),
// `precision` (text, if given), `modes` ([]string, if given).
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

// HasMode: is sub-capability m held?
func (o Yes) HasMode(m string) bool { return Contains(o.Modes, m) }

// Declaration: the form sent to Odea, `{present: {id: {via, reliability,
// precision?, modes?}}, missing: {id: reason}, missing_kinds?: {id: kind}}`.
type Declaration struct {
	Present      map[string]YesView `json:"present"`
	Missing      map[string]string  `json:"missing"`
	MissingKinds map[string]string  `json:"missing_kinds,omitempty"`
}

// ToDeclaration follows `agora_contrat.en_declaration`.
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
