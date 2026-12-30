package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/procs"
)

// The test program plays the other programs too. BL_PLAY says which one.
func TestMain(m *testing.M) {
	socket, out := os.Getenv("BL_SOCKET"), os.Getenv("BL_OUT")
	switch os.Getenv("BL_PLAY") {
	case "ask": // says what the service answered
		say(out, answer(socket))
	case "slip": // starts one that keeps nothing of where it came from, and ends
		child := play("late", socket, out, &syscall.SysProcAttr{Setsid: true})
		child.Env = append(child.Env, "BL_PARENT="+strconv.Itoa(os.Getpid()))
		_ = child.Start()
	case "late": // asks once its parent is gone
		for strconv.Itoa(os.Getppid()) == os.Getenv("BL_PARENT") {
			time.Sleep(time.Millisecond)
		}
		say(out, answer(socket))
	case "leave": // starts one that ends after it has
		child := play("end", socket, out, nil)
		_ = child.Start()
		say(out, strconv.Itoa(child.Process.Pid))
	case "end":
		time.Sleep(100 * time.Millisecond)
	case "wait":
		time.Sleep(20 * time.Second)
	case "start": // starts the service without the mark that it has itself
		child := play("service", socket, out, nil)
		_ = child.Run()
	case "service": // says why the service would not start
		lonely = time.Second
		err := Serve(context.Background(), socket, "v1", nil)
		say(out, fmt.Sprint(err))
	default:
		os.Exit(m.Run())
	}
}

// play is this program as another one, with an environment of its own.
func play(as, socket, out string, how *syscall.SysProcAttr) *exec.Cmd {
	cmd := exec.Command("/proc/self/exe")
	cmd.Env = []string{"BL_PLAY=" + as, "BL_SOCKET=" + socket, "BL_OUT=" + out}
	cmd.SysProcAttr = how
	return cmd
}

// say puts text into a file, all at once.
func say(file, text string) {
	_ = os.WriteFile(file+".new", []byte(text), 0o600)
	_ = os.Rename(file+".new", file)
}

func answer(socket string) string {
	_, running, err := Windows(socket)
	return fmt.Sprintf("running %v, %v", running, err)
}

func (s *boards) heard(file string) string {
	s.t.Helper()
	var text []byte
	s.until("an answer", func() bool {
		var err error
		text, err = os.ReadFile(file)
		return err == nil
	})
	return string(text)
}

// An agent runs as the person, and could type its own yes. So the service turns
// away what a tool of its windows started, also when that has got rid of its
// environment and of its parent.
func TestAProgramFromAToolIsTurnedAway(t *testing.T) {
	s := serve(t)
	for _, as := range []string{"ask", "slip"} {
		out := filepath.Join(t.TempDir(), "out")
		cmd := play(as, s.socket, out, &syscall.SysProcAttr{Setsid: true})
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		if got := s.heard(out); !strings.Contains(got, notForAgents) {
			t.Errorf("%s: %s", as, got)
		}
	}
	if len(s.made) != 0 {
		t.Error("a window was made")
	}
}

// The mark that tools get tells too, for the tools of other windows.
func TestTheMarkOfATool(t *testing.T) {
	kin := []proc{at(os.Getpid())} // so that only the mark can tell
	// A large environment takes Linux longer to put in place, and the mark
	// comes last in it.
	var pad []string
	for i := range 2000 {
		pad = append(pad, "BL_PAD"+strconv.Itoa(i)+"=x")
	}
	// Right after its start a program can seem to have no environment, so this
	// looks at many of them at that moment.
	for i := range 600 {
		mark, want := []string{"", procs.Variable + "=", procs.Variable + "=abc"}[i%3], i%3 == 2
		cmd := play("wait", "", "", nil)
		cmd.Env = append(cmd.Env, pad...)
		if mark != "" {
			cmd.Env = append(cmd.Env, mark)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if got := byAgent(cmd.Process.Pid, kin); got != want {
			env, _ := procs.Environ(cmd.Process.Pid)
			line, _ := os.ReadFile("/proc/" + strconv.Itoa(cmd.Process.Pid) + "/cmdline")
			t.Errorf("%q, start %d: %v; then %d bytes, stat %v, %q", mark, i, got, len(env), stat(cmd.Process.Pid), line)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}

// Without any environment there is no mark to find, so that is not let in.
func TestAProgramWithoutAnEnvironmentIsTurnedAway(t *testing.T) {
	cmd := exec.Command("sleep", "10")
	cmd.Env = []string{}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	if !byAgent(cmd.Process.Pid, []proc{at(os.Getpid())}) {
		t.Error("it was let in")
	}
}

// What the service has adopted is waited for when it has ended.
func TestTheAdoptedAreWaitedFor(t *testing.T) {
	serve(t)
	out := filepath.Join(t.TempDir(), "out")
	if err := play("leave", "", out, &syscall.SysProcAttr{Setsid: true}).Run(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(b))
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
		reap()
		if len(stat(pid)) == 0 {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("it is still there: %v", stat(pid))
		}
	}
}

func TestAnAgentCannotStartTheService(t *testing.T) {
	t.Setenv(procs.Variable, "abc")
	err := Serve(t.Context(), filepath.Join(t.TempDir(), "s.sock"), "v1", nil)
	if err == nil || err.Error() != notForAgents {
		t.Error(err)
	}
}

// A tool could start the service with its mark taken away. Then what the tool
// starts would be among the programs that started the service.
func TestAServiceThatAToolStartedEnds(t *testing.T) {
	dir, err := os.MkdirTemp("", "bl-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	out := filepath.Join(dir, "out")
	cmd := play("start", filepath.Join(dir, "s.sock"), out, nil)
	cmd.Env = append(cmd.Env, procs.Variable+"=abc")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != notForAgents {
		t.Errorf("%q", b)
	}
}

// The number of a program that started the service can go to another one once
// it has ended. That one is not taken for it.
func TestANumberCountsOnlyForItsProgram(t *testing.T) {
	cmd := exec.Command("sleep", "10")
	cmd.Env = []string{}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	pid := cmd.Process.Pid
	if !byAgent(pid, []proc{{pid: pid, start: "1"}}) {
		t.Error("it was let in")
	}
	if byAgent(pid, []proc{at(pid)}) {
		t.Error("the program itself was not known")
	}
}

// What has more programs above it than are looked at is not let in.
func TestALongLineIsTurnedAway(t *testing.T) {
	dir := t.TempDir()
	script, ready := filepath.Join(dir, "line"), filepath.Join(dir, "ready")
	body := "#!/bin/sh\nif [ \"$1\" -gt 0 ]; then \"$0\" $(($1 - 1)); true; else echo $$ > " + ready + "; sleep 20; fi\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, strconv.Itoa(deepest+5))
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()
	var pid int
	for end := time.Now().Add(20 * time.Second); pid == 0; time.Sleep(10 * time.Millisecond) {
		b, _ := os.ReadFile(ready)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		if time.Now().After(end) {
			t.Fatal("the line did not start")
		}
	}
	if !byAgent(pid, []proc{at(os.Getpid())}) {
		t.Error("it was let in")
	}
}
