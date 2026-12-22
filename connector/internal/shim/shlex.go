package shim

// The `shlex`-like tokenizer (extracted from bash.go, generic — neither Bash
// nor Odea — and already delimited by its own section comment).
// `AgoraInvocations` (invocations.go) uses it to cut a command line into
// words.

import (
	"errors"
	"strings"
)

// ErrShlex: unclosed quote or escape (`ValueError`).
var ErrShlex = errors.New("shlex")

const (
	punctuation = "();<>|&"
	blanks      = " \t\r\n"
	quotes      = `'"`
)

// Shlex follows `list(shlex.shlex(texte, posix=True,
// punctuation_chars=True))` with `whitespace_split = True` and `commenters =
// ""`.
func Shlex(text string) ([]string, error) {
	lex := &shlexer{input: []rune(text), state: stateBetween}
	var tokens []string
	for {
		tok, err := lex.nextToken()
		if err != nil {
			return nil, err
		}
		if !tok.quoted && tok.text.Len() == 0 {
			return tokens, nil // None: end of iteration
		}
		tokens = append(tokens, tok.text.String())
	}
}

// The states of the tokenizer. Inside quotes, the state is the quote itself.
const (
	stateEnd         rune = 0
	stateBetween     rune = ' '
	stateEscape      rune = '\\'
	stateWord        rune = 'a'
	statePunctuation rune = 'c'
)

// shlexer: what lives from one token to the next.
type shlexer struct {
	input  []rune
	pos    int
	pushed []rune // _pushback_chars (a stack)
	state  rune
}

// shlexToken: the token being read.
type shlexToken struct {
	text        strings.Builder // empty: Python's `self.token` is false
	quoted      bool
	escapedFrom rune // the state an escape goes back to
}

func (s *shlexer) read() (rune, bool) {
	if n := len(s.pushed); n > 0 {
		c := s.pushed[n-1]
		s.pushed = s.pushed[:n-1]
		return c, true
	}
	if s.pos >= len(s.input) {
		return 0, false
	}
	c := s.input[s.pos]
	s.pos++
	return c, true
}

// nextToken: reads characters until the state machine emits a token.
func (s *shlexer) nextToken() (*shlexToken, error) {
	tok := &shlexToken{escapedFrom: stateWord}
	for {
		c, ok := s.read()
		var emit bool
		var err error
		switch s.state {
		case stateEnd:
			emit = true
		case stateBetween:
			emit = s.between(tok, c, ok)
		case '\'', '"':
			err = s.inQuotes(tok, c, ok)
		case stateEscape:
			err = s.escaped(tok, c, ok)
		case stateWord, statePunctuation:
			emit = s.inToken(tok, c, ok)
		}
		if emit || err != nil {
			return tok, err
		}
	}
}

// between: one character read between two tokens; true emits the token.
func (s *shlexer) between(tok *shlexToken, c rune, ok bool) bool {
	switch {
	case !ok:
		s.state = stateEnd
		return true
	case isOneOf(c, blanks):
		return tok.text.Len() > 0 || tok.quoted
	case c == '\\':
		tok.escapedFrom = stateWord
		s.state = stateEscape
	case isOneOf(c, punctuation):
		tok.text.WriteRune(c)
		s.state = statePunctuation
	case isOneOf(c, quotes):
		s.state = c
	default: // word (whitespace_split: everything else)
		tok.text.WriteRune(c)
		s.state = stateWord
	}
	return false
}

// inQuotes: one character read inside quotes.
func (s *shlexer) inQuotes(tok *shlexToken, c rune, ok bool) error {
	tok.quoted = true
	switch {
	case !ok:
		return ErrShlex
	case c == s.state:
		s.state = stateWord
	case c == '\\' && s.state == '"':
		tok.escapedFrom = s.state
		s.state = stateEscape
	default:
		tok.text.WriteRune(c)
	}
	return nil
}

// escaped: the character that follows a backslash.
func (s *shlexer) escaped(tok *shlexToken, c rune, ok bool) error {
	if !ok {
		return ErrShlex
	}
	if keepsBackslash(tok.escapedFrom, c) {
		tok.text.WriteRune(stateEscape)
	}
	tok.text.WriteRune(c)
	s.state = tok.escapedFrom
	return nil
}

// keepsBackslash: inside quotes, a backslash only escapes the quote and
// itself; before anything else it stays in the token.
func keepsBackslash(escapedFrom, c rune) bool {
	return (escapedFrom == '\'' || escapedFrom == '"') && c != stateEscape && c != escapedFrom
}

// inToken: one character read inside a word or a run of punctuation; true
// emits the token.
func (s *shlexer) inToken(tok *shlexToken, c rune, ok bool) bool {
	switch {
	case !ok:
		s.state = stateEnd
		return true
	case isOneOf(c, blanks):
		s.state = stateBetween
		return tok.text.Len() > 0 || tok.quoted
	case s.state == statePunctuation:
		return s.inPunctuation(tok, c)
	default:
		return s.inWord(tok, c)
	}
}

func (s *shlexer) inPunctuation(tok *shlexToken, c rune) bool {
	if isOneOf(c, punctuation) {
		tok.text.WriteRune(c)
		return false
	}
	s.pushed = append(s.pushed, c)
	s.state = stateBetween
	return true
}

func (s *shlexer) inWord(tok *shlexToken, c rune) bool {
	switch {
	case isOneOf(c, quotes):
		s.state = c
	case c == '\\':
		tok.escapedFrom = stateWord
		s.state = stateEscape
	case !isOneOf(c, punctuation):
		tok.text.WriteRune(c)
	default:
		s.pushed = append(s.pushed, c)
		s.state = stateBetween
		return tok.text.Len() > 0 || tok.quoted
	}
	return false
}

func isOneOf(c rune, set string) bool { return strings.ContainsRune(set, c) }
