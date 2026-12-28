package worktree

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A project can lack a file that it had once, as after git clone --filter. git
// would fetch it by itself, from where and with what the project's settings
// say. Border-line does not, and says how to get the file.
func TestNothingIsFetched(t *testing.T) {
	both := offline
	defer func() { offline = both }()
	// The second one is enough. The oldest versions of git don't know the first.
	for _, set := range [][]string{both, both[1:]} {
		root := project(t, "far/b.txt", "not here\n")
		mark := filepath.Join(t.TempDir(), "ran")
		for _, kv := range [][2]string{
			{"core.repositoryformatversion", "1"}, {"extensions.partialClone", "origin"},
			{"remote.origin.url", root}, {"remote.origin.promisor", "true"},
			{"remote.origin.uploadpack", "echo ran >> '" + mark + "'; false"},
		} {
			run(t, root, "config", kv[0], kv[1])
		}
		id := strings.TrimSpace(run(t, root, "rev-parse", "HEAD:far/b.txt"))
		run(t, root, "sparse-checkout", "set", "--no-cone", "/*", "!/far/")
		if err := os.Remove(filepath.Join(root, ".git/objects", id[:2], id[2:])); err != nil {
			t.Fatal(err)
		}
		offline = set
		// What is left out of the project is left out of the copy.
		tr := create(t, root, "claude")
		put(t, tr.Path, "a.txt", "one\n2\nthree\n")
		tr = keep(t, tr)
		put(t, tr.Path, "a.txt", "one\n2\n3\n")
		if w, err := tr.Waiting(); err != nil || !slices.Equal(w, []string{"M a.txt"}) {
			t.Errorf("%s: after a keep these wait: %q, %v", set, w, err)
		}
		if l := tr.Loss(); l.Err != nil || !slices.Equal(l.Files, []string{"M a.txt"}) {
			t.Errorf("%s: after a keep this is new: %q, %v", set, l.Files, l.Err)
		}
		// Now the copy needs the file.
		if err := os.Remove(filepath.Join(root, ".git/info/sparse-checkout")); err != nil {
			t.Fatal(err)
		}
		base, err := Start(root)
		if err == nil {
			_, err = Create(root, base, t.TempDir(), session, "codex")
		}
		if err == nil || !strings.HasPrefix(err.Error(), lacks+"\n") {
			t.Errorf("%s: %v", set, err)
		}
		if ran := get(t, "/", mark); ran != "" {
			t.Errorf("%s: the project's program ran: %q", set, ran)
		}
	}
}
