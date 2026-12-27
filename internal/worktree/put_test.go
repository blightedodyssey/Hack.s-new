package worktree

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// again runs one test in a new process that is started in a special way, and
// tells whether this is that process.
func again(t *testing.T, how func(cmd *exec.Cmd)) bool {
	if os.Getenv("HARNESS_TEST_AGAIN") == t.Name() {
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "HARNESS_TEST_AGAIN="+t.Name())
	how(cmd)
	out, err := cmd.CombinedOutput()
	if errors.Is(err, syscall.EPERM) || errors.Is(err, exec.ErrNotFound) {
		t.Skipf("this system does not allow it: %v", err)
	}
	if err != nil || !bytes.Contains(out, []byte("--- PASS: "+t.Name())) {
		t.Errorf("%v\n%s", err, out)
	}
	return false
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
		{"has an empty folder there", func(t *testing.T, root string) { _ = os.MkdirAll(filepath.Join(root, "dir/new"), 0o755) }, ""},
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
	if err := Put(root, c); err == nil || err.Error() != "nothing was written: the copies need git 2.40 or newer, and this is 2.39" || exists(root, "x") {
		t.Errorf("%v", err)
	}
}

func TestPutKeepsPermissions(t *testing.T) {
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
			if err == nil || !strings.HasPrefix(err.Error(), "nothing was written: locked/") || !strings.HasSuffix(err.Error(), " could not be replaced: permission denied") {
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
	// A small disk that only this process and what it starts can see.
	small := func(cmd *exec.Cmd) {
		cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWUSER,
			UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
			GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}}}
	}
	if !again(t, small) {
		return
	}
	disk := t.TempDir()
	if err := syscall.Mount("tmpfs", disk, "tmpfs", 0, "size=7m"); err != nil {
		t.Skipf("this system does not allow a small disk: %v", err)
	}
	defer syscall.Unmount(disk, 0)
	from := project(t, "thesis.txt", "1\n2\n3\n4\n5\n", "b.txt", "b\n")
	root := filepath.Join(disk, "app")
	run(t, disk, "clone", "-q", from, root)
	tr := create(t, root, "claude")
	// Random, so git can't make it small. Enough for git to store it once,
	// and not enough for the file as well.
	big := make([]byte, 4<<20)
	f, err := os.Open("/dev/urandom")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Read(big)
	f.Close()
	put(t, tr.Path, "a.bin", string(big))
	put(t, tr.Path, "thesis.txt", "one\n2\n3\n4\n5\n")
	put(t, tr.Path, "b.txt", "B\n")
	c := changes(t, tr)
	put(t, root, "thesis.txt", "1\n2\n3\n4\n5\nmy own line\n")
	before := files(t, root)
	if err := Put(root, c); err == nil || !strings.HasPrefix(err.Error(), "nothing was written: the new files could not be prepared, maybe because the disk is full: ") {
		t.Errorf("%v", err)
	}
	same(t, "the project", before, files(t, root))
	clean(t, root)
}

// harness is killed in the middle. Nothing of the person is lost: each file
// is the old one or the new one, and git has all the old ones.
func TestPutKilledInTheMiddle(t *testing.T) {
	const many = 3000
	name := func(i int) string { return fmt.Sprintf("src/%d/%d.txt", i%20, i) }
	if dir := os.Getenv("HARNESS_TEST_PUT"); dir != "" {
		tr := Tree{Root: dir, Path: os.Getenv("HARNESS_TEST_COPY"), Base: os.Getenv("HARNESS_TEST_BASE")}
		c := changes(t, tr)
		fmt.Println("ready")
		if err := Put(dir, c); err != nil {
			t.Fatal(err)
		}
		return
	}
	root := project(t)
	for i := range many {
		put(t, root, name(i), fmt.Sprintf("%d\n2\n3\n4\n5\n", i))
	}
	commitAll(t, root)
	tr := create(t, root, "claude")
	for i := range many {
		if i%10 == 0 {
			_ = os.Remove(filepath.Join(tr.Path, name(i)))
		} else {
			put(t, tr.Path, name(i), fmt.Sprintf("%d\n2\n3\n4\nfive\n", i))
		}
	}
	for i := range many {
		if i%10 != 0 {
			put(t, root, name(i), fmt.Sprintf("mine\n%d\n2\n3\n4\n5\n", i))
		}
	}
	before, was := files(t, root), state(t, root)

	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), "HARNESS_TEST_PUT="+root, "HARNESS_TEST_COPY="+tr.Path, "HARNESS_TEST_BASE="+tr.Base)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	moved := func() bool {
		left, _ := filepath.Glob(filepath.Join(root, ".git", stagePrefix+"*/old/src/1/*"))
		return len(left) > 20
	}
	for end := time.Now().Add(time.Minute); !moved(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the keep never began")
		}
	}
	_ = cmd.Process.Kill()
	if err := cmd.Wait(); err == nil {
		t.Skip("the keep was done before it could be killed")
	}

	now := files(t, root)
	replaced := 0
	for i := range many {
		n := name(i)
		switch now[n] {
		case before[n]:
		case fmt.Sprintf("-rw-r--r-- %q", fmt.Sprintf("mine\n%d\n2\n3\n4\nfive\n", i)):
			replaced++
		default:
			if i%10 != 0 {
				t.Errorf("%s is %q", n, now[n])
			}
		}
	}
	if replaced == 0 || replaced == many*9/10 {
		t.Errorf("not killed in the middle: %d files were replaced", replaced)
	}
	if state(t, root) != was {
		t.Error("the project's git state changed")
	}
	// What the documentation says gets everything back.
	ref := strings.TrimSpace(run(t, root, "for-each-ref", "--format=%(refname)", "refs/harness/before-keep"))
	run(t, root, "restore", "--source="+ref, "--worktree", "--", ".")
	same(t, "after getting the files back", before, files(t, root))
	// And the change can still be kept.
	keep(t, tr)
	if exists(root, name(0)) || get(t, root, name(1)) != "mine\n1\n2\n3\n4\nfive\n" {
		t.Error("the change did not arrive")
	}
}

// The person saves a file while git reads the files, or while it writes the
// new ones. A filter is a way to do something at just that moment.
func TestPutWhileThePersonWorks(t *testing.T) {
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
		if err := Put(root, c); err == nil || err.Error() != "nothing was written: a.txt changed at this moment. Try again" {
			t.Errorf("%s: %v", moment, err)
		}
		if get(t, root, "a.txt") != "saved just now\n" || get(t, root, "x.up") != "mine\na\nb\n" {
			t.Errorf("%s: %q %q", moment, get(t, root, "a.txt"), get(t, root, "x.up"))
		}
		clean(t, root)
	}
}

// When not even going back works, the old files stay and the person hears
// where they are.
func TestPutThatCannotGoBack(t *testing.T) {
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
	err = s.all("refs/harness/before-keep/x")
	old := filepath.Join(root, ".git", filepath.Base(s.stage), "old")
	s.close()
	if _, ok := err.(halfway); !ok || !strings.Contains(err.Error(), "b.txt changed at this moment") || !strings.Contains(err.Error(), "the disk is gone. They are in "+old+", and in the commit refs/harness/before-keep/x") {
		t.Errorf("%v", err)
	}
	if !isDir(old) || get(t, root, "a.txt") != "one\ntwo\nthree\n" || get(t, root, "b.txt") != "saved just now\n" {
		t.Error("the files are not where they should be")
	}
}
