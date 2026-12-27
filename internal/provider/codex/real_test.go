package codex

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/blightedodyssey/hack.s/internal/provider"
)

// TestRealPolicies asks the real Codex to open a conversation in each mode
// and checks what it says it will do. It needs no account. See
// internal/agents/real_test.go for HARNESS_REAL_TOOLS.
func TestRealPolicies(t *testing.T) {
	dir := os.Getenv("HARNESS_REAL_TOOLS")
	if dir == "" {
		t.Skip("set HARNESS_REAL_TOOLS to test against the real tools")
	}
	path := "codex"
	if dir != "PATH" {
		path = filepath.Join(dir, path)
	}
	for _, m := range []provider.Mode{provider.Ask, provider.Auto} {
		home := t.TempDir()
		cmd := exec.Command(path, "app-server")
		cmd.Dir, cmd.Env = home, append(os.Environ(), "HOME="+home, "CODEX_HOME="+home)
		in, _ := cmd.StdinPipe()
		out, _ := cmd.StdoutPipe()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		stop := time.AfterFunc(20*time.Second, func() { cmd.Process.Kill() })
		approval, reviewer := policy(m)
		params, _ := json.Marshal(map[string]any{"cwd": home, "approvalPolicy": approval, "approvalsReviewer": reviewer, "sandbox": sandbox})
		fmt.Fprintf(in, "%s\n%s\n%s\n",
			`{"id":1,"method":"initialize","params":{"clientInfo":{"name":"harness","title":"harness","version":"0"},"capabilities":{"experimentalApi":true}}}`,
			`{"method":"initialized"}`, `{"id":2,"method":"thread/start","params":`+string(params)+`}`)
		var got struct {
			ID     int             `json:"id"`
			Error  json.RawMessage `json:"error"`
			Result struct {
				Approval string `json:"approvalPolicy"`
				Reviewer string `json:"approvalsReviewer"`
				Sandbox  struct {
					Type string `json:"type"`
				} `json:"sandbox"`
			} `json:"result"`
		}
		sc := bufio.NewScanner(out)
		sc.Buffer(nil, 10<<20)
		for sc.Scan() && got.ID != 2 {
			got.ID = 0
			_ = json.Unmarshal(sc.Bytes(), &got)
		}
		stop.Stop()
		cmd.Process.Kill()
		cmd.Wait()
		if r := got.Result; r.Approval != approval || r.Reviewer != reviewer || r.Sandbox.Type != "workspaceWrite" {
			t.Errorf("%s: asked for %s and %s, got %+v %s", m, approval, reviewer, r, got.Error)
		}
	}
}
