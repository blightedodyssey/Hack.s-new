package omarchy

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// desk is a folder that is the whole PATH, with stand-ins for the programs
// that show notifications. Each writes down what it was given, one argument
// on a line.
func desk(t *testing.T) (put func(name, does string), given func() string) {
	t.Helper()
	dir := t.TempDir()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SSH_TTY", "")
	if err := os.Symlink(sh, filepath.Join(dir, "sh")); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "log")
	put = func(name, does string) {
		script := "#!" + sh + "\n{ echo \"$0\"; printf '%s\\n' \"$@\"; } >> " + log + "\n" + does + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return put, func() string {
		b, _ := os.ReadFile(log)
		_ = os.Remove(log)
		return strings.ReplaceAll(strings.TrimSpace(string(b)), dir+"/", "")
	}
}

func TestNotice(t *testing.T) {
	put, given := desk(t)
	n := Notice{Title: "Claude Code is done", Text: "Its turn is over · <b>a & b</b>", Window: "Border-line · app"}
	if id, err := n.Send(); !errors.Is(err, ErrNoDesktop) || id != "" {
		t.Errorf("%q %v", id, err)
	}

	put("notify-send", "echo 41")
	id, err := n.Send()
	if want := "notify-send\n-p\n-a\nBorder-line\n--\nClaude Code is done\nIts turn is over · &lt;b&gt;a &amp; b&lt;/b&gt;"; err != nil || id != "41" || given() != want {
		t.Errorf("%q %v", id, err)
	}

	// Omarchy's own way comes first.
	put("omarchy-notification-send", "echo 42")
	n.Instead = "41"
	id, err = n.Send()
	if got, want := given(), "omarchy-notification-send\n-r\n41\n-p\n--app-name\nBorder-line\n-u\nnormal\nClaude Code is done\nIts turn is over · &lt;b&gt;a &amp; b&lt;/b&gt;"; err != nil || id != "42" || got != want {
		t.Errorf("%q %v\n%s", id, err, got)
	}

	put("omarchy-notification-send", "echo no desktop >&2; exit 1")
	n.Instead = "41; x" // not an id
	if id, err = n.Send(); err == nil || !strings.HasSuffix(err.Error(), "omarchy-notification-send: no desktop") || id != "" || strings.Contains(given(), "-r") {
		t.Errorf("%q %v", id, err)
	}
	t.Setenv("SSH_TTY", "/dev/pts/1")
	if _, err = n.Send(); !errors.Is(err, ErrNoDesktop) || given() != "" {
		t.Errorf("a notification on a desktop where nobody is: %v", err)
	}
}

// A click goes to the window Border-line is in, and to no other one.
func TestClickOnANotice(t *testing.T) {
	put, given := desk(t)
	put("omarchy-notification-send", "echo 1")
	me, up := os.Getpid(), os.Getppid()
	for _, x := range []struct{ name, windows, want string }{
		{"its terminal", fmt.Sprintf(`[{"address":"0xa","pid":1,"title":"Border-line · app"},{"address":"0xb1","pid":%d,"title":"x"}]`, up), "0xb1"},
		{"the closest one", fmt.Sprintf(`[{"address":"0xa","pid":%d,"title":"x"},{"address":"0xb","pid":%d,"title":"x"}]`, up, me), "0xb"},
		{"one program for all windows", fmt.Sprintf(`[{"address":"0xa","pid":%d,"title":"x"},{"address":"0xb","pid":%d,"title":"● Border-line · app · Claude Code needs you"}]`, up, up), "0xb"},
		{"two that could be it", fmt.Sprintf(`[{"address":"0xa","pid":%d,"title":"Border-line · app"},{"address":"0xb","pid":%d,"title":"Border-line · app"}]`, up, up), ""},
		{"another project in front of ours", fmt.Sprintf(`[{"address":"0xa","pid":%d,"title":"Border-line · app2"},{"address":"0xb","pid":%d,"title":"vim"}]`, up, up), ""},
		{"another project beside ours", fmt.Sprintf(`[{"address":"0xa","pid":%d,"title":"● Border-line · app2 · Claude Code needs you"},{"address":"0xb","pid":%d,"title":"Border-line · app"}]`, up, up), "0xb"},
		{"none", `[{"address":"0xa","pid":1,"title":"Border-line · app"}]`, ""},
		{"an odd address", fmt.Sprintf(`[{"address":"0xa\"; x","pid":%d}]`, up), ""},
		{"no list", `nothing`, ""},
	} {
		put("hyprctl", "cat <<'E'\n"+x.windows+"\nE")
		if cat, err := exec.LookPath("/bin/cat"); err == nil {
			_ = os.Symlink(cat, filepath.Join(os.Getenv("PATH"), "cat"))
		}
		if _, err := (Notice{Title: "t", Text: "x", Window: "Border-line · app"}).Send(); err != nil {
			t.Fatal(err)
		}
		_, click, _ := strings.Cut(given(), "\n--exec\n")
		if want := "sh\n-c\n" + focus + "\nfocus\n" + x.want; x.want == "" && click != "" || x.want != "" && click != want {
			t.Errorf("%s: a click runs %q", x.name, click)
		}
	}

	// Hyprland does not answer. The news matters more than the click, and what
	// was asked does not go on for ever.
	pid := filepath.Join(os.Getenv("PATH"), "pid")
	put("hyprctl", "sh -c 'echo $$ > "+pid+"; exec 1>&- 2>&-; while :; do :; done'; echo late")
	if id, err := (Notice{Title: "t", Text: "x"}).Send(); id != "1" || err != nil {
		t.Errorf("%q %v", id, err)
	}
	if got := given(); !strings.Contains(got, "\nomarchy-notification-send\n") || strings.Contains(got, "--exec") {
		t.Errorf("%q", got)
	}
	b, _ := os.ReadFile(pid)
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", n)); err == nil && !strings.Contains(string(b), ") Z ") {
		_ = syscall.Kill(n, syscall.SIGKILL)
		t.Errorf("what Hyprland's program has started still runs: %s", b)
	}

	// What a click runs, with a new Hyprland and an old one.
	for _, old := range []bool{false, true} {
		put("hyprctl", fmt.Sprintf(`case "$2" in hl.*) %v;; esac`, map[bool]string{false: "true", true: "false"}[old]))
		if out, err := exec.Command("sh", "-c", focus, "focus", "0xb").CombinedOutput(); err != nil {
			t.Errorf("%v %s", err, out)
		}
		want := "hyprctl\ndispatch\nhl.dsp.focus({ window = \"address:0xb\" })"
		if old {
			want += "\nhyprctl\ndispatch\nfocuswindow\naddress:0xb"
		}
		if got := given(); got != want {
			t.Errorf("it ran %q", got)
		}
	}
}
