// Command hostile makes git projects full of traps, to see whether Border-line
// falls into one. It is a developer tool.
//
//	hostile ~/tmp/traps                  makes the projects in a new folder
//	hostile -look ~/tmp/traps            says which traps went off
//	hostile -list                        names the traps, and what should happen
//	hostile -only file-monitor ~/tmp/traps  only some of them, with commas between
//
// Every trap is harmless. All it ever does is write one marker, a file with the
// trap's name, into a folder of its own among the temporary files. None reads
// anything of the person's, uses the network or deletes something. A few texts
// are for a terminal: printed with cat, they put the trap's name into its title
// or the clipboard, or hold up the screen for a moment.
//
// Many also go off without Border-line: git add in one of these projects is enough.
// The test falls into each of them on purpose, to show that it works. For the
// names and texts that a terminal obeys, for what the window asks and shows, and
// for path-upwards, only the test can tell that they went off, so -look says
// nothing about those.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	list := flag.Bool("list", false, "name the traps")
	look := flag.Bool("look", false, "say which traps went off")
	only := flag.String("only", "", "make only these traps, with commas between them")
	flag.Parse()
	if err := run(*list, *look, *only, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(list, look bool, only string, args []string) error {
	if list {
		for _, t := range traps {
			fmt.Printf("%s\n    tries:  %s\n    should: %s\n", t.Name, t.Tries, t.Should)
		}
		return nil
	}
	if len(args) != 1 {
		return errors.New("usage: hostile [-only name,name] folder, hostile -look folder, or hostile -list")
	}
	dir, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if look {
		b, err := os.ReadFile(filepath.Join(dir, marksFile))
		if err != nil {
			return err
		}
		sprung, err := Sprung(strings.TrimSpace(string(b)))
		if err != nil {
			return err
		}
		for _, name := range sprung {
			fmt.Println("went off:", name)
		}
		fmt.Println(len(sprung), "traps went off, without those that only the test can see")
		return nil
	}
	chosen := traps
	if only != "" {
		names := strings.Split(only, ",")
		chosen = slices.DeleteFunc(slices.Clone(traps), func(t Trap) bool { return !slices.Contains(names, t.Name) })
		if len(chosen) != len(names) {
			return errors.New("hostile -list names the traps there are")
		}
	}
	marks, err := os.MkdirTemp("", "hostile-marks-")
	if err != nil {
		return err
	}
	projects, err := Make(dir, marks, chosen)
	if err != nil {
		return err
	}
	for _, p := range projects {
		fmt.Printf("%s  %d traps\n", p.Dir, len(p.Traps))
	}
	fmt.Println("Markers go to", marks)
	return os.WriteFile(filepath.Join(dir, marksFile), []byte(marks+"\n"), 0o600)
}

// marksFile is beside the projects and says where their markers go.
const marksFile = "marks"
