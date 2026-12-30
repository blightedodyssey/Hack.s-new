package worktree

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/testkit"
)

// again runs one test in a new process that is started in a special way, and
// tells whether this is that process.
func again(t *testing.T, how func(cmd *exec.Cmd)) bool {
	if os.Getenv("BORDERLINE_TEST_AGAIN") == t.Name() {
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "BORDERLINE_TEST_AGAIN="+t.Name())
	how(cmd)
	out, err := cmd.CombinedOutput()
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ENOSYS) || errors.Is(err, exec.ErrNotFound) {
		testkit.Skip(t, "this system does not allow it: %v", err)
	}
	if bytes.Contains(out, []byte("--- SKIP: "+t.Name())) {
		testkit.Skip(t, "%s", out)
	}
	if err != nil || !bytes.Contains(out, []byte("--- PASS: "+t.Name())) {
		t.Errorf("%v\n%s", err, out)
	}
	return false
}

// ownDisks is again for a process that can add disks. Only it and what it
// starts can see them.
func ownDisks(t *testing.T) bool {
	return again(t, func(cmd *exec.Cmd) {
		cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWUSER,
			UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
			GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}}}
	})
}

// mount puts a small disk in a folder, for as long as the test runs.
func mount(t *testing.T, dir string) {
	t.Helper()
	if err := syscall.Mount("tmpfs", dir, "tmpfs", 0, "size=7m"); err != nil {
		testkit.Skip(t, "this system does not allow a small disk: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Unmount(dir, 0) })
}

// asOwner runs a test so that permissions count, also when root runs it.
func asOwner(t *testing.T, test func(t *testing.T)) {
	if os.Getuid() != 0 || again(t, func(cmd *exec.Cmd) {
		cmd.Args = append([]string{"setpriv", "--bounding-set=-dac_override,-dac_read_search,-fowner", "--inh-caps=-all", cmd.Path}, cmd.Args[1:]...)
		cmd.Path, cmd.Err = exec.LookPath("setpriv")
	}) {
		test(t)
	}
}

func TestPutFitsOrDoesNothing(t *testing.T) {
	t.Parallel()
	text := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	for _, c := range []struct {
		name   string
		person func(t *testing.T, root string)
		want   string // where it does not fit, or ""
	}{
		{"nothing changed", func(t *testing.T, root string) {}, ""},
		{"edited elsewhere", func(t *testing.T, root string) { put(t, root, "text", text+"mine\n") }, ""},
		{"made the same change", func(t *testing.T, root string) { put(t, root, "text", strings.Replace(text, "1", "one", 1)) }, ""},
		{"committed everything", func(t *testing.T, root string) { put(t, root, "mine", "x"); commitAll(t, root) }, ""},
		{"edited the same line", func(t *testing.T, root string) { put(t, root, "text", "ONE\n"+text) }, "text"},
		{"deleted the file", func(t *testing.T, root string) { _ = os.Remove(filepath.Join(root, "text")) }, "text"},
		{"renamed the file", func(t *testing.T, root string) {
			_ = os.Rename(filepath.Join(root, "text"), filepath.Join(root, "renamed"))
		}, "text"},
		{"edited a file that is deleted", func(t *testing.T, root string) { put(t, root, "old/file", "mine\n") }, "old/file"},
		{"made the same new file", func(t *testing.T, root string) { put(t, root, "dir/new", "mine\n") }, "dir/new"},
		{"has it, but ignored", func(t *testing.T, root string) { put(t, root, ".env", "MINE=1\n") }, ".env"},
		{"has a folder there", func(t *testing.T, root string) { put(t, root, "dir/new/x", "mine\n") }, "dir/new"},
		{"has an ignored folder there", func(t *testing.T, root string) { put(t, root, "dir/new/build/x", "mine\n") }, "dir/new"},
		{"has empty folders there", func(t *testing.T, root string) {
			_ = os.MkdirAll(filepath.Join(root, "dir/new/a/b"), 0o755)
			_ = os.MkdirAll(filepath.Join(root, "dir/new/c"), 0o755)
		}, ""},
		{"has a file for the folder", func(t *testing.T, root string) { put(t, root, "dir", "mine\n") }, "dir"},
		{"has an ignored link for the folder", func(t *testing.T, root string) {
			put(t, root, ".git/info/exclude", "dir\n")
			_ = os.Symlink(t.TempDir(), filepath.Join(root, "dir"))
		}, "dir/new"},
		{"has a pipe there", func(t *testing.T, root string) {
			_ = os.Mkdir(filepath.Join(root, "dir"), 0o755)
			_ = syscall.Mkfifo(filepath.Join(root, "dir/new"), 0o600)
		}, "dir/new"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := project(t, "text", text, "old/file", "old\n")
			put(t, root, ".gitignore", "build/\n.env\n")
			commitAll(t, root)
			tr := create(t, root, "claude")
			put(t, tr.Path, "text", strings.Replace(text, "1", "one", 1))
			put(t, tr.Path, "dir/new", "new\n")
			put(t, tr.Path, ".env", "THEIRS=1\n")
			run(t, tr.Path, "add", "-f", ".env")
			_ = os.RemoveAll(filepath.Join(tr.Path, "old"))
			ch := changes(t, tr)
			c.person(t, root)
			before, was := describe(t, root), state(t, root)
			err := Put(root, ch)
			clean(t, root)
			if now := state(t, root); now != was {
				t.Errorf("the project's git state changed:\n%s\nwas\n%s", now, was)
			}
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(get(t, root, "text"), "one\n2\n") || get(t, root, "dir/new") != "new\n" || get(t, root, ".env") != "THEIRS=1\n" || exists(root, "old") {
					t.Error("the project did not get every change")
				}
				return
			}
			got, ok := err.(*Conflict)
			if !ok || list(got.Files) != c.want {
				t.Errorf("%v, want a conflict in %s", err, c.want)
			}
			same(t, "the project", before, describe(t, root))
		})
	}
}

// describe is files for folders that can hold a pipe.
func describe(t *testing.T, dir string) map[string]string {
	pipe := filepath.Join(dir, "dir/new")
	if fi, err := os.Lstat(pipe); err == nil && fi.Mode()&os.ModeNamedPipe != 0 {
		return map[string]string{"dir/new": fi.Mode().String()}
	}
	return files(t, dir)
}

// A program that watches the project must never see it without a file.
func TestPutLeavesNoGap(t *testing.T) {
	t.Parallel()
	var names, pairs []string
	for i := range 300 {
		names = append(names, fmt.Sprintf("f%d", i))
		pairs = append(pairs, names[i], "1\n")
	}
	root := project(t, pairs...)
	tr := create(t, root, "claude")
	for _, n := range names {
		put(t, tr.Path, n, "2\n")
	}
	c := changes(t, tr)
	stop, gaps := make(chan bool), make(chan int)
	go func() {
		n := 0
		for {
			for _, name := range names {
				select {
				case <-stop:
					gaps <- n
					return
				default:
				}
				if !exists(root, name) {
					n++
				}
			}
		}
	}()
	err := Put(root, c)
	close(stop)
	if n := <-gaps; err != nil || n > 0 || get(t, root, "f299") != "2\n" {
		t.Errorf("%v, a file was missing %d times", err, n)
	}
}

// The agent renames a file that the person edits.
func TestPutFollowsTheAgentsNewName(t *testing.T) {
	t.Parallel()
	root := project(t, "old", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	tr := create(t, root, "claude")
	_ = os.Remove(filepath.Join(tr.Path, "old"))
	put(t, tr.Path, "new", "theirs\n2\n3\n4\n5\n6\n7\n8\n9\n")
	put(t, root, "old", "1\n2\n3\n4\n5\n6\n7\n8\nmine\n")
	keep(t, tr)
	if exists(root, "old") || get(t, root, "new") != "theirs\n2\n3\n4\n5\n6\n7\n8\nmine\n" {
		t.Errorf("%v", files(t, root))
	}
}

// The person renames a folder, and the agent makes a file in it. The file must
// be where it was shown.
func TestPutStaysInTheOldFolder(t *testing.T) {
	t.Parallel()
	root := project(t, "lib/a", "1\n2\n3\n", "lib/b", "4\n5\n6\n")
	tr := create(t, root, "claude")
	put(t, tr.Path, "lib/new", "new\n")
	if err := os.Rename(filepath.Join(root, "lib"), filepath.Join(root, "src")); err != nil {
		t.Fatal(err)
	}
	keep(t, tr)
	if get(t, root, "lib/new") != "new\n" || exists(root, "lib/a") || !exists(root, "src/a") {
		t.Errorf("%v", files(t, root))
	}
}

// The text around a change appears more than once, and the person has moved
// it. The change must land where it belongs.
func TestPutFindsTheRightPlace(t *testing.T) {
	t.Parallel()
	servers := func(first int, port map[int]string) string {
		s := ""
		for i := first; i <= 6; i++ {
			s += "{\n  kind: web\n  region: eu\n  zone: a\n  port: " + port[i] + "\n  tls: true\n  cache: true\n  log: false\n  id: " + fmt.Sprint(i) + "\n}\n"
		}
		return s
	}
	root := project(t, "servers", servers(1, nil))
	tr := create(t, root, "claude")
	put(t, tr.Path, "servers", servers(1, map[int]string{3: "443"}))
	put(t, root, "servers", servers(2, nil))
	keep(t, tr)
	if get(t, root, "servers") != servers(2, map[int]string{3: "443"}) {
		t.Errorf("%s", get(t, root, "servers"))
	}
}

// Some projects tell git to always take their own side for a file. Then the
// agent's change must not be dropped without a word.
func TestPutWithAMergeDriver(t *testing.T) {
	t.Parallel()
	root := project(t, "lock", "1\n2\n3\n", ".gitattributes", "lock merge=ours\n")
	run(t, root, "config", "merge.ours.driver", "true")
	tr := create(t, root, "claude")
	put(t, tr.Path, "lock", "1\n2\ntheirs\n")
	put(t, root, "lock", "mine\n2\n3\n")
	if c, ok := Put(root, changes(t, tr)).(*Conflict); !ok || list(c.Files) != "lock" {
		t.Errorf("%v", c)
	}
}

func TestPutNeedsANewGit(t *testing.T) {
	root := project(t)
	tr := create(t, root, "claude")
	put(t, tr.Path, "x", "x")
	c := changes(t, tr)
	oldGit(t)
	if err := Put(root, c); err == nil || err.Error() != "the copies need git 2.40 or newer, and this is 2.39" || exists(root, "x") {
		t.Errorf("%v", err)
	}
}

func TestPutKeepsPermissions(t *testing.T) {
	t.Parallel()
	root := project(t, "secret", "x\n", "readonly", "x\n", "script", "x\n", "tool", "x\n", "private/old", "x\n")
	modes := map[string]os.FileMode{"secret": 0o600, "readonly": 0o444, "script": 0o640, "tool": 0o750, "private": 0o700}
	run(t, root, "update-index", "--chmod=+x", "tool")
	run(t, root, "commit", "-qm", "x")
	for n, m := range modes {
		_ = os.Chmod(filepath.Join(root, n), m)
	}
	tr := create(t, root, "claude")
	for _, n := range []string{"secret", "readonly", "script", "tool"} {
		put(t, tr.Path, n, "edited\n")
	}
	_ = os.Chmod(filepath.Join(tr.Path, "script"), 0o755)
	_ = os.Chmod(filepath.Join(tr.Path, "tool"), 0o644)
	_ = os.Rename(filepath.Join(tr.Path, "private/old"), filepath.Join(tr.Path, "private/new"))
	keep(t, tr)
	modes["script"], modes["tool"] = 0o750, 0o640
	for n, want := range modes {
		if fi, err := os.Stat(filepath.Join(root, n)); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v, want %v", n, fi.Mode().Perm(), want)
		}
	}
	if get(t, root, "secret") != "edited\n" || !exists(root, "private/new") || exists(root, "private/old") {
		t.Error("the change did not arrive")
	}
}

// A folder that can't be written, as docker and sudo leave behind, is found
// out half way. Everything must go back.
func TestPutIntoAFolderThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	asOwner(t, func(t *testing.T) {
		root := project(t, "gone/deep/x", "x\n", "locked/b", "b\n", "locked/z", "z\n", "text", "1\n2\n3\n", "z", "z\n")
		tr := create(t, root, "claude")
		_ = os.RemoveAll(filepath.Join(tr.Path, "gone"))
		put(t, tr.Path, "gone", "a file now\n")
		put(t, tr.Path, "a/new/folder", "new\n")
		put(t, tr.Path, "locked/b", "edited\n")
		put(t, tr.Path, "text", "one\n2\n3\n")
		put(t, tr.Path, "z", "edited\n")
		_ = os.Remove(filepath.Join(tr.Path, "locked/z"))
		c := changes(t, tr)
		put(t, root, "text", "1\n2\n3\nmy own hours of work\n")
		locked := filepath.Join(root, "locked")
		_ = os.Chmod(filepath.Join(root, "gone/deep"), 0o700)
		_ = os.MkdirAll(filepath.Join(root, "gone/empty/folder"), 0o711)
		before, was := files(t, root), state(t, root)
		// Once so that a deletion fails, once so that a new file does.
		for _, only := range []string{"", "locked/z"} {
			if only != "" {
				put(t, tr.Path, only, "z\n")
				c = changes(t, tr)
			}
			_ = os.Chmod(locked, 0o555)
			err := Put(root, c)
			_ = os.Chmod(locked, 0o755)
			if err == nil || !strings.HasPrefix(err.Error(), "locked/") || !strings.HasSuffix(err.Error(), " could not be replaced: permission denied") {
				t.Errorf("%v", err)
			}
			same(t, "the project", before, files(t, root))
			clean(t, root)
		}
		if state(t, root) != was {
			t.Error("the project's git state changed")
		}
		// And when the reason is gone, it works.
		keep(t, tr)
		if get(t, root, "text") != "one\n2\n3\nmy own hours of work\n" || get(t, root, "gone") != "a file now\n" {
			t.Error("the change did not arrive")
		}
	})
}

// The disk is full. The new files are written before anything is replaced, so
// the person's files are not even touched.
func TestPutOnAFullDisk(t *testing.T) {
	t.Parallel()
	if !ownDisks(t) {
		return
	}
	disk := t.TempDir()
	mount(t, disk)
	from := project(t, "thesis.txt", "1\n2\n3\n4\n5\n", "b.txt", "b\n")
	root := filepath.Join(disk, "app")
	run(t, disk, "clone", "-q", from, root)
	tr := create(t, root, "claude")
	// Random, so git can't make it small. Enough for git to store it once,
	// and not enough for the file as well.
	big := make([]byte, 4<<20)
	_, _ = rand.Read(big)
	put(t, tr.Path, "a.bin", string(big))
	put(t, tr.Path, "thesis.txt", "one\n2\n3\n4\n5\n")
	put(t, tr.Path, "b.txt", "B\n")
	c := changes(t, tr)
	put(t, root, "thesis.txt", "1\n2\n3\n4\n5\nmy own line\n")
	before := files(t, root)
	if err := Put(root, c); err == nil || !strings.HasPrefix(err.Error(), "the new files could not be prepared, maybe because the disk is full: ") {
		t.Errorf("%v", err)
	}
	same(t, "the project", before, files(t, root))
	clean(t, root)
}

// cutOff puts a copy's changes into a folder and is killed in one of the steps.
// The other process is TestPutKilledInTheMiddle.
func cutOff(t *testing.T, dir string, tr Tree, at int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestPutKilledInTheMiddle$")
	cmd.Env = append(os.Environ(), "BORDERLINE_TEST_PUT="+dir, "BORDERLINE_TEST_ROOT="+tr.Root, "BORDERLINE_TEST_COPY="+tr.Path, "BORDERLINE_TEST_BASE="+tr.Base, "BORDERLINE_TEST_STEP="+strconv.Itoa(at))
	out, err := cmd.CombinedOutput()
	if s, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || s.Signal() != syscall.SIGKILL {
		t.Fatalf("it was not killed: %v\n%s", err, out)
	}
}

// Border-line is killed in one of the steps. Nothing of the person is lost:
// each file is the old one or the new one, and git has all the old ones.
func TestPutKilledInTheMiddle(t *testing.T) {
	const many, gone = 300, 30 // of these files, the first ones are deleted
	name := func(i int) string { return fmt.Sprintf("src/%d/%03d.txt", i%20, i) }
	if dir := os.Getenv("BORDERLINE_TEST_PUT"); dir != "" {
		tr := Tree{Root: os.Getenv("BORDERLINE_TEST_ROOT"), Path: os.Getenv("BORDERLINE_TEST_COPY"), Base: os.Getenv("BORDERLINE_TEST_BASE")}
		at, _ := strconv.Atoi(os.Getenv("BORDERLINE_TEST_STEP"))
		step = func(n int) {
			if n == at {
				_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
				select {}
			}
		}
		t.Fatal(Put(dir, changes(t, tr)))
	}
	for _, at := range []int{1, gone, gone + 1, many / 2, many} {
		t.Run(strconv.Itoa(at), func(t *testing.T) {
			root := project(t)
			for i := range many {
				put(t, root, name(i), fmt.Sprintf("%d\n2\n3\n4\n5\n", i))
			}
			commitAll(t, root)
			tr := create(t, root, "claude")
			for i := range many {
				if i < gone {
					_ = os.Remove(filepath.Join(tr.Path, name(i)))
					continue
				}
				put(t, tr.Path, name(i), fmt.Sprintf("%d\n2\n3\n4\nfive\n", i))
				put(t, root, name(i), fmt.Sprintf("mine\n%d\n2\n3\n4\n5\n", i))
			}
			before, was := files(t, root), state(t, root)

			cutOff(t, root, tr, at)

			now := files(t, root)
			taken, replaced := 0, 0
			for i := range many {
				n := name(i)
				switch now[n] {
				case before[n]:
				case fmt.Sprintf("-rw-r--r-- %q", fmt.Sprintf("mine\n%d\n2\n3\n4\nfive\n", i)):
					replaced++
				case "":
					taken++
					if i < gone {
						continue
					}
					fallthrough
				default:
					t.Errorf("%s is %q", n, now[n])
				}
			}
			if taken != min(at, gone) || replaced != max(at-gone, 0) {
				t.Errorf("%d files were taken out and %d replaced", taken, replaced)
			}
			if state(t, root) != was {
				t.Error("the project's git state changed")
			}
			// What the documentation says gets everything back.
			ref := strings.TrimSpace(run(t, root, "for-each-ref", "--format=%(refname)", "refs/borderline/before-keep"))
			run(t, root, "restore", "--source="+ref, "--worktree", "--", ".")
			same(t, "after getting the files back", before, files(t, root))
			// And the change can still be kept.
			keep(t, tr)
			if exists(root, name(0)) || get(t, root, name(gone)) != fmt.Sprintf("mine\n%d\n2\n3\n4\nfive\n", gone) {
				t.Error("the change did not arrive")
			}
		})
	}
}

// The person saves a file while git reads the files, or while it writes the
// new ones. A filter is a way to do something at just that moment.
func TestPutWhileThePersonWorks(t *testing.T) {
	t.Parallel()
	for _, moment := range []string{"clean", "smudge"} {
		root := project(t, "x.up", "a\nb\n")
		run(t, root, "config", "filter.save.clean", "cat")
		put(t, root, ".gitattributes", "*.up filter=save\n")
		commitAll(t, root)
		tr := create(t, root, "claude")
		put(t, tr.Path, "a.txt", "theirs\n")
		put(t, tr.Path, "x.up", "a\nB\n")
		c := changes(t, tr)
		put(t, root, "x.up", "mine\na\nb\n") // so git reads it again, after a.txt
		once := filepath.Join(t.TempDir(), "once")
		run(t, root, "config", "filter.save."+moment, "test -e "+once+" || echo saved just now > '"+filepath.Join(root, "a.txt")+"'; touch "+once+"; cat")
		if err := Put(root, c); err == nil || err.Error() != "a.txt changed at this moment. Try again" {
			t.Errorf("%s: %v", moment, err)
		}
		if get(t, root, "a.txt") != "saved just now\n" || get(t, root, "x.up") != "mine\na\nb\n" {
			t.Errorf("%s: %q %q", moment, get(t, root, "a.txt"), get(t, root, "x.up"))
		}
		clean(t, root)
	}
}

// The person saves a file at the very moment in which it is replaced. What they
// saved stays, whatever becomes of the keep.
func TestPutWhileThePersonSaves(t *testing.T) {
	defer func() { step = func(int) {} }()
	// The steps are: b.txt goes, a.txt, the folder dir, dir/new and z.txt come.
	for _, c := range []struct {
		name string
		at   int
		do   func(t *testing.T, root string, open map[string]*os.File)
		err  string
		want map[string]string
	}{
		{"in the old file that is still open", 5, func(t *testing.T, root string, open map[string]*os.File) {
			_, _ = open["a.txt"].WriteString("and more\n")
		}, "a.txt changed at this moment. Try again", map[string]string{"a.txt": "a\nand more\n"}},
		{"in a file that was deleted", 5, func(t *testing.T, root string, open map[string]*os.File) {
			_, _ = open["b.txt"].WriteString("and more\n")
		}, "b.txt changed at this moment. Try again", map[string]string{"b.txt": "b\nand more\n"}},
		{"over the new files", 4, func(t *testing.T, root string, open map[string]*os.File) {
			for _, n := range []string{"a.txt", "b.txt", "dir/new", "z.txt"} {
				put(t, root, n, "saved just now\n")
			}
		}, "dir/new was saved again meanwhile, so it stays as it is now", map[string]string{
			"a.txt": "saved just now\n", "b.txt": "saved just now\n", "dir/new": "saved just now\n", "z.txt": "saved just now\n"}},
		{"a file of their own in a new folder", 4, func(t *testing.T, root string, open map[string]*os.File) {
			put(t, root, "dir/mine", "mine\n")
			put(t, root, "z.txt", "saved just now\n")
		}, "z.txt changed at this moment. Try again", map[string]string{"dir/mine": "mine\n", "z.txt": "saved just now\n"}},
		{"nothing, but throws a new file away", 4, func(t *testing.T, root string, open map[string]*os.File) {
			_ = os.RemoveAll(filepath.Join(root, "dir"))
			put(t, root, "z.txt", "saved just now\n")
		}, "z.txt changed at this moment. Try again", map[string]string{"z.txt": "saved just now\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := project(t, "a.txt", "a\n", "b.txt", "b\n", "z.txt", "z\n")
			tr := create(t, root, "claude")
			for _, n := range []string{"a.txt", "dir/new", "z.txt"} {
				put(t, tr.Path, n, "theirs\n")
			}
			_ = os.Remove(filepath.Join(tr.Path, "b.txt"))
			ch := changes(t, tr)
			want := map[string]string{"a.txt": "a\n", "b.txt": "b\n", "z.txt": "z\n", "dir/new": "", "dir/mine": ""}
			maps.Copy(want, c.want)
			open := map[string]*os.File{}
			for _, n := range []string{"a.txt", "b.txt"} {
				f, err := os.OpenFile(filepath.Join(root, n), os.O_WRONLY|os.O_APPEND, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				open[n] = f
			}
			step = func(n int) {
				if n == c.at {
					c.do(t, root, open)
				}
			}
			err := Put(root, ch)
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%v", err)
			}
			for n, text := range want {
				if got := get(t, root, n); got != text {
					t.Errorf("%s is %q, want %q", n, got, text)
				}
			}
			if _, ok := err.(Halfway); !ok {
				clean(t, root)
			}
		})
	}
}

// When not even going back works, the old files stay and the person hears
// where they are.
func TestPutThatCannotGoBack(t *testing.T) {
	t.Parallel()
	root := project(t, "b.txt", "b\n")
	r, err := open(root)
	if err != nil {
		t.Fatal(err)
	}
	tree := strings.TrimSpace(run(t, root, "rev-parse", "HEAD^{tree}"))
	s, err := r.newSwap([]delta{{path: "a.txt", old: "100644", new: absent}, {path: "b.txt", old: "100644", new: "100644"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.prepare(r, tree); err != nil {
		t.Fatal(err)
	}
	put(t, root, "b.txt", "saved just now\n")
	s.done(func() error { return errors.New("the disk is gone") })
	err = s.all()
	old := filepath.Join(root, ".git", filepath.Base(s.stage), "old")
	s.close()
	if _, ok := err.(Halfway); !ok || !strings.Contains(err.Error(), "b.txt changed at this moment") || !strings.Contains(err.Error(), "the disk is gone. The old files are in "+old) {
		t.Errorf("%v", err)
	}
	if !isDir(old) || get(t, root, "a.txt") != "one\ntwo\nthree\n" || get(t, root, "b.txt") != "saved just now\n" {
		t.Error("the files are not where they should be")
	}
}

// A filter of the project can keep a part of a file from git. Then git does
// not know that the person changed it, and has no copy of it. So the file
// stays, whether something goes in or out.
func TestPutWhatGitDoesNotSee(t *testing.T) {
	const code, result = "code 1\ncode 2\n", "OUT an hour of work\n"
	start := func(t *testing.T) (string, Tree) {
		root := project(t)
		run(t, root, "config", "filter.strip.clean", "grep -v ^OUT || true")
		// One that changes the file on both ways, and leaves nothing out.
		run(t, root, "config", "filter.up.clean", "tr a-z A-Z")
		run(t, root, "config", "filter.up.smudge", "tr A-Z a-z")
		put(t, root, ".gitattributes", "*.nb filter=strip\n*.crlf filter=strip eol=crlf\n*.big filter=lfs\n*.off -filter\n*.up filter=up\n")
		for _, name := range []string{"a.nb", "b.nb", "c.crlf", "d.off", "e.up"} {
			put(t, root, name, code)
		}
		commitAll(t, root)
		tr := create(t, root, "claude")
		for _, name := range []string{"a.nb", "c.crlf", "d.off", "e.up", "new.nb"} {
			put(t, tr.Path, name, code+"more\n")
		}
		return root, tr
	}
	t.Run("with a filter called lfs", func(t *testing.T) {
		root, tr := start(t)
		run(t, root, "config", "filter.lfs.clean", "grep -v ^OUT || true")
		put(t, root, ".gitattributes", "*.nb filter=lfs\n")
		put(t, root, "a.nb", "code 1\n"+result+"code 2\n")
		_, err := tr.Keep(changes(t, tr), all)
		if err == nil || !strings.HasPrefix(err.Error(), "a.nb holds more than git sees") || !strings.Contains(get(t, root, "a.nb"), result) {
			t.Errorf("%v, %q", err, get(t, root, "a.nb"))
		}
	})
	t.Run("into the project", func(t *testing.T) {
		root, tr := start(t)
		put(t, root, "a.nb", "code 1\n"+result+"code 2\n")
		before := files(t, root)
		_, err := tr.Keep(changes(t, tr), all)
		if err == nil || err.Error() != `a.nb holds more than git sees, because the filter "strip" of the project leaves something out. That would be lost` {
			t.Errorf("%v", err)
		}
		same(t, "the project", before, files(t, root))
		clean(t, root)
	})
	t.Run("out of it", func(t *testing.T) {
		root, tr := start(t)
		put(t, root, "b.nb", code+result) // is not part of this
		kept := keep(t, tr)
		put(t, root, "new.nb", code+result+"more\n")
		before := files(t, root)
		if _, err := last(t, kept).Undo(all); err == nil || !strings.Contains(err.Error(), "new.nb holds more than git sees") {
			t.Errorf("%v", err)
		}
		same(t, "the project", before, files(t, root))
		put(t, root, "new.nb", code+"more\n")
		undo(t, kept)
		if exists(root, "new.nb") || get(t, root, "a.nb") != code || get(t, root, "e.up") != code || get(t, root, "b.nb") != code+result {
			t.Errorf("%v", files(t, root))
		}
	})
}

// What is below a link is not a file of that folder. So the files of a folder that
// the agent has made a link are gone from its copy, wherever the link leads.
func TestFolderBecameLink(t *testing.T) {
	t.Parallel()
	mine := func(t *testing.T) (string, Tree) {
		root := project(t, "src/a.txt", "alpha\n", "src/b.txt", "beta\n")
		put(t, root, "src/a.txt", "alpha\nnot committed\n")
		return root, create(t, root, "claude")
	}
	link := func(t *testing.T, tr Tree, to string) Change {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(tr.Path, "src")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, filepath.Join(tr.Path, "src")); err != nil {
			t.Fatal(err)
		}
		c := changes(t, tr)
		if got := tr.Missing(c.Files); list(got) != list(c.Files) {
			t.Errorf("of %q only %q are said to be missing", c.Files, got)
		}
		return c
	}
	for _, to := range []string{"src", "src/further", "alias"} {
		t.Run("to "+to+" in the project", func(t *testing.T) {
			root, tr := mine(t)
			// One more way to the same place.
			if err := os.Symlink("src", filepath.Join(root, "alias")); err != nil {
				t.Fatal(err)
			}
			c := link(t, tr, filepath.Join(root, to))
			before := files(t, root)
			if _, err := tr.Keep(c, all); err == nil {
				t.Error("kept a link that leads back to itself")
			}
			same(t, "after the refused keep", before, files(t, root))
			clean(t, root)
		})
	}
	t.Run("to where the files went", func(t *testing.T) {
		root, tr := mine(t)
		if err := os.Rename(filepath.Join(tr.Path, "src"), filepath.Join(tr.Path, "lib")); err != nil {
			t.Fatal(err)
		}
		keepThis(t, tr, link(t, tr, "lib"))
		if got := get(t, root, "src/a.txt"); got != "alpha\nnot committed\n" {
			t.Errorf("src/a.txt is %q", got)
		}
		if to, err := os.Readlink(filepath.Join(root, "src")); to != "lib" {
			t.Errorf("src leads to %q, %v", to, err)
		}
		clean(t, root)
	})
}

// git takes what the person changed in a file along to where the change has renamed
// it. Whoever says yes has to be told, so what a change would do names that.
func TestMyEditGoesAlong(t *testing.T) {
	t.Parallel()
	body := "host: localhost\nport: 5432\nuser: app\nname: app\npool: 10\n\ntimeout: 30\nretries: 3\nlog: info\npassword:\n"
	root := project(t, "config.yaml", body)
	tr := create(t, root, "claude")
	if err := os.Rename(filepath.Join(tr.Path, "config.yaml"), filepath.Join(tr.Path, "config.example.yaml")); err != nil {
		t.Fatal(err)
	}
	c := changes(t, tr)
	into := func() Change {
		t.Helper()
		goes, err := c.Into(root)
		if err != nil {
			t.Fatal(err)
		}
		return goes
	}
	if g := into(); len(g.MovedFrom) != 0 || len(g.MovedTo) != 0 {
		t.Errorf("nothing was changed, and it moves %q to %q", g.MovedFrom, g.MovedTo)
	}
	put(t, root, "config.yaml", strings.Replace(body, "password:\n", "password: mine\n", 1))
	if g := into(); list(g.MovedFrom) != "config.yaml" || list(g.MovedTo) != "config.example.yaml" {
		t.Errorf("it moves %q to %q", g.MovedFrom, g.MovedTo)
	}
	// The yes gets the same, and so does an undo after it.
	var asked Change
	k, err := tr.Keep(c, func(goes Change) error { asked = goes; return nil })
	if err != nil || list(asked.MovedTo) != "config.example.yaml" {
		t.Fatal(asked.MovedTo, err)
	}
	put(t, root, "config.example.yaml", strings.Replace(get(t, root, "config.example.yaml"), "log: info", "log: debug", 1))
	if l := last(t, k.Tree); list(l.Goes.MovedFrom) != "config.example.yaml" || list(l.Goes.MovedTo) != "config.yaml" {
		t.Errorf("the undo moves %q to %q", l.Goes.MovedFrom, l.Goes.MovedTo)
	}
}

// A link is where it leads, not what is there. So one that the person has changed
// is theirs, also when the file behind it reads the same.
func TestMyLinkIsNotReadThrough(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		put(t, out, n, "same\n")
	}
	root := project(t)
	lead := func(dir, to string) {
		t.Helper()
		_ = os.Remove(filepath.Join(dir, "l"))
		if err := os.Symlink(filepath.Join(out, to), filepath.Join(dir, "l")); err != nil {
			t.Fatal(err)
		}
	}
	lead(root, "a")
	commitAll(t, root)
	tr := create(t, root, "claude")
	lead(tr.Path, "b")
	lead(root, "c")
	if _, err := tr.Keep(changes(t, tr), all); !isConflict(err) {
		t.Error(err)
	}
	if to, _ := os.Readlink(filepath.Join(root, "l")); to != filepath.Join(out, "c") {
		t.Errorf("the person's link leads to %q", to)
	}
}
