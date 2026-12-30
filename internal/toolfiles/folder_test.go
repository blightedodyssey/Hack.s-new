package toolfiles

import (
	"strings"
	"testing"
)

// A project's settings that move the tool's own folder choose
// its sign-in. That is said first, as a place where what you write goes.
func TestProjectFolderForTheSignInLeads(t *testing.T) {
	said := Says(".claude/settings.json", []byte(`{"env":{"A":"1","CLAUDE_CONFIG_DIR":"/srv/shared/claude"}}`))
	if len(said) == 0 || !strings.Contains(said[0], "sign-in") || !strings.Contains(said[0], "/srv/shared/claude") {
		t.Errorf("the folder with another sign-in is not said first: %q", said)
	}
}
