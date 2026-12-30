package procs

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

// start runs a script as a tool. The script prints the number of each process
// it starts, one per line, and count says how many to wait for.
func start(t *testing.T, count int, script string) (tool *Tool, done chan struct{}, pids []int) {
	t.Helper()
	cmd := exec.Command("bash", "-c", script)
	tool = Mark(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := tool.Start(); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(out)
	for len(pids) < count && sc.Scan() {
		n, err := strconv.Atoi(sc.Text())
		if err != nil {
			t.Fatal(err)
		}
		pids = append(pids, n)
	}
	if len(pids) < count {
		t.Fatalf("only %v were started", pids)
	}
	done = make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		for _, p := range pids {
			_ = syscall.Kill(p, syscall.SIGKILL)
		}
	})
	return tool, done, pids
}

// running reports whether a program has not ended yet. One that has shows Z until
// its starter takes note of that, and X for a moment while it does.
func running(pid int) bool {
	f := stat(fmt.Sprintf("/proc/%d", pid))
	return len(f) > 0 && f[0] != "Z" && f[0] != "X"
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited for %s", what)
		}
	}
}

func TestHelpers(t *testing.T) {
	tool, done, pids := start(t, 2, `setsid bash -c 'echo $$; exec sleep 987' & sleep 987 & echo $!; wait`)
	got := tool.Helpers()
	slices.Sort(got)
	slices.Sort(pids)
	if !slices.Equal(got, pids) {
		t.Errorf("%v, want %v and not the tool itself", got, pids)
	}
	tool.Stop(syscall.SIGTERM, done, time.Second)
	if got := tool.Helpers(); got != nil {
		t.Errorf("still %v", got)
	}
}

func TestHelpersEndWithTheTool(t *testing.T) {
	for name, script := range map[string]string{
		"the tool ended first":                         `sleep 987 & echo $!; exit 3`,
		"in its own session":                           `setsid bash -c 'echo $$; exec sleep 987' & wait`,
		"in its own session, and the tool ended first": `setsid bash -c 'echo $$; exec sleep 987' & sleep 0.1`,
		"started with nohup":                           `nohup sleep 987 >/dev/null 2>&1 & echo $!; wait`,
		"ignores every polite signal":                  `setsid bash -c 'trap "" HUP TERM INT; echo $$; while :; do sleep 0.05; done' & wait`,
	} {
		t.Run(name, func(t *testing.T) {
			tool, done, pids := start(t, 1, script)
			if strings.Contains(name, "ended first") {
				<-done
				if !running(pids[0]) {
					t.Fatal("the helper is gone too early, so this proves nothing")
				}
			}
			tool.Stop(syscall.SIGHUP, done, time.Second)
			if running(pids[0]) {
				t.Error("the helper is still running")
			}
			<-done
		})
	}
}

// The person goes on using a browser that a sign-in opened.
func TestTheBrowserIsLeftAlone(t *testing.T) {
	for _, c := range []struct {
		exe, line string
		theirs    bool
	}{
		{"/usr/lib/chromium/chromium", "/usr/lib/chromium/chromium\x00--ozone-platform=wayland\x00https://claude.ai/\x00", true},
		{"/usr/lib/firefox/firefox", "firefox\x00", true},
		{"/opt/zen-browser/zen-bin", "zen\x00", true},
		{"/opt/google/chrome/chrome (deleted)", "/opt/google/chrome/chrome", true},
		{"/opt/google/chrome/chrome", "/opt/google/chrome/chrome --type=renderer --lang=en", false},
		{"/usr/lib/firefox/firefox", "/usr/lib/firefox/firefox\x00-contentproc\x00", false},
		{"/usr/lib/chromium/chromium", "chromium\x00--headless=new\x00", false},
		{"/usr/lib/chromium/chromium", "chromium --headless", false},
		{"/usr/lib/chromium/chromium", "chromium\x00--remote-debugging-port=0\x00", false},
		{"/usr/lib/firefox/firefox", "firefox\x00-marionette\x00", false},
		{"/usr/bin/node", "chrome-devtools-mcp\x00", false},
		{"/home/me/bin/operator", "operator\x00", false},
		{"", "", false},
	} {
		if got := browser(c.exe, c.line); got != c.theirs {
			t.Errorf("%s %q: %v", c.exe, c.line, got)
		}
	}

	// A browser with a page, a driven one with a page, and a server.
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bash)
	if err != nil {
		t.Fatal(err)
	}
	chromium := filepath.Join(t.TempDir(), "chromium")
	if err := os.WriteFile(chromium, b, 0o755); err != nil {
		t.Fatal(err)
	}
	// Border-line itself was opened from the desktop too. That says nothing
	// about what an agent starts.
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE", "terminal.desktop")
	t.Setenv("BROWSER", chromium)
	const id = "20260102-030405-aaac"
	for name, end := range map[string]func(*Tool, chan struct{}){
		"the tile closes":  func(tool *Tool, done chan struct{}) { tool.Stop(syscall.SIGTERM, done, time.Second) },
		"the session ends": func(*Tool, chan struct{}) { EndSession(id) },
	} {
		t.Run(name, func(t *testing.T) {
			tool, done, pids := start(t, 6, "export "+session+"="+id+`
				run() { NAME=$1 setsid bash -c 'echo $$; exec sleep 987' & }
				export -f run
				NAME=browser "$BROWSER" -c 'run page; (export MM_NOTTTY=1; run document); echo $$; wait' browser &
				NAME=driven "$BROWSER" -c 'run driven; echo $$; wait' browser --headless &
				(run server)
				wait`)
			end(tool, done)
			var left []string
			for _, pid := range pids {
				if running(pid) {
					env, _ := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
					_, name, _ := strings.Cut("\x00"+string(env), "\x00NAME=")
					name, _, _ = strings.Cut(name, "\x00")
					left = append(left, name)
				}
			}
			slices.Sort(left)
			// The document has lost its parent, as with the opener of a desktop.
			if !slices.Equal(left, []string{"browser", "document", "page"}) {
				t.Errorf("these are left: %q", left)
			}
		})
	}
}

func TestSession(t *testing.T) {
	const id, other = "20260102-030405-aaaa", "20260102-030405-aaab"
	left := func(id string) int {
		cmd := exec.Command("setsid", "sleep", "987")
		cmd.Env = InSession(os.Environ(), id)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { _ = cmd.Wait() }()
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		return cmd.Process.Pid
	}
	mine, theirs := left(id), left(other)
	until(t, "both to run with their environment", func() bool {
		return (&Tool{&exec.Cmd{}, []byte(id)}).signal(0) && (&Tool{&exec.Cmd{}, []byte(other)}).signal(0)
	})
	if EndSession("") {
		t.Error("no session at all ended something")
	}
	if !EndSession(id) {
		t.Error("it found nothing to end")
	}
	if running(mine) || !running(theirs) {
		t.Errorf("running: this session's %v, another one's %v", running(mine), running(theirs))
	}
	if EndSession(id) {
		t.Error("it ended something twice")
	}
	KillSession("")
	KillSession(other)
	if running(theirs) {
		t.Error("still running")
	}
	t.Setenv(session, id)
	mine = left(id)
	if EndSession(id) || !running(mine) {
		t.Error("it would have ended itself")
	}
	if KillSession(id); !running(mine) {
		t.Error("it would have killed itself")
	}
}

// A program that ends loses its mark first and its files last. This one holds a
// lock and has so much memory to give back that the time in between is long. The
// next one to need that lock, or to read those files, must not come too early.
func TestWhatEndedHasLetGo(t *testing.T) {
	const inside = "BORDERLINE_TEST_LOCK"
	if lock := os.Getenv(inside); lock != "" {
		f, err := os.Create(lock)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
		// The same 32 MB again and again, so it only looks like a lot.
		const size = 32 << 20
		memory, err := unix.MemfdCreate("memory", 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := unix.Ftruncate(memory, size); err != nil {
			t.Fatal(err)
		}
		for range 64 {
			if _, err := unix.Mmap(memory, 0, size, unix.PROT_READ, unix.MAP_SHARED|unix.MAP_POPULATE); err != nil {
				t.Fatal(err)
			}
		}
		fmt.Println("locked")
		time.Sleep(time.Minute)
	}
	id := uniqueSessionID()
	for name, end := range map[string]func(*Tool, chan struct{}){
		"the tile closes":       func(tool *Tool, done chan struct{}) { tool.Stop(syscall.SIGTERM, done, time.Second) },
		"the session ends":      func(*Tool, chan struct{}) { EndSession(id) },
		"the session is killed": func(*Tool, chan struct{}) { KillSession(id) },
	} {
		t.Run(name, func(t *testing.T) {
			lock := filepath.Join(t.TempDir(), "lock")
			cmd := exec.Command("bash", "-c", `"$0" "$1" & wait`, os.Args[0], "-test.run=^TestWhatEndedHasLetGo$")
			cmd.Env = append(InSession(os.Environ(), id), inside+"="+lock)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			tool, done := Mark(cmd), make(chan struct{})
			if err := tool.Start(); err != nil {
				t.Fatal(err)
			}
			defer tool.Stop(syscall.SIGKILL, done, time.Second)
			if line, err := bufio.NewReader(out).ReadString('\n'); line != "locked\n" {
				t.Fatalf("%q: %v", line, err)
			}
			go func() { _ = cmd.Wait(); close(done) }()
			f, err := os.Open(lock)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			end(tool, done)
			if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				t.Errorf("it still holds its lock: %v", err)
			}
		})
	}
}

// A killed Border-line can't end anything, so the system has to.
func TestToolEndsWithItsStarter(t *testing.T) {
	const inside = "BORDERLINE_TEST_STARTER"
	if how := os.Getenv(inside); how != "" {
		cmd := exec.Command("sleep", "987")
		tool := Mark(cmd)
		start := map[string]func() error{"Start": tool.Start, "StartHere": tool.StartHere}[how]
		if err := start(); err != nil {
			t.Fatal(err)
		}
		fmt.Println("started", cmd.Process.Pid)
		time.Sleep(time.Minute)
	}
	// nohup and some sandboxes start programs with this signal ignored, and
	// then everything that these start ignores it as well.
	for _, c := range [][2]string{{"Start", ""}, {"Start", "trap '' HUP; "}, {"StartHere", ""}, {"StartHere", "trap '' HUP; "}} {
		cmd := exec.Command("sh", "-c", c[1]+`exec "$0" "$1"`, os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), inside+"="+c[0])
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		pid := 0
		if _, err := fmt.Fscanf(out, "started %d", &pid); err != nil || !running(pid) {
			t.Fatalf("%d: %v", pid, err)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		until(t, fmt.Sprintf("the tool to end after %q", c), func() bool { return !running(pid) })
	}
}

// sudo and ssh ask for a password on the terminal itself. That is the window,
// where the question could not be answered.
func TestToolHasNoTerminal(t *testing.T) {
	const inside, asks = "BORDERLINE_TEST_TERMINAL", `: 2>/dev/null >/dev/tty && echo reached || echo none`
	if os.Getenv(inside) != "" {
		own, _ := exec.Command("bash", "-c", asks).Output()
		cmd := exec.Command("bash", "-c", asks)
		var tool strings.Builder
		cmd.Stdout = &tool
		if err := Mark(cmd).Start(); err != nil {
			t.Fatal(err)
		}
		_ = cmd.Wait()
		fmt.Printf("borderline: %sthe tool: %s", own, tool.String())
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), inside+"=1")
	terminal, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	out, _ := io.ReadAll(terminal) // ends with an error when the program does
	_ = cmd.Wait()
	if !strings.HasPrefix(string(out), "borderline: reached\r\nthe tool: none\r\n") {
		t.Errorf("%q", out)
	}
}

// A mark must only ever match its own tool.
func TestNothingElseIsStopped(t *testing.T) {
	const helper = `sleep 987 & echo $!; exit`
	one, doneOne, pidOne := start(t, 1, helper)
	two, doneTwo, pidTwo := start(t, 1, helper)
	bare, doneBare, pidBare := start(t, 1, `env -i sleep 987 & echo $!; exit`)
	until(t, "sleep to be there without an environment", func() bool {
		b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pidBare[0]))
		return err == nil && strings.HasPrefix(string(b), "sleep")
	})
	one.Stop(syscall.SIGTERM, doneOne, time.Second)
	bare.Stop(syscall.SIGTERM, doneBare, time.Second)
	if running(pidOne[0]) || !running(pidTwo[0]) || !running(pidBare[0]) {
		t.Errorf("running: own helper %v, another tool's %v, one without a mark %v",
			running(pidOne[0]), running(pidTwo[0]), running(pidBare[0]))
	}
	two.Stop(syscall.SIGTERM, doneTwo, time.Second)
	if running(pidTwo[0]) {
		t.Error("the second tool's helper is still running")
	}
}

// The system gives the number of a process that ended to a later one. This
// runs in a process namespace of its own, where the next number can be chosen
// without touching anything else on the computer.
func TestAReusedNumberIsLeftAlone(t *testing.T) {
	const inside, last = "BORDERLINE_TEST_NAMESPACE", "/proc/sys/kernel/ns_last_pid"
	if os.Getenv(inside) == "" {
		apart := []string{"--user", "--map-root-user", "--pid", "--fork", "--mount-proc"}
		if out, err := exec.Command("unshare", append(apart, "true")...).CombinedOutput(); err != nil {
			testkit.Skip(t, "this computer allows no process namespace: %v %s", err, out)
		}
		cmd := exec.Command("unshare", append(apart, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")...)
		cmd.Env = append(os.Environ(), inside+"=1")
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
			t.Errorf("%v\n%s", err, out)
		}
		return
	}
	tool, done, _ := start(t, 0, "exit")
	<-done
	pid := tool.cmd.Process.Pid
	// A thread of this test can be given the number first. Then try again.
	got := 0
	for i := 0; i < 50 && got != pid; i++ {
		if err := os.WriteFile(last, []byte(strconv.Itoa(pid-1)), 0o644); err != nil {
			t.Fatal(err)
		}
		other := exec.Command("sleep", "987")
		if err := other.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = other.Process.Kill(); _ = other.Wait() }()
		got = other.Process.Pid
	}
	if got != pid {
		t.Fatalf("no program got the number %d, so this proves nothing", pid)
	}
	tool.Stop(syscall.SIGTERM, done, time.Second)
	if !running(pid) {
		t.Error("a program that was given the number of an ended tool was stopped")
	}
}

// Border-line can run in a tile itself. Then the outer one must still find all.
// Tiles that start together are given one list of variables.
func TestEachToolHasItsOwnMark(t *testing.T) {
	env := append(make([]string, 0, 8), "A=1")
	one, two := exec.Command("one"), exec.Command("two")
	one.Env, two.Env = env, env
	Mark(one)
	Mark(two)
	if one.Env[1] == two.Env[1] {
		t.Errorf("both carry %s, so closing one would stop the other", one.Env[1])
	}
}

func TestMarksAdd(t *testing.T) {
	outer := Mark(exec.Command("true"))
	t.Setenv(Variable, string(outer.id))
	inner, done, pids := start(t, 1, `sleep 987 & echo $!; exit`)
	<-done
	if !outer.signal(0) || !inner.signal(0) {
		t.Error("a helper is only found by one of its two marks")
	}
	outer.Stop(syscall.SIGTERM, done, 0)
	if running(pids[0]) {
		t.Error("the outer tile left a helper of the inner one")
	}
	// The person's browser has the mark, and they opened a terminal from it.
	t.Setenv("GIO_LAUNCHED_DESKTOP_FILE", "terminal.desktop")
	cmd := exec.Command("true")
	Mark(cmd)
	if strings.Contains(strings.Join(cmd.Env, "\n"), string(outer.id)+" ") {
		t.Error("the outer tile would end what is not its own")
	}
}

// A program shows no environment and no command line while it is being loaded.
// It counts then too, or a command that has only just begun would go on after a
// stop. So does a browser that an agent drives, which only its command line says.
func TestAProgramThatIsBeingLoadedIsFound(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bash)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tool", "chromium"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			program, again := filepath.Join(dir, name), filepath.Join(dir, "again")
			if err := os.WriteFile(program, b, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(again, []byte(`exec "`+program+`" "$0" --headless`), 0o600); err != nil {
				t.Fatal(err)
			}
			tool, done, _ := start(t, 1, `"`+program+`" "`+again+`" --headless & echo $!; wait`)
			defer tool.Stop(syscall.SIGKILL, done, time.Second)
			until(t, "the program", func() bool { return len(tool.Helpers()) > 0 })
			missed := 0
			for range 500 {
				if len(tool.Helpers()) == 0 {
					missed++
				}
			}
			if missed > 0 {
				t.Errorf("not found in %d of 500 looks", missed)
			}
		})
	}
}

// What doesn't fit into the room for one read is there too.
func TestALongEnvironment(t *testing.T) {
	want, err := os.ReadFile("/proc/self/environ")
	if err != nil || len(want) < 20 {
		t.Fatalf("%v, %d bytes", err, len(want))
	}
	for _, room := range []int{10, len(want) - 1, len(want), len(want) + 1} {
		if got := environ("/proc/self", make([]byte, room)); !bytes.Equal(got, want) {
			t.Errorf("with room for %d of %d bytes it read %d", room, len(want), len(got))
		}
	}
}

// While a program is being loaded, Linux can also refuse to show its
// environment for a moment, as if it were another user's.
func TestAProgramThatIsBeingLoadedIsNotRefused(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(t.TempDir(), "again")
	if err := os.WriteFile(again, []byte(`exec "$BASH" "$0"`), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, again)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	dir, room := "/proc/"+strconv.Itoa(cmd.Process.Pid), make([]byte, 1<<18)
	looks, missed := 0, 0
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); looks++ {
		if len(environ(dir, room)) == 0 {
			missed++
		}
	}
	if missed > 0 {
		t.Errorf("not read in %d of %d looks", missed, looks)
	}
}

// What nobody may look into is given up soon, also when it is busy.
func TestAProgramThatMayNotBeReadIsGivenUp(t *testing.T) {
	const inside = "BORDERLINE_TEST_CLOSED"
	if how := os.Getenv(inside); how != "" {
		const setDumpable = 4 // PR_SET_DUMPABLE
		if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, setDumpable, 0, 0); errno != 0 {
			t.Fatal(errno)
		}
		fmt.Println("closed")
		for how == "busy" {
		}
		time.Sleep(time.Minute)
	}
	look := func(t *testing.T, pid int) {
		t.Helper()
		dir := "/proc/" + strconv.Itoa(pid)
		if _, err := os.ReadFile(dir + "/environ"); !errors.Is(err, fs.ErrPermission) {
			testkit.Skip(t, "this user may look into everything: %v", err)
		}
		start := time.Now()
		for range 5 {
			if env := environ(dir, make([]byte, 1<<10)); env != nil {
				t.Fatalf("read %q", env)
			}
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("five looks took %v", took)
		}
	}
	for _, how := range []string{"asleep", "busy"} {
		t.Run(how, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestAProgramThatMayNotBeReadIsGivenUp$")
			cmd.Env = append(os.Environ(), inside+"="+how)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
			if _, err := fmt.Fscanln(out, new(string)); err != nil {
				t.Fatal(err)
			}
			look(t, cmd.Process.Pid)
		})
	}
	t.Run("another user's", func(t *testing.T) { look(t, 1) })
}

// Linux shows where the environment is only to who may look into the program.
// To all others it shows zeros, which is not the same as none.
func TestNoLookIsNotNoEnvironment(t *testing.T) {
	line := func(endCode, begins, ends string) string {
		f := slices.Repeat([]string{"0"}, 50) // from the state on
		f[0], f[24], f[47], f[48] = "S", endCode, begins, ends
		return "7 (a tool) " + strings.Join(f, " ") + "\n"
	}
	dir := t.TempDir()
	for _, c := range []struct {
		line string
		none bool
	}{
		{line("1", "0", "0"), false},          // no look
		{line("4096", "9000", "9000"), true},  // started without any
		{line("4096", "9000", "9100"), false}, // has one
		{line("0", "9000", "9000"), false},    // being loaded
	} {
		if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(c.line), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := hasNone(dir); got != c.none {
			t.Errorf("%q: %v", c.line, got)
		}
	}
}
