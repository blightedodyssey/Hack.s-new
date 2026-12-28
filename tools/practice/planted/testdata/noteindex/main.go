package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: noteindex <dir> [tag]")
		os.Exit(2)
	}
	idx, err := Build(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	notes := idx.Notes
	if len(os.Args) == 3 {
		notes = idx.ByTag(os.Args[2])
	}
	for _, n := range notes {
		fmt.Printf("%s\t%s\t(%d words)\t%s\n", n.Path, n.Title, n.Words, strings.Join(n.Tags, ","))
	}
}
