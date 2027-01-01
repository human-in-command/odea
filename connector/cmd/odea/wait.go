package main

import (
	"fmt"
	"io"

	"odea/connector/internal/contract"
	"odea/connector/internal/grammar"
	"odea/connector/internal/tools"
)

func runWait(m contract.Machine, argv []string, output io.Writer) int {
	for _, o := range tools.All(m, nil, nil) {
		if v, ok := o.(contract.Watch); ok {
			return v.Wait(argv, output)
		}
	}
	_, _ = fmt.Fprintln(output, "odea wait: no tool of this machine knows how to watch at rest.")
	return grammar.USAGE
}
