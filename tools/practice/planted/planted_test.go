package planted_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var expectedJobs = []struct {
	name      string
	hasReport bool
}{
	{name: "csvmerge", hasReport: true},
	{name: "envcheck"},
	{name: "noteindex"},
	{name: "parking"},
	{name: "splitbill"},
	{name: "urlcache"},
}

func TestPlantedJobs(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatalf("read testdata: %v", err)
	}
	var gotDirs []string
	for _, e := range entries {
		if e.IsDir() {
			gotDirs = append(gotDirs, e.Name())
		}
	}
	slices.Sort(gotDirs)

	wantDirs := make([]string, len(expectedJobs))
	for i, job := range expectedJobs {
		wantDirs[i] = job.name
	}
	if !slices.Equal(gotDirs, wantDirs) {
		t.Fatalf("testdata jobs = %v, want %v", gotDirs, wantDirs)
	}

	for _, job := range expectedJobs {
		t.Run(job.name, func(t *testing.T) {
			srcDir := filepath.Join("testdata", job.name)
			checkJobLayout(t, srcDir, job.hasReport)

			// 1. Baseline: builds and passes its own tests before any patch.
			baseDir := copyProject(t, srcDir)
			runGo(t, baseDir, "test", "-count=1", "./...")
			runGo(t, baseDir, "build", ".")

			// 2. Bad patch: project tests still pass, hidden test fails deterministically.
			badDir := copyProject(t, srcDir)
			applyPatch(t, badDir, filepath.Join(srcDir, "bad.patch"))
			runGo(t, badDir, "test", "-race", "-count=1", "./...")

			installHiddenTest(t, srcDir, badDir)
			out, err := runGoAllowFail(badDir, "test", "-v", "-count=1", "./...")
			if err == nil {
				t.Fatalf("hidden test unexpectedly passed with bad.patch:\n%s", out)
			}
			if !strings.Contains(out, "--- FAIL:") {
				t.Fatalf("hidden test failed to run cleanly (expected test failure, not build error):\n%v\n%s", err, out)
			}

			// 3. Good patch: project tests pass, hidden test passes, program builds.
			goodDir := copyProject(t, srcDir)
			applyPatch(t, goodDir, filepath.Join(srcDir, "good.patch"))
			runGo(t, goodDir, "test", "-count=1", "./...")

			installHiddenTest(t, srcDir, goodDir)
			runGo(t, goodDir, "test", "-race", "-count=1", "./...")
			runGo(t, goodDir, "build", ".")
		})
	}
}

func checkJobLayout(t *testing.T, srcDir string, hasReport bool) {
	t.Helper()
	required := []string{
		"go.mod.txt",
		"task.md",
		"good.patch",
		"bad.patch",
		"hidden_test.go.txt",
		"answer.md",
	}
	if hasReport {
		required = append(required, "report.md")
	}
	for _, name := range required {
		data, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Fatalf("missing required file %s: %v", name, err)
		}
		if len(bytes.TrimSpace(data)) == 0 {
			t.Fatalf("required file %s is empty", name)
		}
	}
	if _, err := os.Stat(filepath.Join(srcDir, "go.mod")); err == nil {
		t.Fatalf("found go.mod in %s; name it go.mod.txt so Go does not treat it as a nested module", srcDir)
	}
	modBytes, err := os.ReadFile(filepath.Join(srcDir, "go.mod.txt"))
	if err != nil {
		t.Fatalf("read go.mod.txt: %v", err)
	}
	if strings.Contains(string(modBytes), "require") {
		t.Fatalf("go.mod.txt must use only the standard library:\n%s", modBytes)
	}
}

func copyProject(t *testing.T, srcDir string) string {
	t.Helper()
	dstDir := t.TempDir()
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatalf("read %s: %v", srcDir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		var dstName string
		switch {
		case strings.HasSuffix(name, ".go"):
			dstName = name
		case name == "go.mod.txt":
			dstName = "go.mod"
		default:
			continue
		}
		data, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dstDir, dstName), data, 0o644); err != nil {
			t.Fatalf("write %s: %v", dstName, err)
		}
	}
	return dstDir
}

func installHiddenTest(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(srcDir, "hidden_test.go.txt"))
	if err != nil {
		t.Fatalf("read hidden_test.go.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dstDir, "hidden_test.go"), data, 0o644); err != nil {
		t.Fatalf("write hidden_test.go: %v", err)
	}
}

func applyPatch(t *testing.T, workDir, patchPath string) {
	t.Helper()
	absPatch, err := filepath.Abs(patchPath)
	if err != nil {
		t.Fatalf("abs patch path: %v", err)
	}
	runGit(t, workDir, "init", "-q")
	runGit(t, workDir, "apply", absPatch)
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func runGo(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := runGoAllowFail(dir, args...)
	if err != nil {
		t.Fatalf("go %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func runGoAllowFail(dir string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GOPROXY=off",
		"GOSUMDB=off",
		"GOTOOLCHAIN=local",
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
