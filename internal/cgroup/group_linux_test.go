package cgroup

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestMembers(t *testing.T) {
	a, b := os.Getpid()+10, os.Getpid()+11
	x, y := strconv.Itoa(a), strconv.Itoa(b)
	for _, test := range []struct {
		got   []string
		owned []int
		ok    bool
	}{
		{[]string{y, x}, []int{a, b}, true},
		{[]string{x, y}, []int{a}, false},
		{[]string{x}, []int{a, b}, false},
		{[]string{x, x}, []int{a, b}, false},
		{[]string{x, x}, []int{a, a}, false},
		{[]string{"0"}, []int{0}, false},
		{[]string{strconv.Itoa(os.Getpid())}, []int{os.Getpid()}, false},
		{nil, nil, false},
	} {
		if matches(test.got, test.owned) != test.ok {
			t.Error(test)
		}
	}
}

// Synchronize on a pipe, without assuming anything about startup speed.
func TestHelper(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-2] != "--" {
		return
	}
	switch os.Args[len(os.Args)-1] {
	case "unreadable":
		if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
			t.Fatal(err)
		}

	}
	fmt.Println("ready")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(0)
}

func child(t *testing.T, g *Group, kind string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelper$", "--", kind)
	if kind == "retitled" {
		cmd = exec.Command("perl", "-e", `$0="worker"; $|=1; print "ready\n"; scalar <STDIN>`)
	}
	cmd.Env = []string{}
	if kind != "empty" {
		cmd.Env = []string{"FIXTURE=running"}
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if g == nil {
		err = cmd.Start()
	} else {
		err = g.Start(cmd)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	if s, err := bufio.NewReader(out).ReadString('\n'); err != nil || s != "ready\n" {
		t.Fatalf("helper did not start: %q %v", s, err)
	}
	return cmd
}

func TestPrivateGroup(t *testing.T) {
	if os.Getenv("BORDERLINE_TEST_CGROUP") != "1" {
		t.Skip("set BORDERLINE_TEST_CGROUP=1 in a delegated cgroup v2 leaf")
	}
	g, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := g.Close(); err != nil {
			t.Error(err)
		}
	})
	browser := child(t, nil, "browser")
	var children []*exec.Cmd
	var ids []int
	for _, kind := range []string{"empty", "retitled", "unreadable"} {
		cmd := child(t, g, kind)
		children = append(children, cmd)
		ids = append(ids, cmd.Process.Pid)
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", cmd.Process.Pid))
		if err == nil && strings.Contains(string(b), "FIXTURE=running") {
			t.Fatalf("%s still visible", kind)
		}
	}
	if err := g.Kill(ids[0]); err == nil {
		t.Fatal("accepted incomplete membership")
	}
	if err := g.Kill(ids...); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range children {
		if err := cmd.Wait(); err == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
			t.Errorf("unexpected exit: %v", err)
		}
	}
	if err := browser.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatal(err)
	}
}
