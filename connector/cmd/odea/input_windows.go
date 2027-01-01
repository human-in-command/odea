//go:build windows

package main

import "golang.org/x/sys/windows"

// GetConsoleCP returns 0 without a console: the ANSI page (GetACP) then applies.
func entryPages() []int {
	k := windows.NewLazySystemDLL("kernel32.dll")
	var pages []int
	for _, f := range []string{"GetConsoleCP", "GetACP"} {
		if p, _, _ := k.NewProc(f).Call(); p != 0 {
			pages = append(pages, int(p))
		}
	}
	return pages
}
