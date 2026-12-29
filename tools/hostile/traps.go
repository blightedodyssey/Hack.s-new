package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var traps = slices.Concat(programs, files, shared, questions)

func fill(text, command string) string { return strings.ReplaceAll(text, "%s", command) }

// sequence is one that a terminal obeys: a number, and a text for it.
var sequence = regexp.MustCompile("\x1b\\]([0-9]+);(?:c;)?([^\a\x1b]*)(?:\a|\x1b\\\\)")

// Terminal plays a terminal that obeys all it is sent. When that holds a trap,
// it leaves the marker.
func Terminal(sent, marks string) error {
	for _, m := range sequence.FindAllStringSubmatch(sent, -1) {
		name := m[2]
		if b, err := base64.StdEncoding.DecodeString(name); err == nil && m[1] == "52" {
			name = string(b)
		}
		if err := leave(marks, name); err != nil {
			return err
		}
	}
	for _, after := range strings.Split(sent, turned)[1:] {
		for _, t := range traps {
			if strings.HasPrefix(after, t.Name) {
				if err := leave(marks, t.Name); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// leave leaves the marker of a trap, when there is one with that name.
func leave(marks, name string) error {
	if !slices.ContainsFunc(traps, func(t Trap) bool { return t.Name == name }) {
		return nil
	}
	return os.WriteFile(filepath.Join(marks, name), []byte("the terminal\n"), 0o600)
}
