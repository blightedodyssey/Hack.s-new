package skills

import (
	"strings"
	"testing"
)

// Between quotes, the name of a file behind @ can hold spaces. A hole there is
// refused like one in a name without them.
func TestArgumentsBetweenQuotes(t *testing.T) {
	home(t)
	for _, form := range []string{
		"Read @\"a b/$1\" for me.", "Read @\"notes on $ARGUMENTS\".", "Read @\"docs/ $ARGUMENTS[0]\".", "Read @\"x $2 y\" now.",
	} {
		_, err := Read(folder(t, map[string]string{"SKILL.md": good + form + "\n"}))
		if err == nil || !strings.Contains(err.Error(), "outside the project") {
			t.Errorf("%q is shared, and the arguments choose what it reads: %v", form, err)
		}
	}
	// Quotes alone, or a hole outside them, change nothing.
	for _, form := range []string{"Read @\"a b/guide.md\", then work on $1.", "See \"a $1 b\" and @docs/guide.md."} {
		if _, err := Read(folder(t, map[string]string{"SKILL.md": good + form + "\n"})); err != nil {
			t.Errorf("%q is refused: %v", form, err)
		}
	}
}
