package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// The stand-in for Antigravity only draws when a key is pressed. So where the
// third tile has to be full, soak plays that tool itself and writes line after
// line, as fast as the terminal takes them: a number of them, or without an end.

const writer = "SOAK_WRITES"

func writes() bool { return os.Getenv(writer) != "" && filepath.Base(os.Args[0]) == "agy" }

func writeOn() {
	out := bufio.NewWriter(os.Stdout)
	fmt.Fprint(out, "\x1b[34mAntigravity CLI\x1b[0m (writes without a pause)\r\n")
	last, err := strconv.Atoi(os.Getenv(writer))
	for i := 0; err != nil || i <= last; i++ {
		fmt.Fprintf(out, "\x1b[2m%8d\x1b[0m \x1b[3%dma colored part\x1b[0m and the rest of one line of output\r\n", i, i%8)
		if i%50 == 0 && out.Flush() != nil {
			return
		}
	}
	fmt.Fprint(out, "That was all.\r\n")
	_ = out.Flush()
	_, _ = io.Copy(io.Discard, os.Stdin) // until the tile is closed
}
