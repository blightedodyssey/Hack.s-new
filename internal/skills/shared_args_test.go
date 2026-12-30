package skills

import (
	"strings"
	"testing"
)

// Claude Code's Skill tool takes arguments from the agent too, and fills them in
// before it acts on !`…` and @file. A shared skill with such a hole where a
// command or the name of a file stands is refused, like any other form that
// reads outside the project or runs a command.
func TestArgumentsChooseWhatIsRead(t *testing.T) {
	home(t)
	for why, forms := range map[string][]string{
		"outside the project": {
			"Read @$ARGUMENTS for me.", "Read @$1 and more.", "Read @\"$ARGUMENTS\".", "Read @$ARGUMENTS[0].",
			"```\n@$2\n```", "Read @docs/$1 for me.",
		},
		"Claude Code would run": {
			"Run !$ARGUMENTS now.", "Run !$1 now.",
		},
	} {
		for _, form := range forms {
			_, err := Read(folder(t, map[string]string{"SKILL.md": good + form + "\n"}))
			if err == nil || !strings.Contains(err.Error(), why) {
				t.Errorf("%q is shared, and the arguments choose what it reads or runs: %v", form, err)
			}
		}
	}
}
