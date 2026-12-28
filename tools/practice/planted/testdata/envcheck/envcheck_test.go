package main

import (
	"maps"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	src := strings.Join([]string{
		"# sample config",
		"",
		`APP_PORT=8080`,
		`DATA_DIR="/var/lib/bakery"`,
		`SITE_NAME='corner shop'`,
	}, "\n")
	got, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := map[string]string{
		"APP_PORT":  "8080",
		"DATA_DIR":  "/var/lib/bakery",
		"SITE_NAME": "corner shop",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("Parse = %v, want %v", got, want)
	}
}

func TestParseRejectsDuplicateAndBadLines(t *testing.T) {
	if _, err := Parse(strings.NewReader("A=1\nA=2\n")); err == nil {
		t.Fatal("expected error on duplicate key")
	}
	if _, err := Parse(strings.NewReader("NO_EQUALS\n")); err == nil {
		t.Fatal("expected error on missing '='")
	}
	if _, err := Parse(strings.NewReader("1BAD=ok\n")); err == nil {
		t.Fatal("expected error on invalid key")
	}
}

func TestValidateAndResolve(t *testing.T) {
	schema := []Rule{
		{Key: "APP_PORT", Kind: KindPort, Default: "8080"},
		{Key: "DATA_DIR", Kind: KindString, Required: true},
		{Key: "WORKERS", Kind: KindInt, Default: "4"},
		{Key: "DEBUG", Kind: KindBool, Default: "false"},
	}
	input := map[string]string{"DATA_DIR": "/srv/data"}
	resolved, issues := Resolve(input, schema)
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if resolved["APP_PORT"] != "8080" || resolved["WORKERS"] != "4" || resolved["DEBUG"] != "false" {
		t.Fatalf("resolved = %v", resolved)
	}
	if _, mutated := input["APP_PORT"]; mutated {
		t.Fatal("Resolve must not mutate caller map")
	}

	bad := Validate(map[string]string{"APP_PORT": "99999", "WORKERS": "two"}, schema)
	if len(bad) != 3 {
		t.Fatalf("got %d issues (%+v), want 3", len(bad), bad)
	}
}
