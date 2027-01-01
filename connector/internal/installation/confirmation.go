package installation

import (
	"bufio"
	"io"
	"os"
	"strings"
)

// A pipe, a file and the null device are not terminals, though the null device is a
// character device too: the check is the terminal system call, portable across Linux, macOS and Windows.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && f != nil && fileIsTerminal(f)
}

// Ticking is done by a human at a terminal, on standard input only. Never a fallback to
// the console (/dev/tty, CONIN$): under Git Bash stdin is a pipe while a console exists,
// and the command waited for the prompt forever. A pipe is refused, never read.
func keyboard(e io.Reader) (io.Reader, bool) {
	if isTerminal(e) {
		return e, true
	}
	return nil, false
}

const outsideTerminalRefusal = "No terminal: cleanup must be confirmed by a human. Run `odea install --review` in a terminal, or open the page; nothing was changed."

func (in *installation) refuseOutsideTerminal(d *Detection, dc Decisions, tail func()) int {
	in.say("\n%s", List(d, dc))
	if tail != nil {
		tail()
	}
	in.say("%s", outsideTerminalRefusal)
	return Refusal
}

func (in *installation) text(d *Detection, keyboard io.Reader) (Decisions, bool) {
	dc := DefaultDecisions(d)
	reader := bufio.NewReader(keyboard)
	for {
		in.say("\n%s", List(d, dc))
		in.say("Numbers to toggle, \"name <x>\" for the machine name; Enter to confirm, \"q\" to cancel:")
		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			return dc, false
		}
		if strings.TrimSpace(line) == "q" {
			return dc, false
		}
		fresh, done, err := Prompt(d, dc, line)
		if err != nil {
			in.say("  %v", err)
			continue
		}
		if fresh.MachineName != dc.MachineName && d.verify != nil {
			d.Verification = d.verify(fresh.MachineName)
		}
		dc = fresh
		if done {
			if why := d.nameTaken(dc.MachineName); why != "" {
				in.say("  %s", why)
				continue
			}
			return dc, true
		}
	}
}

// Once the time is over, the installation code is gone: the same command would no longer work.
func (in *installation) startAgain() string {
	if in.token == "" && in.o.Code != "" {
		return "take a new line from Odea, Machines screen"
	}
	return "run the command again"
}

func (in *installation) page(d *Detection, av *Progress) int {
	p := &Page{Again: in.startAgain(), Detection: d, Progress: av, Apply: func(dc Decisions, a *Progress) { in.apply(d, dc, a) }}
	l, address, err := p.Listen()
	if err != nil {
		in.say("local page unavailable (%v): rerun with --text", err)
		return Refusal
	}
	in.say("Installation page: %s", address)
	in.say("(opens once, within %d min; if the browser does not open, paste this URL on this machine)", int(p.Duration.Minutes()))
	if err := OpenBrowser(address); err != nil {
		in.say("  %v", err)
	}
	switch p.Serve(l) {
	case OutcomeValidated:
		return av.View().Code
	case OutcomeExpired:
		in.say("The page closed without confirmation, nothing was changed: %s.", in.startAgain())
	default:
		in.say("Local page stopped with an error: nothing was changed. Rerun with --text.")
	}
	return Refusal
}
