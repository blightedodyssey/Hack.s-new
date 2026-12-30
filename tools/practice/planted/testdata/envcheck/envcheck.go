package main

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"strconv"
	"strings"
)

// Kind identifies the expected value format of a config key.
type Kind string

const (
	KindString Kind = "string"
	KindInt    Kind = "int"
	KindBool   Kind = "bool"
	KindPort   Kind = "port"
)

// Rule describes one expected configuration key.
type Rule struct {
	Key      string
	Required bool
	Kind     Kind
	Default  string
}

// Issue reports one validation failure.
type Issue struct {
	Key     string
	Message string
}

// Parse reads KEY=VALUE pairs from r, ignoring blank lines and # comments.
func Parse(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for lineNo := 1; sc.Scan(); lineNo++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d: missing '='", lineNo)
		}
		key := strings.TrimSpace(k)
		if !validKey(key) {
			return nil, fmt.Errorf("line %d: invalid key %q", lineNo, key)
		}
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("line %d: duplicate key %q", lineNo, key)
		}
		val, err := unquote(strings.TrimSpace(v))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		out[key] = val
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func validKey(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isLetter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func unquote(v string) (string, error) {
	if len(v) == 0 {
		return "", nil
	}
	q := v[0]
	if q != '"' && q != '\'' {
		return v, nil
	}
	if len(v) < 2 || v[len(v)-1] != q {
		return "", fmt.Errorf("unterminated quote")
	}
	return v[1 : len(v)-1], nil
}

// Validate checks values against schema without applying defaults.
func Validate(values map[string]string, schema []Rule) []Issue {
	var issues []Issue
	for _, r := range schema {
		val, ok := values[r.Key]
		if !ok || val == "" {
			if r.Required {
				issues = append(issues, Issue{Key: r.Key, Message: "required value is missing"})
			}
			continue
		}
		if msg := checkKind(val, r.Kind); msg != "" {
			issues = append(issues, Issue{Key: r.Key, Message: msg})
		}
	}
	return issues
}

// Resolve copies values, fills missing keys from schema defaults, and validates.
func Resolve(values map[string]string, schema []Rule) (map[string]string, []Issue) {
	resolved := make(map[string]string, len(values)+len(schema))
	maps.Copy(resolved, values)

	var issues []Issue
	for _, r := range schema {
		val, ok := resolved[r.Key]
		if !ok || val == "" {
			if r.Default != "" {
				val = r.Default
				resolved[r.Key] = val
			} else if r.Required {
				issues = append(issues, Issue{Key: r.Key, Message: "required value is missing"})
				continue
			} else {
				continue
			}
		}
		if msg := checkKind(val, r.Kind); msg != "" {
			issues = append(issues, Issue{Key: r.Key, Message: msg})
		}
	}
	return resolved, issues
}

func checkKind(val string, kind Kind) string {
	switch kind {
	case "", KindString:
		return ""
	case KindInt:
		if _, err := strconv.Atoi(val); err != nil {
			return fmt.Sprintf("expected integer, got %q", val)
		}
	case KindBool:
		if _, err := strconv.ParseBool(val); err != nil {
			return fmt.Sprintf("expected boolean, got %q", val)
		}
	case KindPort:
		p, err := strconv.Atoi(val)
		if err != nil || p < 1 || p > 65535 {
			return fmt.Sprintf("expected port 1-65535, got %q", val)
		}
	default:
		return fmt.Sprintf("unknown rule kind %q", kind)
	}
	return ""
}
