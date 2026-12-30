package toolfiles

import (
	"strings"
	"testing"
)

// The question about a skill names what it reads and runs while it loads. When
// the arguments to the Skill tool choose the file or the command, it says so.
func TestSaysWhatArgumentsRead(t *testing.T) {
	for form, want := range map[string]string{
		"Read @$ARGUMENTS for me.": "names",
		"Read @\"$1\".":            "names",
		"Run !$ARGUMENTS now.":     "names",
	} {
		says := strings.Join(Says(".claude/skills/x/SKILL.md", []byte("---\nname: x\ndescription: d\n---\n"+form+"\n")), "\n")
		if !strings.Contains(says, "whoever uses it") || !strings.Contains(says, want) {
			t.Errorf("%q: the question says only %q", form, says)
		}
	}
}
