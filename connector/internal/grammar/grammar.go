// Package grammar carries the grammar of the `odea` command: the table of
// commands (an embedded JSON datum), the parsing of arguments, the
// revalidation on the service side and the help.
//
// The table comes from the files of `connector/grammar/`, embedded by the
// package `grammardata`: one file per family of commands and `shared.json`,
// assembled in a fixed order.
package grammar

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	grammardata "odea/connector/grammar"
	"odea/shared/apiv3"
)

// Exit codes of the command.
const (
	OK          = 0
	REFUSAL     = 1
	USAGE       = 2
	UNREACHABLE = 3
)

// Argument and option types.
const (
	TypeString = "string"
	TypeInt    = "int"
	TypeChoice = "choice"
	TypeFlag   = "flag"
)

// Text of a command: the standard input is required or optional.
const (
	TextRequired = "required"
	TextOptional = "optional"
)

// Every command, argument, option and choice has a canonical English name, the
// one the binary dispatches on, puts on the local socket, and prints in the
// help and the usage messages. The French name it had before stays accepted,
// nothing more. In the JSON, `name`, `flags` and `choices` hold the English
// form; `former`, `former_flags` and `former_choices` the French one, when it
// differs. Load copies the current value into the French field when absent.

// Arg is a positional. `Rest`: it takes all remaining words, joined by
// spaces; `Multiple`: a list (the remaining positionals).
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
	// Max: maximum length, in characters; 0: none.
	Max int `json:"max"`
}

// Opt is an option. Type `flag`: without a value; `Multiple`: repeatable.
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
	// Max, maximum length of each value (0: none); MaxCount, maximum number
	// of values of a repeatable option; Truncates, the value that is too long
	// is cut, with a warning, instead of being refused (the summary only,
	// the owner's decision).
	Max       int  `json:"max"`
	MaxCount  int  `json:"max_count"`
	Truncates bool `json:"truncates"`
}

// Command is an entry of the table.
type Command struct {
	French   string `json:"former"`
	Name     string `json:"name"`
	Family   string `json:"family"`
	Summary  string `json:"summary"`
	Args     []Arg  `json:"args"`
	Opts     []Opt  `json:"opts"`
	Text     string `json:"text"` // "" | "required" | "optional"
	NameText string `json:"text_name"`
	Writes   bool   `json:"writes"`
	Example  string `json:"example"`
	// FormerAliases: French words typed in place of a choice, and the French
	// choice they stand for; Load keeps them in `Alias`.
	FormerAliases []FormerAlias     `json:"former_aliases"`
	Alias         map[string]string `json:"-"`
	// Hidden: a command absent from the list of `odea help`; its detailed
	// help remains.
	Hidden bool `json:"hidden"`
	// ReadOperations: for a writing command whose `operation` positional also
	// selects reads (work, block), the operations that only read. Empty:
	// the whole command decides.
	ReadOperations []string `json:"read_operations"`
	// MainCommand: nil, the command is not a main one; otherwise its rank at
	// the head of `odea help` ("Getting started:") and in the welcome
	// sheet, and the options kept in its short form.
	MainCommand *MainCommand `json:"main"`
	// Who: who can use the command and within which limits, a line drawn
	// from the server's guard; `odea help <command>` shows it under the
	// summary. Empty: nothing more to say.
	Who string `json:"who"`
	// See: a cross-reference line (`odea help rendering: …`), shown by `odea
	// help <command>` after standard input. Empty: no reference.
	See string `json:"see"`
}

// FormerAlias: the French word `From` stands for the French choice `To`.
type FormerAlias struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Topic: a help topic that is not a command (`odea help rendering`); the
// list of `odea help` announces it. `former` holds its French name, which stays
// accepted.
type Topic struct {
	French  string   `json:"former"`
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	Lines   []string `json:"lines"`
}

// MainCommand: the rank (1, 2, …) and the options the short form keeps
// besides the required ones (`ShortSynopsis`).
type MainCommand struct {
	Rank int      `json:"rank"`
	Keep []string `json:"keep"`
}

// Limits taken from the local protocol.
type Limits struct {
	MaxText    int     `json:"max_text"`
	MaxRequest int     `json:"max_request"`
	MaxReply   int     `json:"max_reply"`
	DelayS     float64 `json:"delay_s"`
}

// Texts of the general help (the three header lines).
type Texts struct {
	Heading       string `json:"heading"`
	StandardInput string `json:"standard_input"`
	Common        string `json:"common"`
}

// Grammar is the whole table.
type Grammar struct {
	Format   int            `json:"format"`
	Protocol int            `json:"protocol"`
	Limits   Limits         `json:"limits"`
	Codes    map[string]int `json:"codes"`
	Hints    []string       `json:"hints"`
	Texts    Texts          `json:"texts"`
	Topics   []Topic        `json:"topics"`
	Global   []Opt          `json:"global"`
	Commands []Command      `json:"commands"`
	// Constants: `read_default`, `read_next`.
	Constants map[string]int `json:"constants"`

	byName   map[string]*Command
	byFrench map[string]*Command
	families []string
}

// KnownFormat is the version of the JSON format this binary can read.
const KnownFormat = 1

// family is the shape of a file of commands.
type family struct {
	Commands []Command `json:"commands"`
}

// Load assembles the grammar from its files, in the order given, and checks
// it. The first file is the shared one (everything but the commands); each
// other file adds its commands. A command declared twice is refused, naming
// both files.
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

// gather appends the commands of every file, refusing a command declared in
// two files.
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

// index canonicalizes the commands and builds the lookup tables.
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

// checkTopicsAndGlobals canonicalizes the help topics and the common options.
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

// formerOr returns the former value, or the current one when the file gives
// no former (the name did not change).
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

// Embedded returns the grammar embedded in the binary.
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

// Constant: a constant of the grammar, otherwise its default value
// (`read_default` = 10, `read_next` = 50).
func (g *Grammar) Constant(name string) int {
	if v, ok := g.Constants[name]; ok {
		return v
	}
	return map[string]int{"read_default": 10, "read_next": 50}[name]
}

// MainCommands returns the main commands, by rank.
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

// Command returns the definition of a command (canonical name, French name or
// synonym), or nil.
func (g *Grammar) Command(name string) *Command { return g.byName[g.Resolve(name)] }

// Resolve returns the canonical name of a command (or `name` as is): its French
// name, an English synonym or a former name leads there too.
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

// Writing says whether the call `argv` (the words after `odea`, command
// `name` included) writes to Odea: the command is marked `writes`, unless its
// operation, read through the full parsing of the arguments (never from the
// first word found), is one of its `read_operations`. An unreadable call is
// judged like the command (fail closed).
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
		if v, ok := pyInt(strings.TrimPrefix(target, "#")); ok && !isNegative(v) {
			return false
		}
		return true
	}
	if len(c.ReadOperations) == 0 {
		return true
	}
	r, err := g.Parse(argv)
	if err != nil || r.Command != canon {
		return true
	}
	operation := r.Args.String("operation")
	for _, l := range c.ReadOperations {
		if operation == l {
			return false
		}
	}
	return true
}

// Method is the name of the operation's method (`withdraw-request` →
// `withdraw_request`).
func (c *Command) Method() string {
	b := []byte(c.Name)
	for i, x := range b {
		if x == '-' {
			b[i] = '_'
		}
	}
	return string(b)
}

// last is the flag printed by the help and the usage messages: the English
// one.
func (o *Opt) last() string { return o.Flags[len(o.Flags)-1] }

func (o *Opt) valueOrName() string {
	if o.Value != "" {
		return o.Value
	}
	return o.Name
}

// UsageError is a usage error: one line, and what to do.
type UsageError struct {
	Reason  string
	Command string // "": general help
	// Code and Name are what the usage totals keep of the refusal. Name is the
	// option or argument as the grammar declares it, never a typed word. Code
	// "": no reason of the closed list fits (a length, a count).
	Code apiv3.UsageReason
	Name string
	Fix  string
}

func (e *UsageError) Error() string { return e.Reason }

// Line is the printed line: `usage: <reason> → odea help [<command>]`.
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
