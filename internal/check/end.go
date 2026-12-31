package check

import (
	"bytes"
	"strings"
	"sync"
)

// end takes what a command prints, keeps the last of it, and notes whether a text
// was in it anywhere.
type end struct {
	mu    sync.Mutex
	want  []byte
	last  []byte
	more  bool // there was more than last
	found bool
}

func (e *end) Write(b []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(b)
	if !e.found && len(e.want) > 0 {
		// The text can begin in what came before.
		from := max(0, len(e.last)-len(e.want)+1)
		e.found = bytes.Contains(append(bytes.Clone(e.last[from:]), b...), e.want)
	}
	e.last = append(e.last, b...)
	if over := len(e.last) - max(longest, len(e.want)); over > 0 {
		e.last, e.more = bytes.Clone(e.last[over:]), true
	}
	return n, nil
}

func (e *end) text() (last string, found bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := strings.ToValidUTF8(string(e.last), "\uFFFD")
	if e.more {
		if _, rest, ok := strings.Cut(s, "\n"); ok {
			s = rest // the first line is only a part
		}
		s = "…\n" + s
	}
	return s, e.found
}
