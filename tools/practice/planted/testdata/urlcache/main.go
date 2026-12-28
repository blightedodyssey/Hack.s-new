package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: urlcache <seed.txt> <url>...")
		os.Exit(2)
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()

	cache := New(5 * time.Minute)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		cache.Set(strings.TrimSpace(k), []byte(strings.TrimSpace(v)))
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, key := range os.Args[2:] {
		if body, ok := cache.Get(key); ok {
			fmt.Printf("HIT  %s -> %s\n", key, string(body))
		} else {
			fmt.Printf("MISS %s\n", key)
		}
	}
	st := cache.Stats()
	fmt.Printf("stats: hits=%d misses=%d sets=%d evictions=%d\n", st.Hits, st.Misses, st.Sets, st.Evictions)
}
