package installation

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	KindTool        = "outil"
	KindRoot        = "racine"
	KindAccount     = "compte"
	KindEnvironment = "environnement"
	// Leftovers of the old installation: deleted only if ticked, and never ticked by default.
	KindLegacy      = "ancien"
	KindRepository  = "depot"
	KindTrustedRoot = "racine_confiance"
)

// The account key is never shown: the page and the text see only its label.
type Item struct {
	ID       string `json:"id"`
	Kind     string `json:"genre"`
	Key      string `json:"-"`
	Label    string `json:"libelle"`
	Detail   string `json:"detail,omitempty"`
	Checked  bool   `json:"coche"`
	implicit bool
	trusted  bool
}

type Detection struct {
	MachineName  string   `json:"machine"`
	Enrolled     bool     `json:"enrolee"`
	Items        []Item   `json:"elements"`
	Notes        []string `json:"notes,omitempty"`
	KnownTools   []string `json:"outils_connus,omitempty"`
	Approved     []string `json:"approuves,omitempty"`
	legacy       *LegacyInstall
	Verification *NameCheck `json:"verification,omitempty"`
	verify       func(name string) *NameCheck
	binaries     map[string]string
}

func (dc Decisions) CheckedLegacy(d *Detection) func(int) bool {
	return func(i int) bool { return dc.IsChecked(fmt.Sprintf("ancien:%d", i)) }
}

func (dc Decisions) CleanupRequested(d *Detection) bool {
	for _, e := range d.Items {
		if e.Kind == KindLegacy && dc.IsChecked(e.ID) {
			return true
		}
	}
	return false
}

func (d *Detection) Item(id string) *Item {
	for i := range d.Items {
		if d.Items[i].ID == id {
			return &d.Items[i]
		}
	}
	return nil
}

func (d *Detection) nameTaken(name string) string {
	if d.Enrolled || d.verify == nil {
		return ""
	}
	if v := d.verify(name); v.refused() {
		return v.Message
	}
	return ""
}

type Decisions struct {
	MachineName string
	Checked     map[string]bool
}

func DefaultDecisions(d *Detection) Decisions {
	out := Decisions{MachineName: d.MachineName, Checked: map[string]bool{}}
	for _, e := range d.Items {
		out.Checked[e.ID] = e.Checked
	}
	return out
}

func Uncheck(d *Detection, ids []string, name string) (Decisions, error) {
	out := DefaultDecisions(d)
	for _, id := range ids {
		if _, ok := out.Checked[id]; !ok {
			return Decisions{}, fmt.Errorf("unknown item: %q", id)
		}
		out.Checked[id] = false
	}
	if name != "" {
		out.MachineName = name
	}
	return out, nil
}

func Check(d *Detection, dc *Decisions, ids []string) error {
	for _, id := range ids {
		if _, ok := dc.Checked[id]; !ok {
			return fmt.Errorf("unknown item: %q", id)
		}
	}
	for _, id := range ids {
		dc.Checked[id] = true
	}
	return nil
}

func (dc Decisions) IsChecked(id string) bool { return dc.Checked[id] }

func (dc Decisions) RetainedTools(d *Detection) map[string]bool {
	out := map[string]bool{}
	for _, e := range d.Items {
		if e.Kind == KindTool && dc.IsChecked(e.ID) {
			out[e.Key] = true
		}
	}
	return out
}

func (dc Decisions) Exclusions(d *Detection) []string {
	var out []string
	for _, e := range d.Items {
		if e.Kind == KindEnvironment && dc.IsChecked(e.ID) {
			out = append(out, e.Key)
		}
	}
	return out
}

// Body of `PUT /api/v3/connector/choices`; an account without a known key is not sent.
func ChoicesBody(d *Detection, dc Decisions) map[string]map[string]string {
	out := map[string]map[string]string{"tools": {}, "roots": {}, "tool_accounts": {}, "repositories": {},
		"trusted_roots": {}}
	currentState := func(c bool) string {
		if c {
			return "confirmed"
		}
		return "excluded"
	}
	for _, e := range d.Items {
		c := dc.IsChecked(e.ID)
		switch e.Kind {
		case KindTool:
			out["tools"][e.Key] = currentState(c)
		case KindRoot:
			out["roots"][e.Key] = currentState(c)
		case KindAccount:
			if e.Key != "" {
				out["tool_accounts"][e.Key] = currentState(c)
			}
		case KindEnvironment:
			if c {
				out["roots"][e.Key] = "excluded"
			}
		case KindRepository:
			// Only what changes Odea's state is sent. A repository left as it was, never ticked,
			// stays without a box, since a trusted root approves it.
			if c && !e.implicit {
				out["repositories"][e.Key] = "confirmed"
			} else if !c && e.Checked {
				out["repositories"][e.Key] = "excluded"
			}
		case KindTrustedRoot:
			out["trusted_roots"][e.Key] = currentState(c)
		}
	}
	return out
}

var titles = map[string]string{
	KindTool:   "Tools to connect",
	KindRoot:   "Folders where Odea looks for your projects",
	KindLegacy: "Legacy Odea installation (check to remove)",
}

// Kinds asked at installation; the others are set later on the Machines screen.
var kindOrder = []string{KindTool, KindRoot, KindLegacy}

func List(d *Detection, dc Decisions) string {
	var b strings.Builder
	if d.Enrolled {
		fmt.Fprintf(&b, "Machine: %s (already enrolled)\n", d.MachineName)
	} else {
		fmt.Fprintf(&b, "Machine: %s (name to enroll; \"name <other>\" to change; %s)\n", dc.MachineName, NameRule)
		if v := d.Verification; v != nil && v.Machine == dc.MachineName && v.refused() {
			fmt.Fprintf(&b, "  ! %s; \"name <other>\" to change\n", v.Message)
		} else if v != nil && v.Machine == dc.MachineName && v.Message != "" {
			fmt.Fprintf(&b, "  %s\n", v.Message)
		}
	}
	if len(d.KnownTools) > 0 {
		_, _ = fmt.Fprintf(&b, "  ! no tool found; Odea connects %s: install one, it shows up in Odea within a minute\n", strings.Join(d.KnownTools, ", "))
	}
	for _, n := range d.Notes {
		fmt.Fprintf(&b, "  note : %s\n", n)
	}
	num := 0
	for _, g := range kindOrder {
		first := true
		for _, e := range d.Items {
			if e.Kind != g {
				continue
			}
			num++
			if first {
				fmt.Fprintf(&b, "\n%s\n", titles[g])
				first = false
			}
			c := " "
			if dc.IsChecked(e.ID) {
				c = "x"
			}
			fmt.Fprintf(&b, "  %2d [%s] %s", num, c, e.Label)
			if e.Detail != "" {
				fmt.Fprintf(&b, " — %s", strings.ReplaceAll(e.Detail, "\n", "\n         "))
			}
			b.WriteString("\n")
		}
	}
	if n := len(d.Approved); n > 0 {
		_, _ = fmt.Fprintf(&b, "\n%d project(s) already approved in Claude Code will be approved in Odea too; you can remove them on the Machines screen:\n", n)
		for _, p := range d.Approved {
			fmt.Fprintf(&b, "  %s\n", p)
		}
	}
	b.WriteString("\nEverything else is set later in Odea, on the Machines screen.\n")
	return b.String()
}

func Order(d *Detection) []Item {
	var out []Item
	for _, g := range kindOrder {
		for _, e := range d.Items {
			if e.Kind == g {
				out = append(out, e)
			}
		}
	}
	return out
}

var reNumbers = regexp.MustCompile(`^[0-9 ,]+$`)

// Must stay identical to the server's `RE_MACHINE`.
var reMachine = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// Not `odea`: `<name>@odea` is a human's address, which no machine may mask (the server refuses it too).
func ValidMachineName(name string) bool { return reMachine.MatchString(name) && name != "odea" }

const NameRule = "lowercase letters, digits and hyphens, at most 63 characters, no leading hyphen, not \"odea\""

func Prompt(d *Detection, dc Decisions, line string) (Decisions, bool, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return dc, true, nil
	}
	if strings.HasPrefix(line, "name ") || strings.HasPrefix(line, "nom ") {
		if d.Enrolled {
			return dc, false, fmt.Errorf("machine is already enrolled as %s", d.MachineName)
		}
		name := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "name "), "nom "))
		if !ValidMachineName(name) {
			return dc, false, fmt.Errorf("invalid name: %q (%s)", name, NameRule)
		}
		out := copyFile(dc)
		out.MachineName = name
		return out, false, nil
	}
	if !reNumbers.MatchString(line) {
		return dc, false, fmt.Errorf("unreadable input: numbers, \"name <x>\", or Enter to confirm")
	}
	order := Order(d)
	out := copyFile(dc)
	seenSet := map[int]bool{}
	for _, field := range strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == ',' }) {
		n, err := strconv.Atoi(field)
		if err != nil || n < 1 || n > len(order) {
			return dc, false, fmt.Errorf("number out of range: %s (1 to %d)", field, len(order))
		}
		if seenSet[n] {
			continue
		}
		seenSet[n] = true
		id := order[n-1].ID
		out.Checked[id] = !out.Checked[id]
	}
	return out, false, nil
}

func copyFile(dc Decisions) Decisions {
	out := Decisions{MachineName: dc.MachineName, Checked: map[string]bool{}}
	for k, v := range dc.Checked {
		out.Checked[k] = v
	}
	return out
}

func Summarize(d *Detection, dc Decisions) []string {
	var out []string
	for _, e := range d.Items {
		if dc.IsChecked(e.ID) != e.Checked {
			currentState := "unchecked"
			if dc.IsChecked(e.ID) {
				currentState = "checked"
			}
			out = append(out, fmt.Sprintf("%s : %s", e.Label, currentState))
		}
	}
	sort.Strings(out)
	return out
}
