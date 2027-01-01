package claude

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

// The connector only trusts its spawn table: a job it knows and has not stopped; otherwise refusal.

type cliStop struct {
	cmds [][]string
	code int
	err  string
}

func (c *cliStop) execute(cmd []string, _ string, _ []string, _ string, _ time.Duration) (int, string, string, error) {
	c.cmds = append(c.cmds, cmd)
	return c.code, "", c.err, nil
}

func bench510(t *testing.T) (*Claude, *cliStop) {
	b := newBench(t)
	cli := &cliStop{}
	b.c.runCmd = cli.execute
	return b.c, cli
}

func TestTerminateUndeclaredLaunch(t *testing.T) {
	c, cli := bench510(t)
	c.launchedList["abcdef12"] = &launchedConversation{Job: "abcdef12", Key: "k1", Folder: "/d", Binary: "/bin/claude"}
	r, err := c.Terminate(contract.TerminateTarget{Job: "abcdef12", Binary: "/bin/claude", WithoutSession: true})
	if err != nil || r != "claude stop abcdef12" {
		t.Fatalf("%q %v", r, err)
	}
	// `claude stop` alone: never `rm`
	if len(cli.cmds) != 1 || strings.Join(cli.cmds[0], " ") != "/bin/claude stop abcdef12" {
		t.Errorf("commandes : %v", cli.cmds)
	}
	if !c.launchedList["abcdef12"].Terminated {
		t.Error("table : pas marquée terminée")
	}
}

func TestTerminateLaunchRefusal(t *testing.T) {
	c, cli := bench510(t)
	c.launchedList["abcdef12"] = &launchedConversation{Job: "abcdef12", Key: "k1", Terminated: true}
	cases := []struct {
		job, pattern string
	}{
		{"0123456789", "unknown"},
		{"abcdef12", "already stopped"},
		{"", "missing job ID"},
		{"../etc", "missing job ID"},
	}
	for _, x := range cases {
		_, err := c.Terminate(contract.TerminateTarget{Job: x.job, WithoutSession: true})
		if !isRefusal(err) || !strings.Contains(err.Error(), x.pattern) {
			t.Errorf("job %q : %v (refus attendu, « %s »)", x.job, err, x.pattern)
		}
	}
	if len(cli.cmds) != 0 {
		t.Errorf("commandes lancées malgré le refus : %v", cli.cmds)
	}
}

func TestTerminateDeclaredSessionUnchanged(t *testing.T) {
	c, cli := bench510(t)
	r, err := c.Terminate(contract.TerminateTarget{Job: "0123456789", Binary: "/bin/claude"})
	if err != nil || r != "claude stop 0123456789" || len(cli.cmds) != 1 {
		t.Fatalf("%q %v %v", r, err, cli.cmds)
	}
}

func TestTerminateLaunchStopFailure(t *testing.T) {
	b := newBench(t)
	cli := &cliStop{}
	b.c.runCmd = cli.execute
	cli.code, cli.err = 1, "no such job"
	c := b.c
	c.launchedList["abcdef12"] = &launchedConversation{Job: "abcdef12", Key: "k1"}
	inRegistry(b, 4242, "k1")
	if _, err := c.Terminate(contract.TerminateTarget{Job: "abcdef12", WithoutSession: true}); err == nil {
		t.Fatal("échec de claude stop avalé")
	}
	if c.launchedList["abcdef12"].Terminated {
		t.Error("marquée terminée malgré l'échec")
	}
}

// Once the `--bg` job is gone (daemon restarted), `claude stop` fails ("couldn't confirm … was stopped"), though no live process carries the conversation.
// The end then succeeds anyway.
func TestTerminateLaunchVanishedJob(t *testing.T) {
	b := newBench(t)
	cli := &cliStop{}
	b.c.runCmd = cli.execute
	cli.code, cli.err = 1, "couldn't confirm ac049fc2 was stopped — the background "+
		"service may be restarting. Try again in a moment."
	c := b.c
	c.launchedList["ac049fc2"] = &launchedConversation{Job: "ac049fc2",
		Key: "ac049fc2-7919-412b-a91a-02330a6e4b3d", Folder: "/d", Binary: "/bin/claude"}
	r, err := c.Terminate(contract.TerminateTarget{Job: "ac049fc2", Binary: "/bin/claude",
		WithoutSession: true, SessionKey: "ac049fc2-7919-412b-a91a-02330a6e4b3d"})
	if err != nil {
		t.Fatalf("fin en échec malgré un job disparu : %v", err)
	}
	if !strings.Contains(r, "removed from connector wake-ups") || !strings.Contains(r, "conversation ac049fc2…") {
		t.Errorf("détail : %q", r)
	}
	if !c.launchedList["ac049fc2"].Terminated {
		t.Error("table : pas marquée terminée")
	}
}

// Older servers send no key: it then comes from the wake-up table.
func TestTerminateLaunchVanishedJobTableKey(t *testing.T) {
	b := newBench(t)
	cli := &cliStop{code: 1, err: "no such job"}
	b.c.runCmd = cli.execute
	c := b.c
	c.launchedList["abcdef12"] = &launchedConversation{Job: "abcdef12", Key: "k1"}
	r, err := c.Terminate(contract.TerminateTarget{Job: "abcdef12", WithoutSession: true})
	if err != nil {
		t.Fatalf("fin en échec malgré un job disparu : %v", err)
	}
	if !strings.Contains(r, "k1") || !c.launchedList["abcdef12"].Terminated {
		t.Errorf("détail %q, terminée %v", r, c.launchedList["abcdef12"].Terminated)
	}
}

// Without a process primitive (macOS), no blind recovery: a failure of
// `claude stop` stays a failure, the conversation stays wakeable.
func TestTerminateLaunchVanishedJobWithoutPrimitive(t *testing.T) {
	d := t.TempDir()
	c := &Claude{machine: &startsMachine{notCarried: true},
		root: filepath.Join(d, "claude"), stateDir: filepath.Join(d, "etat"),
		readings: map[string]*reading{}, launchedList: map[string]*launchedConversation{}}
	cli := &cliStop{code: 1, err: "no such job"}
	c.runCmd = cli.execute
	c.launchedList["abcdef12"] = &launchedConversation{Job: "abcdef12", Key: "k1"}
	if _, err := c.Terminate(contract.TerminateTarget{Job: "abcdef12", SessionKey: "k1",
		WithoutSession: true}); err == nil {
		t.Fatal("sans primitive, un échec de claude stop reste un échec")
	}
	if c.launchedList["abcdef12"].Terminated {
		t.Error("marquée terminée malgré l'échec")
	}
}

// Live sessions are written to the registry, `~/.claude/sessions/<pid>.json`; their process is alive then.
func inRegistry(b *bench, pid int, key string) {
	c := b.c
	if err := os.MkdirAll(filepath.Join(c.root, "sessions"), 0o700); err != nil {
		b.t.Fatal(err)
	}
	bytesList, _ := json.Marshal(struct {
		PID       int    `json:"pid"`
		SessionID string `json:"sessionId"`
		Kind      string `json:"kind"`
	}{PID: pid, SessionID: key, Kind: "interactive"})
	if err := os.WriteFile(filepath.Join(c.root, "sessions", strconv.Itoa(pid)+".json"),
		bytesList, 0o600); err != nil {
		b.t.Fatal(err)
	}
	b.m.put(pid, true)
}

func isRefusal(err error) bool {
	var r *contract.Refusal
	return errors.As(err, &r)
}
