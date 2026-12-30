package service

import (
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
	kin := []int{os.Getpid()} // so that only the mark can tell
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
	if !byAgent(cmd.Process.Pid, []int{os.Getpid()}) {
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
