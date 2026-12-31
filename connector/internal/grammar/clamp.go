package grammar

import "fmt"

// Refuses an over-long value before sending: nothing is sent only to be refused wholesale by Odea. Only the summary is cut, with a warning.
// Lengths are those of the text as sent, never shorter than Odea's measure after trimming.
func clamp(cmd *Command, args Args) ([]string, error) {
	excess := func(shows string, max, n int) error {
		return usage(cmd.Name, "%s: %d characters at most (got %d)", shows, max, n)
	}
	for i := range cmd.Args {
		a := &cmd.Args[i]
		if v, ok := args[a.Name]; ok && v.kind == kindString && a.Max > 0 && pyLen(v.str) > a.Max {
			return nil, excess("<"+a.Name+">", a.Max, pyLen(v.str))
		}
	}
	var warn []string
	for i := range cmd.Opts {
		o := &cmd.Opts[i]
		v := args[o.Name]
		if v.kind == kindList {
			if o.MaxCount > 0 && len(v.list) > o.MaxCount {
				return nil, usage(cmd.Name, "%s: %d at most (got %d)", o.last(), o.MaxCount, len(v.list))
			}
			for k, x := range v.list {
				if x.kind == kindString && o.Max > 0 && pyLen(x.str) > o.Max {
					return nil, excess(fmt.Sprintf("%s #%d", o.last(), k+1), o.Max, pyLen(x.str))
				}
			}
			continue
		}
		if v.kind != kindString || o.Max == 0 || pyLen(v.str) <= o.Max {
			continue
		}
		if !o.Truncates {
			return nil, excess(o.last(), o.Max, pyLen(v.str))
		}
		origLen := pyLen(v.str)
		args[o.Name] = ArgValue{kind: kindString, str: string([]rune(v.str)[:o.Max-1]) + "…"}
		warn = append(warn, fmt.Sprintf("%s cut to %d characters (got %d); the detail stays in the text",
			o.last(), o.Max, origLen))
	}
	return warn, nil
}
