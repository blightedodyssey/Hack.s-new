package laptop

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Read looks at everything once. dir is a folder on the disk that matters.
func Read(dir string) Facts { return read("/sys/class", dir) }

func read(sys, dir string) Facts {
	f := Facts{Charge: -1, Free: -1, Heat: heat(sys)}
	power(sys, &f)
	var s syscall.Statfs_t
	if syscall.Statfs(dir, &s) == nil {
		f.Free = int64(s.Bavail) * int64(s.Bsize) // the types differ between processors
	}
	return f
}

func power(sys string, f *Facts) {
	charges, plugged := false, false
	dirs, _ := filepath.Glob(sys + "/power_supply/*")
	for _, d := range dirs {
		if line(d, "scope") == "Device" {
			continue // the battery of a mouse
		}
		switch line(d, "type") {
		case "Battery":
			f.Battery = true
			if n, err := strconv.Atoi(line(d, "capacity")); err == nil && (f.Charge < 0 || n > f.Charge) {
				f.Charge = n // of two, the fuller one decides
			}
			switch line(d, "status") {
			case "Charging", "Full", "Not charging": // the last is one that is held below full
				charges = true
			}
		case "Mains", "USB":
			plugged = plugged || line(d, "online") == "1"
		}
	}
	f.Charger = !f.Battery || plugged || charges
}

// heat is the hottest that a sensor of the processor says. Those of the case or
// the disk say little about it, and some of them always say the same.
func heat(sys string) (most int) {
	take := func(file string) {
		if n, err := strconv.Atoi(line(filepath.Dir(file), filepath.Base(file))); err == nil && n > 0 && n < 150_000 {
			most = max(most, n/1000)
		}
	}
	dirs, _ := filepath.Glob(sys + "/hwmon/hwmon*")
	for _, d := range dirs {
		if slices.Contains([]string{"coretemp", "k10temp", "zenpower", "cpu_thermal"}, line(d, "name")) {
			files, _ := filepath.Glob(d + "/temp*_input")
			for _, file := range files {
				take(file)
			}
		}
	}
	dirs, _ = filepath.Glob(sys + "/thermal/thermal_zone*")
	for _, d := range dirs {
		if t := line(d, "type"); t == "x86_pkg_temp" || strings.HasPrefix(t, "cpu") {
			take(d + "/temp")
		}
	}
	return most
}

func line(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	return strings.TrimSpace(string(b))
}

// Awake keeps the computer from falling asleep by itself until release is
// called. The screen may turn off, and closing the lid works as always. It ends
// too when this program is killed: the helper then reads the end of its input.
func Awake(why string) (release func(), err error) {
	return awake("systemd-inhibit", why)
}

func awake(command, why string) (release func(), err error) {
	cmd := exec.Command(command, "--what=idle:sleep", "--who=Border-line", "--why="+why, "--mode=block", "cat")
	cmd.Dir = "/"
	// A Ctrl+C in the terminal is not meant for it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	var ended error
	done := make(chan struct{})
	release = func() {
		in.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			_ = cmd.Process.Kill()
		}
	}
	// What cat says back shows that systemd has agreed.
	says := make(chan error, 1)
	go func() {
		_, err := io.ReadFull(out, make([]byte, 1))
		says <- err
		ended = cmd.Wait()
		close(done)
	}()
	_, _ = in.Write([]byte("\n"))
	select {
	case err = <-says:
	case <-time.After(5 * time.Second):
		err = errors.New("systemd-inhibit does not answer")
	}
	if err != nil {
		release()
		select {
		case <-done:
			if ended != nil {
				err = errors.New("systemd-inhibit failed: " + ended.Error())
			}
		default:
		}
		return nil, err
	}
	return release, nil
}
