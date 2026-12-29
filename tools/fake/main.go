// Command fake stands in for the official tools in tests and demos, so
// Border-line can be worked on without any account. Call it under the name of
// the tool it should play: claude, codex, agy, opencode, pi or hermes, or
// mcp-server.
package main

import (
	"os"

	"github.com/blightedodyssey/hack.s/internal/fake"
)

func main() { os.Exit(fake.Main(os.Args)) }
