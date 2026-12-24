// Command scan prints, for each Go file given, its code tokens and its comments, as JSON.
// It is the Go side of tools/comment_proof.py: standard library only, run with `go run`.
//
// Code tokens come from go/scanner without comments, automatic semicolons included, so a
// comment that changes where a semicolon falls (a multi-line /* */) changes the tokens.
// Each comment carries the index of the code token after it and whether a blank line
// separates them, which is what a //go: directive needs to stay attached to its declaration.
package main

import (
	"encoding/json"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"regexp"
)

type fileScan struct {
	Path     string   `json:"path"`
	Tokens   [][3]any `json:"tokens"`
	Comments [][3]any `json:"comments"`
	Error    string   `json:"error,omitempty"`
}

var blankLine = regexp.MustCompile(`\n[ \t\r]*\n`)

func scanFile(path string) fileScan {
	out := fileScan{Path: path, Tokens: [][3]any{}, Comments: [][3]any{}}
	src, err := os.ReadFile(path)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	var problems []string
	onError := func(pos token.Position, msg string) {
		problems = append(problems, fmt.Sprintf("%s: %s", pos, msg))
	}

	var codes []int
	fset := token.NewFileSet()
	file := fset.AddFile(path, -1, len(src))
	var code scanner.Scanner
	code.Init(file, src, onError, 0)
	for {
		pos, tok, lit := code.Scan()
		if tok == token.EOF {
			break
		}
		text := lit
		if text == "" {
			text = tok.String()
		}
		offset := file.Offset(pos)
		codes = append(codes, offset)
		out.Tokens = append(out.Tokens, [3]any{tok.String(), text, false})
	}

	var comments scanner.Scanner
	comments.Init(file, src, onError, scanner.ScanComments)
	for {
		pos, tok, lit := comments.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.COMMENT {
			continue
		}
		start := file.Offset(pos)
		stop := start + len(lit)
		next := len(codes)
		gapEnd := len(src)
		for index, offset := range codes {
			if offset >= stop {
				next = index
				gapEnd = offset
				break
			}
		}
		blank := blankLine.Match(src[stop:gapEnd])
		out.Comments = append(out.Comments, [3]any{lit, next, blank})
	}
	if len(problems) > 0 {
		out.Error = fmt.Sprint(problems)
	}
	return out
}

func main() {
	results := make([]fileScan, 0, len(os.Args)-1)
	for _, path := range os.Args[1:] {
		results = append(results, scanFile(path))
	}
	encoder := json.NewEncoder(os.Stdout)
	if err := encoder.Encode(results); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
