package ui

import (
	"errors"
	"os/exec"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/procs"
)

// opener is the program that opens a file with what the person uses for it.
const opener = "xdg-open"

// patienceWithBrowser is how long it may take to say that it can't.
const patienceWithBrowser = 3 * time.Second

// openInBrowser opens a file of Border-line's own. The browser is the person's, so
// it gets no mark, and nothing ends it when a tile or the window closes.
func openInBrowser(file string, env []string) error {
	at, err := exec.LookPath(opener)
	if err != nil {
		return errors.New("there is no " + opener + " here")
	}
	cmd := exec.Command(at, file)
	cmd.Env, cmd.Dir = procs.Unmarked(env), "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		return err
	case <-time.After(patienceWithBrowser):
		return nil // some browsers run in it until they are closed
	}
}
