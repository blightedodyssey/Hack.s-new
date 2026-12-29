package worktree

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// CutOff is a keep, an undo or a hand-off that was stopped in the middle, by a
// crash, a kill or a disk that failed. Some files are changed then, and others
// are not.
type CutOff struct {
	Dir string // the project or the copy it was writing into
	Ref string // the commit with the files as they were, or "" when none was changed

	root  string // the project
	stage string // see swap
}

const (
	beforeKeep = "refs/borderline/before-keep/"
	beforeSaid = "The files before Border-line changed " // and the folder, in the message of that commit
)

// CutOffs returns the keeps, undos and hand-offs of a project that were cut
// off. One that is running, also in another window, is not among them.
func CutOffs(root string) ([]CutOff, error) {
	r, err := open(root)
	if err != nil {
		return nil, err
	}
	return r.cutOffs()
}

func (r repo) cutOffs() ([]CutOff, error) {
	out, err := r.ask("for-each-ref", "--format=%(refname:lstrip=3) %(contents:subject)", beforeKeep)
	if err != nil {
		return nil, err
	}
	found := map[string]CutOff{}
	for l := range strings.Lines(out) {
		n, said, _ := strings.Cut(strings.TrimSuffix(l, "\n"), " ")
		dir := strings.TrimPrefix(said, beforeSaid)
		found[n] = CutOff{Dir: dir, Ref: beforeKeep + n, root: r.dir, stage: r.stageOf(n, dir)}
	}
	// What is in git's own folder for the project is about the project, also
	// when it had another name then. Beside it, that only holds for what was
	// stopped before the first file: a keep into another project can be there.
	for _, at := range slices.Compact([]string{r.gitDir, r.stages()}) {
		list, _ := os.ReadDir(at)
		for _, e := range list {
			n, ok := strings.CutPrefix(e.Name(), stagePrefix)
			c := CutOff{Dir: r.dir, Ref: found[n].Ref, root: r.dir, stage: filepath.Join(at, e.Name())}
			if ok && (at == r.gitDir || c.Ref == "" && !holds(filepath.Join(c.stage, "old"))) {
				found[n] = c
			}
		}
	}
	var cut []CutOff
	for _, n := range slices.Sorted(maps.Keys(found)) {
		c := found[n]
		if c.running() {
			continue
		}
		if c.Ref != "" { // it may have ended since the list was made
			if at, err := r.resolve(c.Ref); at == "" && err == nil {
				continue
			}
		}
		cut = append(cut, c)
	}
	return cut, nil
}

// stageOf finds the folder of a keep that wrote into dir, see stages.
func (r repo) stageOf(name, dir string) string {
	for _, own := range append(r.others(), r.common) {
		if p := filepath.Join(own, stagePrefix+name); isDir(p) {
			return p
		}
	}
	return filepath.Join(filepath.Dir(dir), stagePrefix+name)
}

// In reports whether it is about this folder.
func (c CutOff) In(dir string) bool { return sameCopy(c.Dir, dir) }

// running reports whether its folder is still held, see newSwap.
func (c CutOff) running() bool {
	d, err := os.Open(c.stage)
	if err != nil {
		return false
	}
	defer d.Close()
	return errors.Is(syscall.Flock(int(d.Fd()), syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

// Error says what happened, and how to get the files back. It does not say
// which of the three it was, so it has to be true for all of them.
func (c CutOff) Error() string {
	return "Changing files in " + config.Short(c.Dir) + " was cut off, so some of them may have changed and others not. " +
		"This gets the files back as they were just before that, and undoes what you changed there since. New files that were put there stay. Run it in that folder:\n" +
		"git restore --overlay --source=" + c.Ref + " --worktree -- :/"
}

// Remove deletes the files as they were.
func (c CutOff) Remove() error {
	if c.Ref != "" {
		r, err := open(c.root)
		if err != nil {
			return err
		}
		if _, err := r.do("", "update-ref", "-d", c.Ref); err != nil {
			return err
		}
	}
	return os.RemoveAll(c.stage)
}

// writing is held while files change places.
var writing sync.RWMutex

// Finish waits until no file is half way into a folder, and lets no other
// begin. It is for ending the program at once.
func Finish() { writing.Lock() }
