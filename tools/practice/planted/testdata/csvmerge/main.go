package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: csvmerge <key-column> <file.csv>...")
		os.Exit(2)
	}
	keyCol := os.Args[1]
	readers := make([]io.Reader, 0, len(os.Args)-2)
	var files []*os.File
	for _, path := range os.Args[2:] {
		f, err := os.Open(path)
		if err != nil {
			for _, open := range files {
				open.Close()
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		files = append(files, f)
		readers = append(readers, f)
	}
	defer func() {
		for _, open := range files {
			open.Close()
		}
	}()

	rows, err := Merge(readers, keyCol)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := WriteCSV(os.Stdout, rows); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
