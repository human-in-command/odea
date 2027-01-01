package grammar

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"sync"

	grammardata "odea/connector/grammar"
	"odea/shared/apiv3"
)

const (
	OK          = 0
	REFUSAL     = 1
	USAGE       = 2
	UNREACHABLE = 3
)

const (
	TypeString = "string"
	TypeInt    = "int"
	TypeChoice = "choice"
	TypeFlag   = "flag"
)

const (
	TextRequired = "required"
	TextOptional = "optional"
)

// Canonical English names are what the binary dispatches on; the former French names stay accepted, and nothing more.
// In the JSON, former, former_flags and former_choices hold the French names, only where they differ.

type Arg struct {
	French        string   `json:"former"`
	FrenchChoices []string `json:"former_choices"`
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Choices       []string `json:"choices"`
	Help          string   `json:"help"`
	Optional      bool     `json:"optional"`
	Multiple      bool     `json:"multiple"`
	Rest          bool     `json:"rest"`
	Max           int      `json:"max"`
}

type Opt struct {
	French        string   `json:"former"`
	FrenchFlags   []string `json:"former_flags"`
	FrenchChoices []string `json:"former_choices"`
	Name          string   `json:"name"`
	Flags         []string `json:"flags"`
	Type          string   `json:"type"`
	Choices       []string `json:"choices"`
	Value         string   `json:"value"`
	Help          string   `json:"help"`
	Required      bool     `json:"required"`
	Multiple      bool     `json:"multiple"`
	Hidden        bool     `json:"hidden"`
	// Truncates: the value is cut with a warning instead of refused, for the summary only (the owner's decision).
	Max       int  `json:"max"`
	MaxCount  int  `json:"max_count"`
	Truncates bool `json:"truncates"`
}

type Command struct {
	French          string            `json:"former"`
	Name            string            `json:"name"`
	Family          string            `json:"family"`
	Summary         string            `json:"summary"`
	Args            []Arg             `json:"args"`
	Opts            []Opt             `json:"opts"`
	Text            string            `json:"text"`
	NameText        string            `json:"text_name"`
	Writes          bool              `json:"writes"`
	Example         string            `json:"example"`
	FormerAliases   []FormerAlias     `json:"former_aliases"`
	Alias           map[string]string `json:"-"`
	Hidden          bool              `json:"hidden"`
	ReadOperations  []string          `json:"read_operations"`
	WriteOperations []string          `json:"write_operations"`
	MainCommand     *MainCommand      `json:"main"`
	Who             string            `json:"who"`
	See             string            `json:"see"`
}

type FormerAlias struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Topic struct {
	French  string   `json:"former"`
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	Lines   []string `json:"lines"`
}

type MainCommand struct {
	Rank int      `json:"rank"`
	Keep []string `json:"keep"`
}

type Limits struct {
	MaxText    int     `json:"max_text"`
	MaxRequest int     `json:"max_request"`
	MaxReply   int     `json:"max_reply"`
	DelayS     float64 `json:"delay_s"`
}

type Texts struct {
	Heading       string `json:"heading"`
	StandardInput string `json:"standard_input"`
	Common        string `json:"common"`
}

type Grammar struct {
	Format    int            `json:"format"`
	Protocol  int            `json:"protocol"`
	Limits    Limits         `json:"limits"`
	Codes     map[string]int `json:"codes"`
	Hints     []string       `json:"hints"`
	Texts     Texts          `json:"texts"`
	Topics    []Topic        `json:"topics"`
	Global    []Opt          `json:"global"`
	Commands  []Command      `json:"commands"`
	Constants map[string]int `json:"constants"`

	byName   map[string]*Command
	byFrench map[string]*Command
	families []string
}

const KnownFormat = 1

type family struct {
	Commands []Command `json:"commands"`
}

func Load(files []grammardata.File) (*Grammar, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("grammar without a file")
	}
	var g Grammar
	if err := json.Unmarshal(files[0].Data, &g); err != nil {
		return nil, fmt.Errorf("unreadable grammar file %s: %w", files[0].Name, err)
	}
	if g.Format != KnownFormat {
		return nil, fmt.Errorf("grammar at format %d, this binary reads %d", g.Format, KnownFormat)
	}
	if err := g.gather(files); err != nil {
		return nil, err
	}
	if err := g.index(); err != nil {
		return nil, err
	}
	if err := g.checkTopicsAndGlobals(); err != nil {
		return nil, err
	}
	return &g, nil
}

func (g *Grammar) gather(files []grammardata.File) error {
	declared := map[string]string{}
	for _, f := range files {
		var part family
		if err := json.Unmarshal(f.Data, &part); err != nil {
			return fmt.Errorf("unreadable grammar file %s: %w", f.Name, err)
		}
		for _, c := range part.Commands {
			if first, ok := declared[c.Name]; ok {
				return fmt.Errorf("command %q declared in %s and in %s", c.Name, first, f.Name)
			}
			declared[c.Name] = f.Name
		}
		g.Commands = append(g.Commands, part.Commands...)
	}
	if len(g.Commands) == 0 {
		return fmt.Errorf("grammar without a command")
	}
	return nil
}

func (g *Grammar) index() error {
	g.byName = make(map[string]*Command, len(g.Commands))
	g.byFrench = make(map[string]*Command, len(g.Commands))
	views := map[string]bool{}
	for i := range g.Commands {
		c := &g.Commands[i]
		if c.Name == "" {
			return fmt.Errorf("command #%d without a name", i)
		}
		c.canonicalize()
		g.byName[c.Name] = c
		g.byFrench[c.French] = c
		if !views[c.Family] {
			views[c.Family] = true
			g.families = append(g.families, c.Family)
		}
		for _, o := range c.Opts {
			if len(o.Flags) == 0 {
				return fmt.Errorf("option %q of %q without a flag", o.Name, c.Name)
			}
		}
	}
	return nil
}

func (g *Grammar) checkTopicsAndGlobals() error {
	for i := range g.Topics {
		su := &g.Topics[i]
		su.French = formerOr(su.French, su.Name)
		if su.Name == "" || g.byName[su.Name] != nil || g.byName[su.French] != nil {
			return fmt.Errorf("help topic %q without a name, or homonym of a command", su.Name)
		}
	}
	for i := range g.Global {
		g.Global[i].canonicalize()
		if o := g.Global[i]; len(o.Flags) == 0 {
			return fmt.Errorf("common option %q without a flag", o.Name)
		}
	}
	return nil
}

func formerOr(former, current string) string {
	if former != "" {
		return former
	}
	return current
}

func formerListOr(former, current []string) []string {
	if len(former) > 0 {
		return former
	}
	return current
}

func (o *Opt) canonicalize() {
	o.French = formerOr(o.French, o.Name)
	o.FrenchFlags = formerListOr(o.FrenchFlags, o.Flags)
	o.FrenchChoices = formerListOr(o.FrenchChoices, o.Choices)
}

func (c *Command) canonicalize() {
	c.French = formerOr(c.French, c.Name)
	for i := range c.Args {
		a := &c.Args[i]
		a.French = formerOr(a.French, a.Name)
		a.FrenchChoices = formerListOr(a.FrenchChoices, a.Choices)
	}
	for i := range c.Opts {
		c.Opts[i].canonicalize()
	}
	if len(c.FormerAliases) > 0 {
		c.Alias = make(map[string]string, len(c.FormerAliases))
		for _, p := range c.FormerAliases {
			c.Alias[p.From] = p.To
		}
	}
}

var (
	one      sync.Once
	fallback *Grammar
	errDeft  error
)

func Embedded() (*Grammar, error) {
	one.Do(func() {
		files, err := grammardata.Files()
		if err != nil {
			errDeft = err
			return
		}
		fallback, errDeft = Load(files)
	})
	return fallback, errDeft
}

func (g *Grammar) Constant(name string) int {
	if v, ok := g.Constants[name]; ok {
		return v
	}
	return map[string]int{"read_default": 10, "read_next": 50}[name]
}

func (g *Grammar) MainCommands() []*Command {
	var ps []*Command
	for i := range g.Commands {
		if g.Commands[i].MainCommand != nil {
			ps = append(ps, &g.Commands[i])
		}
	}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].MainCommand.Rank < ps[j].MainCommand.Rank })
	return ps
}

func (g *Grammar) Command(name string) *Command { return g.byName[g.Resolve(name)] }

func (g *Grammar) Resolve(name string) string {
	if g.byName[name] != nil {
		return name
	}
	if c := g.byFrench[name]; c != nil {
		return c.Name
	}
	if canon, ok := EnglishAliases[name]; ok && g.byName[canon] != nil {
		return canon
	}
	if canon, ok := FormerNames[name]; ok && g.byName[canon] != nil {
		return canon
	}
	return name
}

func (g *Grammar) Writing(name string, argv []string) bool {
	canon := g.Resolve(name)
	c := g.byName[canon]
	if c == nil || !c.Writes {
		return false
	}
	if canon == "doc" || canon == "file" {
		r, err := g.Parse(argv)
		if err != nil || r.Command != canon {
			return true
		}
		target := r.Args.String("target")
		if v, ok := pyInt(hashNumber(target)); ok && !isNegative(v) {
			return false
		}
		return true
	}
	if len(c.ReadOperations) == 0 && len(c.WriteOperations) == 0 {
		return true
	}
	r, err := g.Parse(argv)
	if err != nil || r.Command != canon {
		return true
	}
	operation := r.Args.String("operation")
	if len(c.WriteOperations) > 0 {
		return slices.Contains(c.WriteOperations, operation)
	}
	for _, l := range c.ReadOperations {
		if operation == l {
			return false
		}
	}
	return true
}

func (c *Command) Method() string {
	b := []byte(c.Name)
	for i, x := range b {
		if x == '-' {
			b[i] = '_'
		}
	}
	return string(b)
}

func (o *Opt) last() string { return o.Flags[len(o.Flags)-1] }

func (o *Opt) valueOrName() string {
	if o.Value != "" {
		return o.Value
	}
	return o.Name
}

type UsageError struct {
	Reason  string
	Command string
	// Code and Name are what the usage totals keep of the refusal. Name is the
	// option or argument as the grammar declares it, never a typed word. Code
	// "": no reason of the closed list fits (a length, a count).
	Code apiv3.UsageReason
	Name string
	Fix  string
}

func (e *UsageError) Error() string { return e.Reason }

func (e *UsageError) Line() string {
	tail := "odea help"
	if e.Command != "" {
		tail = "odea help " + e.Command
	}
	if e.Fix != "" {
		tail = e.Fix + " · " + tail
	}
	return "usage: " + e.Reason + " → " + tail
}

func usage(cmd, format string, a ...any) *UsageError {
	return &UsageError{Reason: fmt.Sprintf(format, a...), Command: cmd}
}
