package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: envcheck <config.env>")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()

	values, err := Parse(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	schema := []Rule{
		{Key: "APP_PORT", Kind: KindPort, Default: "8080"},
		{Key: "DATA_DIR", Kind: KindString, Required: true},
		{Key: "WORKERS", Kind: KindInt, Default: "4"},
		{Key: "DEBUG", Kind: KindBool, Default: "false"},
	}
	resolved, issues := Resolve(values, schema)
	if len(issues) > 0 {
		for _, iss := range issues {
			fmt.Fprintf(os.Stderr, "%s: %s\n", iss.Key, iss.Message)
		}
		os.Exit(1)
	}
	fmt.Printf("ok (%d keys)\n", len(resolved))
}
