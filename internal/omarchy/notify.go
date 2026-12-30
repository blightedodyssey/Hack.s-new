package omarchy

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/brand"
	"github.com/blightedodyssey/hack.s/internal/procs"
)

// ErrNoDesktop means that there is nothing here to show a notification with.
var ErrNoDesktop = errors.New("this computer has no program for notifications")

// Notice is a desktop notification.
type Notice struct {
	Title, Text string
	Instead     string // the id of an earlier one that this takes the place of
	Window      string // the title of Border-line's window, which a click goes to; more can follow it after " · "
	Viewer      int    // the program that shows it, when that is not this one
}

var number = regexp.MustCompile(`^[0-9]+$`)

// Send shows a notification and returns its id. It uses Omarchy's own way, or
// notify-send on another desktop.
func (n Notice) Send() (id string, err error) {
	if os.Getenv("SSH_TTY") != "" {
		return "", ErrNoDesktop // the desktop, if any, is not where the person is
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Both understand a few marks for bold text and links in the text.
	text := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(n.Text)
	var args []string
	if number.MatchString(n.Instead) {
		args = []string{"-r", n.Instead}
	}
	tool, err := exec.LookPath("omarchy-notification-send")
	if err == nil {
		// Without a name of our own it would count as one of Omarchy's, and
		// low is for news that can be missed.
		args = append(args, "-p", "--app-name", brand.Title, "-u", "normal", n.Title, text)
		if w := windowOf(n.Window, cmp.Or(n.Viewer, os.Getpid())); w != "" {
			args = append(args, "--exec", "sh", "-c", focus, "focus", w)
		}
	} else if tool, err = exec.LookPath("notify-send"); err == nil {
		args = append(args, "-p", "-a", brand.Title, "--", n.Title, text)
	} else {
		return "", ErrNoDesktop
	}
	out, err := output(ctx, tool, args...)
	if err != nil {
		return "", err
	}
	if id = strings.TrimSpace(out); !number.MatchString(id) {
		id = ""
	}
	return id, nil
}

// output runs a program, and keeps what it printed when something goes wrong.
// When ctx ends, so does everything that the program has started.
func output(ctx context.Context, name string, args ...string) (string, error) {
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &out, &errb, time.Second
	tool := procs.Mark(cmd)
	cmd.Cancel = func() error {
		tool.Stop(syscall.SIGTERM, nil, 0)
		return nil
	}
	if err := cmd.Run(); ctx.Err() != nil {
		return "", fmt.Errorf("%s: it does not answer", name)
	} else if err != nil {
		return "", fmt.Errorf("%s: %s", name, cmp.Or(strings.TrimSpace(errb.String()), err.Error()))
	}
	return out.String(), nil
}

// focus goes to a window. Hyprland has a new way to say that since its
// settings are written in Lua. This is how Omarchy's own commands do it.
const focus = `hyprctl dispatch "hl.dsp.focus({ window = \"address:$1\" })" >/dev/null 2>&1 || hyprctl dispatch focuswindow "address:$1"`

var address = regexp.MustCompile(`^0x[0-9a-f]+$`)

// windowOf finds the window Border-line is shown in, by Hyprland's name for it.
// It is the one whose program started the one that shows it, by way of a shell
// or not. Some
// terminals are one program for all their windows, so then the title decides.
// When it can't tell, as in tmux, it returns "". It takes little time, because
// a notification without a click is better than none.
func windowOf(title string, from int) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := output(ctx, "hyprctl", "clients", "-j")
	if err != nil {
		return ""
	}
	var all []struct {
		Address, Title string
		Pid            int
	}
	if json.Unmarshal([]byte(out), &all) != nil {
		return ""
	}
	for pid := from; pid > 1; pid = parent(pid) {
		var ours, named []string
		for _, w := range all {
			if w.Pid != pid || !address.MatchString(w.Address) {
				continue
			}
			ours = append(ours, w.Address)
			if t := strings.TrimPrefix(w.Title, "● "); t == title || strings.HasPrefix(t, title+" · ") {
				named = append(named, w.Address)
			}
		}
		switch {
		case len(ours) == 1:
			return ours[0]
		case len(named) == 1:
			return named[0]
		case len(ours) > 0:
			return ""
		}
	}
	return ""
}

// parent returns the process that started this one, or 0.
func parent(pid int) int {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	// The name of the program comes second and can hold spaces.
	f := bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:])
	if len(f) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(string(f[1]))
	return n
}
