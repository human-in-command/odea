package grammar

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"odea/shared/apiv3"
)

// Request is the result of parsing the arguments.
type Request struct {
	Command string
	Args    Args
	JSON    bool
	Session *string
	// Warnings: what the parsing changed (a cut summary), to be said
	// next to the response.
	Warnings []string
	// French: the French words typed in this call (command, flags, choices)
	// that have an English form.
	French []string
}

// value converts an argument or option value (`_valeur` in Python). `french`
// receives the French choice typed in place of the English one (nil: not
// counted).
func (g *Grammar) value(typ string, choices, frenchChoices []string, shows, raw string, cmd *Command, french *[]string) (ArgValue, error) {
	switch typ {
	case TypeInt:
		v, ok := pyInt(strings.TrimPrefix(raw, "#"))
		if !ok {
			return ArgValue{}, fault(apiv3.UsageNotAnInteger, cmd.Name, "%s: an integer is expected (got %s)", shows, pyRepr(raw))
		}
		if isNegative(v) {
			return ArgValue{}, fault(apiv3.UsageNotPositive, cmd.Name, "%s: a positive number is expected", shows)
		}
		return argFromNumber(v), nil
	case TypeChoice:
		typed := raw
		if a, ok := cmd.Alias[raw]; ok {
			raw = a
		}
		for i, x := range choices {
			if x == raw || frenchChoices[i] == raw {
				if typed != x && french != nil {
					*french = append(*french, typed)
				}
				return ArgValue{kind: kindString, str: x}, nil
			}
		}
		return ArgValue{}, fault(apiv3.UsageNotAChoice, cmd.Name, "%s: %s is not one of %s", shows, pyRepr(raw), strings.Join(choices, " | "))
	}
	return ArgValue{kind: kindString, str: raw}, nil
}

func (g *Grammar) argValue(a *Arg, raw string, cmd *Command, french *[]string) (ArgValue, error) {
	v, err := g.value(a.Type, a.Choices, a.FrenchChoices, "<"+a.Name+">", raw, cmd, french)
	return v, about(err, a.Name)
}

func (g *Grammar) optValue(o *Opt, raw string, cmd *Command, french *[]string) (ArgValue, error) {
	v, err := g.value(o.Type, o.Choices, o.FrenchChoices, o.last(), raw, cmd, french)
	return v, about(err, o.Name)
}

func splitEqual(t string) (key string, equal bool, val string) {
	if i := strings.IndexByte(t, '='); i >= 0 {
		return t[:i], true, t[i+1:]
	}
	return t, false, ""
}

func (g *Grammar) unknownCommandUsage(name string) *UsageError {
	if hint, ok := CommandHints[name]; ok {
		return &UsageError{Reason: "unknown command \"" + name + "\"", Code: apiv3.UsageUnknownCommand, Fix: hint}
	}
	var close []string
	start := pyPrefix(name, 3)
	// The English names, which the help lists; the French ones only when
	// none of them matches (the call was typed in French).
	for _, c := range g.Commands {
		if strings.HasPrefix(c.Name, start) && len(close) < 4 {
			close = append(close, c.Name)
		}
	}
	if len(close) == 0 {
		for _, c := range g.Commands {
			if c.French != c.Name && strings.HasPrefix(c.French, start) && len(close) < 4 {
				close = append(close, c.French)
			}
		}
	}
	reason := "unknown command \"" + name + "\""
	if len(close) > 0 {
		reason += " (did you mean: " + strings.Join(close, ", ") + "?)"
	}
	return &UsageError{Reason: reason, Code: apiv3.UsageUnknownCommand}
}

func (g *Grammar) commandOptions(cmd *Command) ([]*Opt, map[string]*Opt) {
	allOf := make([]*Opt, 0, len(cmd.Opts)+len(g.Global))
	for i := range cmd.Opts {
		allOf = append(allOf, &cmd.Opts[i])
	}
	for i := range g.Global {
		allOf = append(allOf, &g.Global[i])
	}
	// Register global flags first so command-specific options (e.g. deliver --json <payload>)
	// take precedence over global flags sharing the same name.
	opts := map[string]*Opt{}
	for i := range g.Global {
		o := &g.Global[i]
		for _, f := range o.Flags {
			opts[f] = o
		}
		for _, f := range o.FrenchFlags {
			opts[f] = o
		}
	}
	for i := range cmd.Opts {
		o := &cmd.Opts[i]
		for _, f := range o.Flags {
			opts[f] = o
		}
		for _, f := range o.FrenchFlags {
			opts[f] = o
		}
	}
	return allOf, opts
}

// Parse: the command's arguments → a Request, or *UsageError.
//
// `--opt value`, `--opt=value`, `--` ends the options; the common options
// (`--json`, `-s <code>`) go anywhere, including before the command; a
// `reste` positional takes all remaining words.
func (g *Grammar) Parse(argv []string) (*Request, error) {
	front, argv := g.leadingGlobals(argv)
	if len(argv) == 0 || isHelpFlag(argv[0]) {
		return &Request{Command: "help", Args: Args{"command": {}}}, nil
	}
	var french []string
	if c := g.byFrench[argv[0]]; c != nil && g.byName[argv[0]] == nil {
		french = append(french, argv[0])
	}
	name := g.Resolve(argv[0])
	cmd := g.byName[name]
	if cmd == nil {
		return nil, g.unknownCommandUsage(name)
	}
	// the common options typed before the command are read with its own.
	words := append(front, argv[1:]...)
	read, err := g.readWords(cmd, words, &french)
	if err != nil {
		return nil, err
	}
	if read.help {
		return &Request{
			Command: "help",
			Args:    Args{"command": {kind: kindString, str: name}},
			French:  french,
		}, nil
	}
	completeStatusState(cmd, &read)
	args, err := g.positionals(cmd, read.positionals, &french)
	if err != nil {
		return nil, withFix(err, positionalFix(name, read.positionals, err))
	}
	if err := completeOptions(cmd, read.values, args); err != nil {
		return nil, err
	}
	g.resolveHelpTopic(name, args)
	warn, err := clamp(cmd, args)
	if err != nil {
		return nil, err
	}
	r := &Request{Command: name, Args: args, Warnings: warn, French: french}
	r.takeCommonOptions(read.values)
	return r, nil
}

// leadingGlobals: the common options typed before the command, with their
// values, and what follows them.
func (g *Grammar) leadingGlobals(argv []string) (front, rest []string) {
	globals := map[string]*Opt{}
	for i := range g.Global {
		for _, f := range g.Global[i].Flags {
			globals[f] = &g.Global[i]
		}
	}
	for len(argv) > 0 {
		key, equal, _ := splitEqual(argv[0])
		o, ok := globals[key]
		if !ok {
			break
		}
		n := 1
		if o.Type != TypeFlag && !equal {
			n = 2
		}
		if n > len(argv) {
			n = len(argv)
		}
		front = append(front, argv[:n]...)
		argv = argv[n:]
	}
	return front, argv
}

func isHelpFlag(word string) bool { return word == "-h" || word == "--help" }

// commandWords: the words that follow a command, sorted into option values and
// positionals.
type commandWords struct {
	values      Args
	positionals []string
	help        bool // -h or --help was met: the rest is not read
}

func (g *Grammar) readWords(cmd *Command, words []string, french *[]string) (commandWords, error) {
	allOf, opts := g.commandOptions(cmd)
	read := commandWords{values: Args{}}
	done := false
	for i := 0; i < len(words); {
		t := words[i]
		i++
		if done || t == "-" || !strings.HasPrefix(t, "-") || negative(t) {
			read.positionals = append(read.positionals, t)
			continue
		}
		if t == "--" {
			done = true
			continue
		}
		if isHelpFlag(t) {
			read.help = true
			return read, nil
		}
		key, equal, val := splitEqual(t)
		key, equal, val = canonicalFlag(opts, key, equal, val)
		o := opts[key]
		if o == nil {
			return read, unknownOptionUsage(cmd.Name, key, allOf)
		}
		if !contains(o.Flags, key) {
			*french = append(*french, key)
		}
		v, used, err := g.readOption(cmd, o, typedOption{key: key, equal: equal, val: val}, words[i:], french)
		if err != nil {
			return read, err
		}
		i += used
		if err := storeOption(read.values, o, v, cmd.Name, key); err != nil {
			return read, err
		}
	}
	return read, nil
}

// typedOption: an option as typed, cut at its `=`.
type typedOption struct {
	key, val string
	equal    bool
}

// readOption: the value of an option; `used` counts the following words it
// takes.
func (g *Grammar) readOption(cmd *Command, o *Opt, typed typedOption, next []string, french *[]string) (v ArgValue, used int, err error) {
	if o.Type == TypeFlag {
		if typed.equal {
			return ArgValue{}, 0, about(fault(apiv3.UsageOptionUnexpectedValue, cmd.Name, "%s takes no value", typed.key), o.Name)
		}
		return ArgValue{kind: kindBool, flag: true}, 0, nil
	}
	val := typed.val
	if !typed.equal {
		if len(next) == 0 {
			return ArgValue{}, 0, about(fault(apiv3.UsageOptionWithoutValue, cmd.Name, "%s expects a value (%s)", typed.key, o.valueOrName()), o.Name)
		}
		val, used = next[0], 1
	}
	v, err = g.optValue(o, val, cmd, french)
	return v, used, choiceFix(err, o, val)
}

// storeOption: a repeatable option accumulates, a flag may be repeated, any
// other option is given once.
func storeOption(values Args, o *Opt, v ArgValue, command, key string) error {
	switch {
	case o.Type == TypeFlag:
		values[o.Name] = v
	case o.Multiple:
		cur := values[o.Name]
		cur.kind = kindList
		cur.list = append(cur.list, v)
		values[o.Name] = cur
	default:
		if _, already := values[o.Name]; already {
			return about(fault(apiv3.UsageOptionRepeated, command, "%s given twice", key), o.Name)
		}
		values[o.Name] = v
	}
	return nil
}

// unknownOptionUsage: the refusal of an option, with the ones the command has.
func unknownOptionUsage(command, key string, allOf []*Opt) *UsageError {
	seenSet := map[string]bool{}
	var knownOnes []string
	for _, x := range allOf {
		if d := x.last(); !seenSet[d] {
			seenSet[d] = true
			knownOnes = append(knownOnes, d)
		}
	}
	sort.Strings(knownOnes) // UTF-8 bytes: same order as code points
	e := fault(apiv3.UsageUnknownOption, command, "unknown option %s for \"%s\" (known: %s)", key, command, strings.Join(knownOnes, " "))
	e.Fix = OptionHints[command][key]
	return e
}

// completeOptions: every option of the command gets an argument, given or
// empty; a required one that is missing is refused.
func completeOptions(cmd *Command, values, args Args) error {
	for i := range cmd.Opts {
		o := &cmd.Opts[i]
		v, present := values[o.Name]
		if o.Required && !present {
			return about(fault(apiv3.UsageOptionRequired, cmd.Name, "%s <%s> is required", o.last(), o.valueOrName()), o.Name)
		}
		switch {
		case present:
			args[o.Name] = v
		case o.Multiple:
			args[o.Name] = ArgValue{kind: kindList}
		case o.Type == TypeFlag:
			args[o.Name] = ArgValue{kind: kindBool, flag: false}
		default:
			args[o.Name] = ArgValue{}
		}
	}
	return nil
}

// resolveHelpTopic: the help is asked about a command under any of its names.
func (g *Grammar) resolveHelpTopic(name string, args Args) {
	if topic, ok := args["command"]; ok && topic.kind == kindString && name == "help" {
		args["command"] = ArgValue{kind: kindString, str: g.Resolve(topic.str)}
	}
}

// takeCommonOptions: `--json` and `-s <code>` carried by the request itself.
func (r *Request) takeCommonOptions(values Args) {
	if b, ok := values["json"]; ok && b.kind == kindBool && b.flag {
		r.JSON = true
	}
	if s, ok := values["session"]; ok && s.kind == kindString {
		val := s.str
		r.Session = &val
	}
}

func (g *Grammar) positionals(cmd *Command, words []string, french *[]string) (Args, error) {
	out := Args{}
	i := 0
	for k := range cmd.Args {
		a := &cmd.Args[k]
		v, next, err := g.consumePositional(cmd, a, words, i, french)
		if err != nil {
			return nil, err
		}
		out[a.Name] = v
		i = next
	}
	if i < len(words) {
		return nil, fault(apiv3.UsageArgumentExtra, cmd.Name, "too many arguments: %s (a text with spaces goes between quotes)",
			pyRepr(strings.Join(words[i:], " ")))
	}
	return out, nil
}

func (g *Grammar) consumePositional(cmd *Command, a *Arg, words []string, i int, french *[]string) (ArgValue, int, error) {
	switch {
	case a.Multiple:
		v, err := g.multiplePositional(cmd, a, words[i:], french)
		return v, len(words), err
	case a.Rest:
		v, err := g.restPositional(cmd, a, words[i:], french)
		return v, len(words), err
	case i >= len(words):
		if a.Optional {
			return ArgValue{}, i, nil
		}
		return ArgValue{}, i, about(fault(apiv3.UsageArgumentMissing, cmd.Name, "<%s> is missing", a.Name), a.Name)
	default:
		v, err := g.argValue(a, words[i], cmd, french)
		return v, i + 1, err
	}
}

func (g *Grammar) multiplePositional(cmd *Command, a *Arg, rest []string, french *[]string) (ArgValue, error) {
	if len(rest) == 0 && !a.Optional {
		return ArgValue{}, about(fault(apiv3.UsageArgumentMissing, cmd.Name, "<%s> is missing (at least one)", a.Name), a.Name)
	}
	l := make([]ArgValue, 0, len(rest))
	for _, m := range rest {
		v, err := g.argValue(a, m, cmd, french)
		if err != nil {
			return ArgValue{}, err
		}
		l = append(l, v)
	}
	return ArgValue{kind: kindList, list: l}, nil
}

func (g *Grammar) restPositional(cmd *Command, a *Arg, rest []string, french *[]string) (ArgValue, error) {
	text := stripPy(strings.Join(rest, " "))
	if text == "" {
		if !a.Optional {
			return ArgValue{}, about(fault(apiv3.UsageArgumentMissing, cmd.Name, "<%s> is missing", a.Name), a.Name)
		}
		return ArgValue{}, nil
	}
	return g.argValue(a, text, cmd, french)
}

// Validate: on the service side, do the arguments that came through the
// socket respect the grammar? Returns the normalized arguments (known keys
// only). Does not trust the command that parsed them.
func (g *Grammar) Validate(name string, raw []byte) (Args, error) {
	cmd := g.byName[name]
	if cmd == nil {
		return nil, &UsageError{Reason: "unknown command \"" + name + "\"", Code: apiv3.UsageUnknownCommand}
	}
	shown := cmd.Name
	var m map[string]json.RawMessage
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || json.Unmarshal(b, &m) != nil || m == nil {
		return nil, fault(apiv3.UsageArgumentMissing, shown, "unreadable arguments (an object is expected)")
	}
	out := Args{}
	for k := range cmd.Args {
		a := &cmd.Args[k]
		val, err := g.validateArg(a, m[a.Name], cmd)
		if err != nil {
			return nil, err
		}
		out[a.Name] = val
	}
	for k := range cmd.Opts {
		o := &cmd.Opts[k]
		val, err := g.validateOpt(o, m[o.Name], cmd)
		if err != nil {
			return nil, err
		}
		out[o.Name] = val
	}
	return out, nil
}

func (g *Grammar) validateArg(a *Arg, v json.RawMessage, cmd *Command) (ArgValue, error) {
	shows := "<" + a.Name + ">"
	if a.Multiple {
		l, ok := unmarshalJSONList(v)
		if !ok || (len(l) == 0 && !a.Optional) {
			return ArgValue{}, about(fault(apiv3.UsageArgumentMissing, cmd.Name, "<%s>: a list is expected", a.Name), a.Name)
		}
		v, err := g.typeListRaw(a.Type, a.Choices, a.FrenchChoices, shows, l, cmd)
		return v, about(err, a.Name)
	}
	if isJSONNull(v) {
		if !a.Optional {
			return ArgValue{}, about(fault(apiv3.UsageArgumentMissing, cmd.Name, "<%s> is missing", a.Name), a.Name)
		}
		return ArgValue{}, nil
	}
	val, err := g.typeOnRaw(a.Type, a.Choices, a.FrenchChoices, shows, v, cmd)
	return val, about(err, a.Name)
}

func (g *Grammar) validateOpt(o *Opt, v json.RawMessage, cmd *Command) (ArgValue, error) {
	if o.Type == TypeFlag {
		return ArgValue{kind: kindBool, flag: isJSONTruthy(v)}, nil
	}
	if o.Multiple {
		if isJSONNull(v) {
			return ArgValue{kind: kindList}, nil
		}
		l, ok := unmarshalJSONList(v)
		if !ok {
			return ArgValue{}, about(fault(apiv3.UsageOptionWithoutValue, cmd.Name, "%s: a list is expected", o.last()), o.Name)
		}
		val, err := g.typeListRaw(o.Type, o.Choices, o.FrenchChoices, o.last(), l, cmd)
		return val, aboutOption(err, o.Name)
	}
	if isJSONNull(v) {
		if o.Required {
			return ArgValue{}, about(fault(apiv3.UsageOptionRequired, cmd.Name, "%s is required", o.last()), o.Name)
		}
		return ArgValue{}, nil
	}
	val, err := g.typeOnRaw(o.Type, o.Choices, o.FrenchChoices, o.last(), v, cmd)
	return val, aboutOption(err, o.Name)
}

func unmarshalJSONList(v json.RawMessage) ([]json.RawMessage, bool) {
	if isJSONNull(v) {
		return nil, false
	}
	var l []json.RawMessage
	if json.Unmarshal(v, &l) != nil || l == nil {
		return nil, false
	}
	return l, true
}

func (g *Grammar) typeListRaw(typ string, choices, frenchChoices []string, shows string, l []json.RawMessage, cmd *Command) (ArgValue, error) {
	r := make([]ArgValue, 0, len(l))
	for _, x := range l {
		y, err := g.typeOnRaw(typ, choices, frenchChoices, shows, x, cmd)
		if err != nil {
			return ArgValue{}, err
		}
		r = append(r, y)
	}
	return ArgValue{kind: kindList, list: r}, nil
}

func isJSONNull(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) == 0 || bytes.Equal(b, []byte("null"))
}

func isJSONTruthy(raw json.RawMessage) bool {
	if isJSONNull(raw) {
		return false
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return false
	}
	return isTruthy(v)
}

func (g *Grammar) typeOnRaw(typ string, choices, frenchChoices []string, shows string, raw json.RawMessage, cmd *Command) (ArgValue, error) {
	b := bytes.TrimSpace(raw)
	if typ == TypeInt {
		var n any
		if len(b) > 0 && b[0] != '"' {
			var num json.Number
			dec := json.NewDecoder(bytes.NewReader(b))
			dec.UseNumber()
			if dec.Decode(&num) == nil {
				if e, ok := jsonInt(string(num)); ok {
					n = e
				}
			}
		}
		if n == nil || isNegative(n) {
			code := apiv3.UsageNotPositive
			if n == nil {
				code = apiv3.UsageNotAnInteger
			}
			return ArgValue{}, fault(code, cmd.Name, "%s: a positive integer is expected", shows)
		}
		return argFromNumber(n), nil
	}
	var s string
	if len(b) == 0 || b[0] != '"' || json.Unmarshal(b, &s) != nil || stripPy(s) == "" || pyLen(s) > 10_000 {
		return ArgValue{}, fault(apiv3.UsageArgumentMissing, cmd.Name, "%s: a text is expected", shows)
	}
	if typ == TypeChoice {
		return g.value(typ, choices, frenchChoices, shows, s, cmd, nil)
	}
	return ArgValue{kind: kindString, str: s}, nil
}

// jsonInt: is a JSON number an integer (Python: `int`, not `float`)?
func jsonInt(s string) (any, bool) {
	if strings.ContainsAny(s, ".eE") {
		return nil, false
	}
	return pyInt(s)
}

func contains(list []string, word string) bool {
	for _, x := range list {
		if x == word {
			return true
		}
	}
	return false
}
