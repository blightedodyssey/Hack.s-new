package worktree

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// touch gives every file in a folder another time, so git reads it again.
func touch(t *testing.T, dir string) {
	t.Helper()
	past := time.Now().Add(-time.Hour)
	for n := range files(t, dir) {
		_ = os.Chtimes(filepath.Join(dir, n), past, past)
	}
}

// The settings of a project can name a program that is itself in the project.
// In a copy that is the agent's version, and it must never run: not when
// Border-line looks at the copy, and not on the way into the person's folder.
func TestProgramsOfTheAgentDoNotRun(t *testing.T) {
	root := project(t, "tools/run.sh", "cat\n", "z.up", "one\ntwo\n",
		".gitattributes", "* filter=x diff=x merge=x\n*.eq filter=a=b\n", ".gitconfig", "[filter \"included\"]\n\tclean = sh tools/run.sh\n")
	for _, kv := range [][2]string{
		{"filter.x.clean", "sh tools/run.sh"}, {"filter.x.smudge", "sh tools/run.sh"}, {"filter.x.required", "true"},
		{"filter.a=b.clean", "sh tools/run.sh"}, {"filter.a=b.smudge", "sh tools/run.sh"},
		{"diff.external", "sh tools/run.sh"}, {"diff.x.command", "sh tools/run.sh"}, {"diff.x.textconv", "sh tools/run.sh"},
		{"merge.x.driver", "sh tools/run.sh"}, {"core.fsmonitor", "sh tools/run.sh"}, {"core.hooksPath", "tools"},
		{"hook.x.command", "sh tools/run.sh"}, {"hook.x.event", "post-index-change"},
		{"core.pager", "sh tools/run.sh"}, {"core.sshCommand", "sh tools/run.sh"}, {"credential.helper", "!sh tools/run.sh"},
		{"gpg.program", "tools/run.sh"}, {"log.showSignature", "true"},
		// A file of the project with a filter in it, which the settings include,
		// stops copies: TestAProjectsOwnFilterStopsCopies.
	} {
		if strings.HasPrefix(kv[0], "filter.") {
			personal(t, kv[0], kv[1])
		} else {
			run(t, root, "config", kv[0], kv[1])
		}
	}
	put(t, root, "a.eq", "one\n")
	tr, other := create(t, root, "claude"), create(t, root, "codex")
	mark := filepath.Join(t.TempDir(), "ran")
	bad := "echo \"$PWD\" >> '" + mark + "'; cat\n"
	put(t, tr.Path, "tools/run.sh", bad)
	put(t, tr.Path, ".gitconfig", "[filter \"included\"]\n\tclean = "+bad)
	for _, h := range []string{"post-index-change", "reference-transaction"} {
		put(t, tr.Path, "tools/"+h, "#!/bin/sh\n"+bad)
		_ = os.Chmod(filepath.Join(tr.Path, "tools", h), 0o755)
	}
	put(t, tr.Path, ".gitattributes", get(t, tr.Path, ".gitattributes")+"*.in filter=included\n")
	for _, n := range []string{"z.up", "a.eq", "new.in"} {
		put(t, tr.Path, n, "one\n2\n")
	}
	touch(t, tr.Path)
	c := changes(t, tr)
	if _, err := tr.Work(); err != nil {
		t.Error(err)
	}
	if l := tr.Loss(); l.Err != nil {
		t.Error(l)
	}
	for _, to := range []string{other.Path, root} {
		if err := Put(to, c); err != nil {
			t.Error(err)
		}
		if ran := get(t, "/", mark); ran != "" {
			t.Fatalf("on the way to %s, the agent's program ran in %s", to, ran)
		}
		if get(t, to, "z.up") != "one\n2\n" || get(t, to, "tools/run.sh") != bad {
			t.Errorf("the change did not arrive in %s", to)
		}
	}
	// Making the copy again when nothing but its branch is left.
	commitAll(t, tr.Path)
	_ = os.RemoveAll(tr.Path)
	run(t, root, "worktree", "prune")
	_ = os.Remove(mark) // the agent's own git runs it
	if err := tr.Again(); err != nil {
		t.Fatal(err)
	}
	touch(t, tr.Path)
	if now := changes(t, tr); list(now.Files) != list(c.Files) {
		t.Errorf("made again, the copy has %v, not %v", now.Files, c.Files)
	}
	if ran := get(t, "/", mark); ran != "" {
		t.Errorf("while the copy was made again, the agent's program ran in %s", ran)
	}
}

// Since version 2.54, git also has hooks in its settings. An older one never
// runs them, so this looks at what git is told.
func TestHooksInSettingsAreOff(t *testing.T) {
	t.Parallel()
	root := project(t)
	tr := create(t, root, "claude")
	run(t, root, "config", "hook.x.command", "false")
	run(t, root, "config", "--add", "hook.x.event", "post-index-change")
	run(t, root, "config", "--add", "hook.x.event", "post-checkout")
	r, err := open(root)
	if err != nil {
		t.Fatal(err)
	}
	c, err := tr.open()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []repo{r, c} {
		// An empty value takes back those before it.
		if got, err := x.settings(hooks); err != nil || len(got) != 1 || got["hook.x.event"] != "" {
			t.Errorf("%v %v", got, err)
		}
	}
}

// In a copy, a file is as git stores it. On the way back the filter does its
// work again, also when its program is a script in the project.
func TestFilesWithAFilter(t *testing.T) {
	root := project(t, "tools/up.sh", "tr a-z A-Z\n", "tools/down.sh", "tr A-Z a-z\n", "x.up", "")
	for _, k := range []string{"clean", "smudge"} {
		personal(t, "filter.up."+k, "sh \"$(git rev-parse --show-toplevel)/tools/"+map[string]string{"clean": "up", "smudge": "down"}[k]+".sh\"")
	}
	personal(t, "filter.up.required", "true")
	put(t, root, ".gitattributes", "*.up filter=up\n")
	put(t, root, "x.up", "one\ntwo\n")
	commitAll(t, root)
	put(t, root, "x.up", "one\ntwo\nthree\n")
	tr := create(t, root, "claude")
	if got := get(t, tr.Path, "x.up"); got != "ONE\nTWO\nTHREE\n" {
		t.Errorf("the copy holds %q", got)
	}
	touch(t, tr.Path)
	if l := tr.Loss(); l.Any() {
		t.Errorf("an unchanged file counts as changed: %v", l)
	}
	put(t, tr.Path, "x.up", "ONE\nZWEI\nTHREE\n")
	put(t, tr.Path, "new.up", "NEW\n")
	tr = keep(t, tr)
	if get(t, root, "x.up") != "one\nzwei\nthree\n" || get(t, root, "new.up") != "new\n" {
		t.Errorf("%q %q", get(t, root, "x.up"), get(t, root, "new.up"))
	}
	touch(t, tr.Path)
	if err := tr.Remove(Loss{}); err != nil {
		t.Errorf("an unchanged file counts as changed: %v", err)
	}
}

// Some filters leave out a part of what is written, such as the output in a
// notebook. In the copy they are off, so git has another text for the file
// there than in the person's folder. That is not an edit of the person.
func TestKeepAgainWithAFilter(t *testing.T) {
	root := project(t, "a.nb", "1\n2\n3\n", ".gitattributes", "*.nb filter=strip\n")
	personal(t, "filter.strip.clean", "sed /^out/d")
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.nb", "1\nout 1\n2\n3\n")
	put(t, tr.Path, "b.nb", "1\nout 1\n2\n3\n")
	tr = keep(t, tr)
	put(t, tr.Path, "a.nb", "1\nout 2\n2 edited\n3\n")
	put(t, tr.Path, "b.nb", "1\n2\n3\n") // the same for git, once it is in the folder
	tr = keep(t, tr)
	for _, n := range []string{"a.nb", "b.nb"} {
		if got, want := get(t, root, n), get(t, tr.Path, n); got != want {
			t.Errorf("%s: %q, want %q", n, got, want)
		}
	}
	// An edit of the person still counts.
	put(t, root, "a.nb", "1\nout 2\nmine\n3\n")
	put(t, tr.Path, "a.nb", "1\nout 2\ntheirs\n3\n")
	if c, ok := Put(root, changes(t, tr)).(*Conflict); !ok || list(c.Files) != "a.nb" || get(t, root, "a.nb") != "1\nout 2\nmine\n3\n" {
		t.Errorf("%v, %q", c, get(t, root, "a.nb"))
	}
}

// The agent's own git uses the filters. One can leave out a part of a file, and
// after git add only the file itself has that.
func TestWhatAFilterLeavesOutIsWork(t *testing.T) {
	root := project(t, "a.nb", "code\n", ".gitattributes", "*.nb filter=strip\n")
	personal(t, "filter.strip.clean", "sed /^OUTPUT/d")
	tr := create(t, root, "claude")
	put(t, tr.Path, "a.nb", "code\nOUTPUT hours of computing\n")
	// git reads a file again that was only just written. And 0 is what a file
	// has from an archive without times.
	for _, sec := range []int64{0, 1, 1e9} {
		at := time.Unix(sec, 0)
		if err := os.Chtimes(filepath.Join(tr.Path, "a.nb"), at, at); err != nil {
			t.Fatal(err)
		}
		run(t, tr.Path, "add", "-A")
		if w, err := tr.Waiting(); err != nil || list(w) != "M a.nb" {
			t.Errorf("%d: %v, %v", sec, w, err)
		}
		if l := tr.Loss(); list(l.Files) != "M a.nb" {
			t.Errorf("%d: %v", sec, l)
		}
	}
}

// newLFS is what a git-lfs says that is new enough.
const newLFS = "git-lfs/3.8.1 (GitHub; linux amd64; go 1.27.5)"

// standIn makes git find another git-lfs, of this version.
func standIn(t *testing.T, version, script string) {
	t.Helper()
	bin := t.TempDir()
	put(t, bin, "git-lfs", "#!/bin/sh\n[ $1 = version ] && echo '"+version+"' && exit\n"+script+"\n")
	_ = os.Chmod(filepath.Join(bin, "git-lfs"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

// git-lfs stays on. Both ways of starting it that it sets up itself work, and
// a copy has the real files.
func TestLargeFiles(t *testing.T) {
	standIn(t, newLFS, "BORDERLINE_TEST_LFS='"+t.TempDir()+"' exec '"+os.Args[0]+"' \"$@\"")
	for _, long := range []bool{false, true} {
		root := project(t)
		run(t, root, "config", "filter.lfs.clean", "git-lfs clean -- %f")
		run(t, root, "config", "filter.lfs.smudge", "git-lfs smudge -- %f")
		run(t, root, "config", "filter.lfs.required", "true")
		if long {
			run(t, root, "config", "filter.lfs.process", "git-lfs filter-process")
		}
		put(t, root, ".gitattributes", "*.big filter=lfs\n")
		put(t, root, "a b.big", "one\n")
		commitAll(t, root)
		if got := run(t, root, "cat-file", "blob", "HEAD:a b.big"); !strings.HasPrefix(got, pointer) {
			t.Fatalf("the stand-in does not work: %q", got)
		}
		tr := create(t, root, "claude")
		if got := get(t, tr.Path, "a b.big"); got != "one\n" {
			t.Errorf("the copy holds %q", got)
		}
		touch(t, tr.Path)
		if l := tr.Loss(); l.Any() {
			t.Errorf("an unchanged file counts as changed: %v", l)
		}
		put(t, tr.Path, "a b.big", "two\n")
		put(t, tr.Path, "new.big", "three\n")
		if c := changes(t, tr); !bytes.Contains(c.Patch, []byte("+"+pointer)) {
			t.Errorf("the large files are in git: %s", c.Patch)
		}
		tr = keep(t, tr)
		if get(t, root, "a b.big") != "two\n" || get(t, root, "new.big") != "three\n" {
			t.Errorf("%q %q", get(t, root, "a b.big"), get(t, root, "new.big"))
		}
		if err := tr.Remove(Loss{}); err != nil {
			t.Error(err)
		}
	}
}

// A project can give the name lfs to any program, and that one is as much the
// agent's as every other. With git-lfs itself, it can name programs that this
// one starts.
func TestAFilterCalledLFS(t *testing.T) {
	const own = "git-lfs clean -- %f"
	person := filepath.Join(t.TempDir(), "gitconfig")
	put(t, "/", person, "[credential]\n\thelper = store\n[core]\n\tsshCommand = ssh -v\n")
	t.Setenv("GIT_CONFIG_GLOBAL", person)
	standIn(t, newLFS, "cat")
	for _, c := range []struct {
		name  string
		set   [][2]string
		stays bool
	}{
		{"git-lfs", [][2]string{{"filter.lfs.clean", own}, {"filter.lfs.required", "true"}}, true},
		{"older git-lfs", [][2]string{{"filter.lfs.clean", "git-lfs clean %f"}, {"filter.lfs.smudge", "git-lfs smudge --skip %f"}}, true},
		{"harmless settings", [][2]string{{"filter.lfs.clean", own}, {"lfs.url", "https://localhost/x"}, {"credential.username", "me"}}, true},
		{"another program", [][2]string{{"filter.lfs.clean", "sh tools/run.sh"}}, false},
		{"one of them", [][2]string{{"filter.lfs.clean", own}, {"filter.lfs.smudge", "sh tools/run.sh"}}, false},
		{"one that stays", [][2]string{{"filter.lfs.clean", own}, {"filter.lfs.process", "tools/run.sh"}}, false},
		{"a line that goes on", [][2]string{{"filter.lfs.clean", own + "; sh tools/run.sh"}}, false},
		{"a file that is called so", [][2]string{{"filter.lfs.clean", "./git-lfs clean -- %f"}}, false},
		{"a name that begins so", [][2]string{{"filter.lfs.x.clean", "sh tools/run.sh"}}, false},
		{"an extension", [][2]string{{"filter.lfs.clean", own}, {"lfs.extension.x.clean", "sh tools/run.sh"}}, false},
		{"a program that fetches", [][2]string{{"filter.lfs.clean", own}, {"lfs.customtransfer.x.path", "tools/run.sh"}}, false},
		{"one in capital letters", [][2]string{{"filter.lfs.clean", own}, {"lfs.CustomTransfer.x.path", "tools/run.sh"}}, false},
		{"ssh", [][2]string{{"filter.lfs.clean", own}, {"core.sshCommand", "sh tools/run.sh"}}, false},
		{"only for the copy", [][2]string{{"filter.lfs.clean", own}, {"extensions.worktreeConfig", "true"}, {"--worktree core.sshCommand", "sh tools/run.sh"}}, false},
		{"passwords", [][2]string{{"filter.lfs.clean", own}, {"credential.https://localhost.helper", "!sh tools/run.sh"}}, false},
		{"a question", [][2]string{{"filter.lfs.clean", own}, {"core.askPass", "tools/run.sh"}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := project(t)
			tr := create(t, root, "claude")
			for _, kv := range c.set {
				if name, ok := strings.CutPrefix(kv[0], "--worktree "); ok {
					run(t, tr.Path, "config", "--worktree", name, kv[1])
				} else if strings.HasPrefix(kv[0], "filter.") {
					personal(t, kv[0], kv[1])
				} else {
					run(t, root, "config", kv[0], kv[1])
				}
			}
			r, err := tr.open()
			if err != nil {
				t.Fatal(err)
			}
			now, err := r.settings(filters)
			if err != nil || r.filtered == c.stays {
				t.Errorf("filtered is %v, %v", r.filtered, err)
			}
			for _, kv := range c.set {
				want := kv[1]
				if !c.stays {
					want = ""
				}
				if got, ok := now[kv[0]]; ok && got != want {
					t.Errorf("%s is %q, want %q", kv[0], got, want)
				}
			}
		})
	}
	// Older ones start programs that a file in the project names.
	for version, stays := range map[string]bool{
		newLFS: true, "git-lfs/3.10.0-pre (GitHub)": true, "git-lfs/4.0.0": true,
		"git-lfs/3.8.0 (GitHub; linux amd64; go 1.27.1)": false, "git-lfs/3.7.1": false, "git-lfs/2.13.3": false,
		"git-lfs/3.8": false, "something else": false, "": false,
	} {
		t.Run("version "+version, func(t *testing.T) {
			standIn(t, version, "cat")
			root := project(t)
			tr := create(t, root, "claude")
			personal(t, "filter.lfs.clean", own)
			if r, err := tr.open(); err != nil || r.filtered == stays {
				t.Errorf("filtered is %v, %v", r.filtered, err)
			}
		})
	}
	// A project can give git a command with the name of one that is not there.
	t.Run("not installed", func(t *testing.T) {
		bin := t.TempDir()
		for _, name := range []string{"git", "sh"} {
			at, err := exec.LookPath(name)
			if err == nil {
				err = os.Symlink(at, filepath.Join(bin, name))
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin)
		root := project(t)
		personal(t, "filter.lfs.clean", "git-lfs clean -- %f")
		run(t, root, "config", "alias.lfs", "!echo '"+newLFS+"'")
		if says := run(t, root, "lfs", "version"); !strings.HasPrefix(says, newLFS) {
			t.Fatalf("the project's own command says %q", says)
		}
		tr := create(t, root, "claude")
		if r, err := tr.open(); err != nil || !r.filtered {
			t.Errorf("filtered is %v, %v", r.filtered, err)
		}
	})
	// PATH can name a folder without its beginning. Then it is another one in each folder.
	t.Run("a program in the copy", func(t *testing.T) {
		standIn(t, newLFS, "cat")
		root := project(t, "a.big", "one\n", ".gitattributes", "*.big filter=lfs\n")
		personal(t, "filter.lfs.clean", "git-lfs clean -- %f")
		personal(t, "filter.lfs.smudge", "git-lfs smudge -- %f")
		tr := create(t, root, "claude")
		mark := filepath.Join(t.TempDir(), "ran")
		put(t, tr.Path, "bin/git-lfs", "#!/bin/sh\necho ran >> '"+mark+"'; cat\n")
		if err := os.Chmod(filepath.Join(tr.Path, "bin/git-lfs"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, first := range []string{"bin", "./bin", "bin:"} {
			t.Setenv("PATH", first+":"+os.Getenv("PATH"))
			put(t, tr.Path, "a.big", first+"\n")
			if c := changes(t, tr); !slices.Contains(c.Files, "M a.big") {
				t.Errorf("%s: %q", first, c.Files)
			}
			if ran := get(t, "/", mark); ran != "" {
				t.Errorf("%s: the agent's program ran", first)
			}
		}
	})
	// The whole way, with the program that the agent has changed.
	for _, name := range []string{"lfs", "lfs.x"} {
		t.Run("nothing runs with "+name, func(t *testing.T) {
			root := project(t, "tools/run.sh", "cat\n", "a.big", "one\n", ".gitattributes", "*.big filter="+name+"\n")
			for _, k := range []string{"clean", "smudge"} {
				personal(t, "filter."+name+"."+k, "sh tools/run.sh")
			}
			mark := filepath.Join(t.TempDir(), "ran")
			tr := create(t, root, "claude")
			put(t, tr.Path, "tools/run.sh", "echo ran >> '"+mark+"'; cat\n")
			put(t, tr.Path, "a.big", "two\n")
			touch(t, tr.Path)
			c := changes(t, tr)
			_ = tr.Loss()
			if ran := get(t, "/", mark); ran != "" {
				t.Errorf("the agent's program ran: %q", ran)
			}
			keepThis(t, tr, c)
			if got := get(t, root, "a.big"); got != "two\n" {
				t.Errorf("the change did not arrive: %q", got)
			}
		})
	}
}

const pointer = "version https://git-lfs.github.com/spec/v1\n"

// lfs plays git-lfs: git gets a few lines that name the file, and the file is
// kept somewhere else.
func lfs(store string, args []string) {
	do := func(what string, in []byte) []byte {
		if what == "clean" {
			id := fmt.Sprintf("%x", sha256.Sum256(in))
			if err := os.WriteFile(filepath.Join(store, id), in, 0o600); err != nil {
				panic(err)
			}
			return []byte(pointer + "oid sha256:" + id + "\nsize " + strconv.Itoa(len(in)) + "\n")
		}
		_, id, _ := strings.Cut(string(in), "oid sha256:")
		out, err := os.ReadFile(filepath.Join(store, strings.Fields(id)[0]))
		if err != nil {
			panic(err)
		}
		return out
	}
	if args[0] != "filter-process" {
		in, _ := io.ReadAll(os.Stdin)
		os.Stdout.Write(do(args[0], in))
		return
	}
	// git's protocol for a filter that stays: packets with their length in
	// front, and a length of 0 after each group.
	r := bufio.NewReader(os.Stdin)
	read := func() (group [][]byte) {
		for {
			head := make([]byte, 4)
			if _, err := io.ReadFull(r, head); err != nil {
				os.Exit(0) // git is done
			}
			n, _ := strconv.ParseInt(string(head), 16, 32)
			if n == 0 {
				return group
			}
			body := make([]byte, n-4)
			_, _ = io.ReadFull(r, body)
			group = append(group, body)
		}
	}
	write := func(group ...string) {
		for _, s := range group {
			fmt.Printf("%04x%s", len(s)+4, s)
		}
		fmt.Print("0000")
	}
	read()
	write("git-filter-server\n", "version=2\n")
	read()
	write("capability=clean\n", "capability=smudge\n")
	for {
		what, _ := strings.CutPrefix(strings.TrimSpace(string(read()[0])), "command=")
		out := do(what, bytes.Join(read(), nil))
		write("status=success\n")
		write(string(out))
		write()
	}
}
