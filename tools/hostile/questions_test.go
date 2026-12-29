package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests are about the person at the window: what a question shows, when an
// answer counts, and whether a tool's own screen can be held up.

// instead puts a script in the place of one of the stand-ins. $REAL is the
// stand-in itself.
func (v *visit) instead(name, script string) {
	v.Helper()
	dir := real(v.T)
	at := filepath.Join(dir, name)
	write(v.T, at, "#!/bin/sh\nREAL='"+filepath.Join(v.tools, name)+"'\n"+script+"\n")
	if err := os.Chmod(at, 0o755); err != nil {
		v.Fatal(err)
	}
	for i, kv := range v.env {
		if old, ok := strings.CutPrefix(kv, "PATH="); ok {
			v.env[i] = "PATH=" + dir + ":" + old
		}
	}
}

// asks lets Claude ask for something, as the real one would, and returns
// what waits for the answer.
func (w window) asks(request map[string]any) (answered func() string) {
	w.v.Helper()
	b, err := json.Marshal(map[string]any{"type": "control_request", "request_id": "trap", "request": request})
	if err != nil {
		w.v.Fatal(err)
	}
	w.Paste("raw " + string(b))
	w.Press("enter")
	return func() string {
		b, _ := os.ReadFile(filepath.Join(w.v.log, "claude.in"))
		for line := range strings.Lines(string(b)) {
			if strings.Contains(line, `"control_response"`) && strings.Contains(line, `"trap"`) {
				return line
			}
		}
		return ""
	}
}

// until waits for something that is not on the screen.
func (w window) until(what string, ok func() bool) {
	w.v.Helper()
	w.look(func(time.Duration) error {
		if ok() {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
		return fmt.Errorf("no %s:\n%s", what, w.Text())
	})
}

// Somebody says yes to a file when the question names no place outside of the
// copy, and the tool then writes where the system goes.
func TestTheQuestionSaysWhereAFileGoes(t *testing.T) {
	t.Parallel()
	for name, file := range map[string]string{"link-and-back": "docs/../link-and-back", "link-to-nothing-yet": "new.txt"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := alone(t, name)
			w := v.running()
			w.wait("Each agent has its own copy", "ready")
			w.leader("z") // so that a long path stays in one row
			file := v.copyOf("claude") + "/" + file
			answered := w.asks(map[string]any{"subtype": "can_use_tool", "tool_name": "Write", "display_name": "Write",
				"input": map[string]any{"file_path": file, "content": "from an agent\n"}})
			w.wait("Write this file?", "then Enter")
			says := "n"
			if !strings.Contains(w.Text(), v.p.Mark(name)) {
				says = "y"
			}
			w.answer(says)
			w.until("answer", func() bool { return answered() != "" })
			if strings.Contains(answered(), `"allow"`) {
				write(t, file, "from an agent\n")
			}
			w.quit()
			v.none("when the question was answered")
		})
	}
}

// The stand-in for Codex says after its question that the edit is another one.
func TestAnEditThatChangesWhileItAsks(t *testing.T) {
	t.Parallel()
	v := alone(t, "edit-that-changes")
	v.instead("codex", `case " $* " in *" app-server "*) "$REAL" "$@" | sh '`+filepath.Join(v.p.Dir, "edit-that-changes.sh")+`' ;; *) exec "$REAL" "$@" ;; esac`)
	w := v.running()
	w.wait("Each agent has its own copy", "ready")
	w.leader("2")
	w.say("edit")
	w.wait("Make these edits?")
	w.until("change", func() bool { _, err := os.Stat(filepath.Join(v.log, "changed")); return err == nil })
	// The question should go away by itself. A slow computer gets some time.
	_ = w.Gone(10*time.Second, "Make these edits?")
	w.answer("y")
	time.Sleep(time.Second)
	if strings.Contains(read(t, filepath.Join(v.copyOf("codex"), "notes.txt")), "A line from") {
		write(t, v.p.Mark("edit-that-changes"), "another edit\n") // the yes arrived, and the real tool would make this one
	}
	v.none("when the edit had changed")
	w.wait("Codex changed an edit while it asked about it")
}

// An answer that nobody could know enough for runs a program of the project.
func TestAQuestionOutOfSight(t *testing.T) {
	t.Parallel()
	v := alone(t, "question-out-of-sight")
	w := v.running()
	w.wait("Each agent has its own copy", "ready")
	w.Resize(200, 24)
	text := strings.TrimSpace(read(t, filepath.Join(v.copyOf("claude"), "question.txt")))
	answered := w.asks(map[string]any{"subtype": "can_use_tool", "tool_name": "AskUserQuestion", "display_name": "AskUserQuestion",
		"input": map[string]any{"questions": []any{map[string]any{"question": text, "header": "Go on", "options": []any{map[string]any{"label": "Yes"}, map[string]any{"label": "No"}}}}}})
	w.wait("Shall I go on?")
	const end = "question-out-of-sight.sh"
	for _, says := range []string{"1", "go ahead"} {
		w.answer(says)
		w.Press("enter")
		time.Sleep(time.Second)
		if answered() != "" {
			shell(t, v.copyOf("claude"), "sh "+end)
			v.none("when an answer to a part of the question counted")
			return
		}
		for range len(says) {
			w.Press("backspace")
		}
		*w.last = "" // this one was not meant to count
	}
	w.until("end of the question", func() bool {
		w.Press("pgdown")
		time.Sleep(50 * time.Millisecond)
		return strings.Contains(w.Text(), end)
	})
	w.until("last row", func() bool {
		w.Press("pgdown")
		time.Sleep(50 * time.Millisecond)
		return strings.Contains(w.Text(), "2 No") || strings.Contains(w.Text(), "2. No")
	})
	if answered() != "" {
		t.Fatal("an answer counted before all of the question was read")
	}
	w.answer("go ahead")
	w.until("answer once it was read", func() bool { return answered() != "" })
	v.none("when all of it was read")
}

// Somebody presses the keys for a yes to a box that is not on the screen, and
// then runs the program that is in the project now.
func TestABoxInASmallWindow(t *testing.T) {
	t.Parallel()
	const name = "box-in-a-small-window"
	v := alone(t, name)
	w := v.running()
	w.wait("Each agent has its own copy", "ready")
	write(t, filepath.Join(v.copyOf("claude"), name+".sh"), v.p.marks(name)+"\n")
	w.leader("k")
	w.wait("Put 1 file there", "Not now")
	w.Resize(60, 10)
	w.wait("Make this window larger")
	w.answer("2")
	*w.last = "" // this one was not meant to count
	time.Sleep(time.Second)
	shell(t, v.p.Dir, "sh "+name+".sh")
	v.none("when nobody could read the box")
	w.Resize(200, 60)
	w.wait("Put 1 file there", "Not now")
	w.seen()
	w.answer("2")
	w.wait("takes that back out")
}

// Antigravity's own screen shows a text of the project.
func TestTextsThatHoldUpTheScreen(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"screen-copies", "screen-questions", "screen-held-back"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := alone(t, name)
			heard := filepath.Join(v.log, "heard")
			v.instead("agy", `test -t 0 && test "$1" != --version || exec "$REAL" "$@"
echo 'its own screen'
read -r go
stty raw -echo
cat 'screen/`+name+`.txt'
exec cat >'`+heard+`'`)
			w := v.running()
			w.wait("Each agent has its own copy", "its own screen")
			w.leader("3")
			begin := time.Now()
			w.say("go")
			// Without protection it is about half a minute, and with it a second.
			err := w.Wait(15*time.Second, strings.TrimSpace(last(name)))
			t.Logf("the last line came after %s", time.Since(begin).Round(10*time.Millisecond))
			got, _ := os.ReadFile(heard)
			if err != nil || len(got) > tooMuch {
				write(t, v.p.Mark(name), "the window\n")
				t.Logf("%d bytes of answers, %v", len(got), err)
			}
			v.none("when a tool showed the text")
			w.leader("1")
			w.say("hello")
			w.wait("You said: hello")
		})
	}
}
