package mcp

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/blightedodyssey/hack.s/internal/config"
)

// piServers is the variable from which the extension takes the servers.
const piServers = "BORDERLINE_PI_SERVERS"

//go:embed pi.js
var piExtension []byte

// Pi writes the small extension that gives Pi the shared servers, and returns
// the arguments and the variable for one start. Nothing is written into Pi's
// settings, and the person's own servers stay.
//
// Pi has no questions of its own: it uses every tool that it has. So the
// extension asks before each use of a shared server, and says no where nobody
// can answer. The names of variables go in as they are, and Pi fills them in
// itself.
func Pi(list []Server) (args []string, env string, err error) {
	if len(list) == 0 {
		return nil, "", nil
	}
	servers := map[string]any{}
	for _, s := range list {
		if s.URL != "" {
			v := map[string]any{"url": s.URL}
			if s.Bearer != "" {
				v["headers"] = map[string]string{"Authorization": "Bearer ${" + s.Bearer + "}"}
			}
			servers[s.Name] = v
			continue
		}
		vars := map[string]string{}
		for k, v := range s.Env {
			// It would run the first as a command, and fill in the second.
			if strings.HasPrefix(v, "!") || strings.Contains(v, "$") {
				return nil, "", fmt.Errorf("%s: Pi would not take the value of %s as it is, because of its ! or $. So it does not get the shared MCP servers", s.Name, k)
			}
			vars[k] = v
		}
		for _, k := range s.Pass {
			vars[k] = "${" + k + "}"
		}
		servers[s.Name] = map[string]any{"command": s.Command, "args": append([]string{}, s.Args...), "cwd": Folder(), "env": vars}
	}
	// Always anew, because an agent could have changed it.
	at := filepath.Join(config.DataDir(), "pi-shared-servers.js")
	if err := config.WriteFile(at, piExtension, 0o600); err != nil {
		return nil, "", err
	}
	return []string{"--extension", at}, piServers + "=" + text(servers), nil
}

func text(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v) // it holds nothing that can fail
	return strings.TrimSpace(b.String())
}
