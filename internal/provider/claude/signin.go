package claude

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// checkLimit is how long "claude auth status" may take. Tests make it shorter.
var checkLimit = 10 * time.Second

// saysSignedOut finds the answer in the output of "claude auth status". That
// is JSON, or words in its text form.
var saysSignedOut = regexp.MustCompile(`(?i)"loggedIn":\s*false|not (logged|signed) in`)

// signedOut asks Claude Code whether nobody is signed in. The JSON connection
// itself only finds out when the first prompt fails. A command that fails for
// another reason is not signed out: the connection will show that reason.
// The command has ended when this returns, also when it hangs or the session
// is closed meanwhile.
func signedOut(o provider.Options, closing <-chan struct{}) bool {
	var out bytes.Buffer
	cmd := exec.Command(o.Command, "auth", "status")
	cmd.Dir, cmd.Env = o.Dir, o.Env
	if home, err := os.UserHomeDir(); o.Limited && err == nil {
		cmd.Dir = home // the project's settings would count here too
	}
	cmd.Stdout, cmd.Stderr = &out, &out
	tool := procs.Mark(cmd)
	cmd.WaitDelay = time.Second // for a helper that keeps the output open
	if tool.Start() != nil {
		return false
	}
	var err error
	done := make(chan struct{})
	go func() {
		err = cmd.Wait()
		close(done)
	}()
	limit := time.NewTimer(checkLimit)
	defer limit.Stop()
	select {
	case <-done:
		return err != nil && saysSignedOut.Match(out.Bytes())
	case <-closing:
	case <-limit.C:
	}
	// Asked to end first: it may be saving a renewed sign-in.
	tool.Stop(syscall.SIGTERM, done, time.Second)
	<-done
	return false
}
