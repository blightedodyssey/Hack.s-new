// Package check runs a command of the person's choice and writes down what came
// of it. That is a receipt. Agents say that the tests pass, and each tool reports
// a failed command in its own way. A receipt is the same for all of them, and no
// agent can write one: it has the command, the files that it ran on, and how each
// run ended.
//
// It knows no window and no agent, and it asks nobody. Whoever uses it has shown
// the person the command and what Look has found, and has their yes.
package check

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

const (
	// Shell is what reads the command.
	Shell = "/bin/sh"
	// longest is how much of the end of the output is kept, in bytes.
	longest = 8 << 10
	// grace is how long a command may take to end after it was told to.
	grace = 1500 * time.Millisecond
	// leftover is how long to go on reading after the command itself has ended.
	leftover = 500 * time.Millisecond
	// MaxCommand is longer than any command that a person would read.
	MaxCommand = 2000
	// MinShows is the shortest text that can stand for a bug. Less is in the
	// output of anything.
	MinShows = 8
)

// Command is what is run.
type Command struct {
	Line  string        // for Shell
	Dir   string        // where it starts
	Env   []string      // see Env
	Shows string        // the text that the bug prints, or "" when every failure counts
	Limit time.Duration // for one run
}

// Bad says why a command can't be shown and run as it is, or "".
func Bad(line, shows string) string {
	switch {
	case strings.TrimSpace(line) == "":
		return "Name a command."
	case len(line) > MaxCommand:
		return fmt.Sprintf("The command is longer than %d characters. Put it into a script in the copy, and run that.", MaxCommand)
	case textsafe.Reveal(line) != line, strings.Contains(line, "\n"):
		return "The command has to be one line without hidden characters. Put anything longer into a script in the copy, and run that."
	case shows != "" && (textsafe.Reveal(shows) != shows || strings.Contains(shows, "\n")):
		return "The text of the failure has to be a part of one line, without hidden characters."
	case shows != "" && len(strings.TrimSpace(shows)) < MinShows:
		return fmt.Sprintf("The text of the failure needs %d characters or more. Take one that only this bug prints.", MinShows)
	}
	return ""
}

// Env is the environment for a check: as given, but for a terminal that shows no
// colors, because a color in the middle of a text would hide it from Shows. A
// folder in PATH without its beginning would be one in the copy, where an agent can
// put a program with any name.
func Env(from []string) []string {
	ours := []string{"TERM", "COLORTERM", "NO_COLOR", "FORCE_COLOR", "CLICOLOR_FORCE", "PATH"}
	var path string
	env := slices.DeleteFunc(slices.Clone(from), func(kv string) bool {
		k, v, _ := strings.Cut(kv, "=")
		if k == "PATH" {
			path = v
		}
		return slices.Contains(ours, k)
	})
	dirs := slices.DeleteFunc(strings.Split(path, ":"), func(d string) bool { return !strings.HasPrefix(d, "/") })
	return append(env, "TERM=dumb", "NO_COLOR=1", "PATH="+strings.Join(dirs, ":"))
}

// Run is one time that a command ran.
type Run struct {
	Exit  int           `json:"exit"`
	Cut   string        `json:"cut,omitempty"`   // why it has no exit code: it did not start, or did not get to its end
	Found bool          `json:"found,omitempty"` // the output has the text of the bug
	Took  time.Duration `json:"took"`
	// Output is the end of what it printed. Receipt.Add leaves it out of a run that
	// went like one before it.
	Output string `json:"output,omitempty"`
}

// Passed reports whether it ended by itself and well.
func (r Run) Passed() bool { return r.Cut == "" && r.Exit == 0 }

// Run runs the command once. When ctx is done, or the time is over, the command
// ends with everything that it has started. So does what it leaves running.
func (c Command) Run(ctx context.Context) Run {
	cmd := exec.Command(Shell, "-c", c.Line)
	cmd.Dir, cmd.Env = c.Dir, c.Env
	cmd.WaitDelay = leftover
	tool := procs.Mark(cmd)
	out := &end{want: []byte(c.Shows)}
	cmd.Stdout, cmd.Stderr = out, out
	begin := time.Now()
	if err := tool.Start(); err != nil {
		return Run{Cut: "It could not be started: " + err.Error()}
	}
	done, ended := make(chan struct{}), make(chan error, 1)
	go func() {
		err := cmd.Wait()
		close(done)
		ended <- err
	}()
	over := time.NewTimer(c.Limit)
	defer over.Stop()
	var r Run
	select {
	case <-done:
	case <-over.C:
		r.Cut = "It was stopped after " + Long(c.Limit) + "."
	case <-ctx.Done():
		r.Cut = "It was stopped."
	}
	r.Took = time.Since(begin)
	wait := time.Duration(0)
	if r.Cut != "" {
		wait = grace
	}
	tool.Stop(syscall.SIGTERM, done, wait)
	var err error
	select {
	case err = <-ended:
	case <-time.After(leftover + time.Second):
		// Not even a kill ends it, as in a broken network drive.
	}
	r.Output, r.Found = out.text()
	if r.Cut != "" {
		return r
	}
	var failed *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay): // that is only about what it left behind
	case errors.As(err, &failed) && failed.ExitCode() >= 0:
		r.Exit = failed.ExitCode()
	default: // ended by a signal, or not to be told
		r.Cut = "It ended without an exit code: " + err.Error()
	}
	return r
}

// Long is a time in words.
func Long(d time.Duration) string {
	n, unit := int(d.Round(time.Second)/time.Second), "second"
	if n >= 60 && n%60 == 0 {
		n, unit = n/60, "minute"
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}
