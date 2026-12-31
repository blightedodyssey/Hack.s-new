// Package messages checks that the handbook explains every message, and
// nothing that the program doesn't say any more.
package messages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/blightedodyssey/hack.s/internal/brand"
)

const root = "../.."

// A text is one string in the code, with … for what changes.
type text struct{ place, words string }

// foreign are messages of the system that the handbook explains too.
var foreign = []string{"no space left on device", "no such file or directory", "read-only file system", "executable file not found in $PATH"}

// Every text with a space in it is in bold in docs/handbook/messages-*.md, or
// in not.txt, because nobody reads it on a screen.
func TestEveryMessageIsExplained(t *testing.T) {
	bold, not := explained(t), notMessages(t)
	all := strings.Join(bold, "\n")
	var parts []string
	used := map[string]bool{}
	for _, x := range texts(t) {
		parts = append(parts, pieces(x.words)...)
		if slices.Contains(not, x.words) {
			used[x.words] = true
			continue
		}
		for _, p := range pieces(x.words) {
			if !strings.Contains(all, p) {
				t.Errorf("%s: %q is not explained.\nPut it in docs/handbook/messages-*.md in bold, with what it means and what to do. If nobody reads it on a screen, add this line to tools/messages/not.txt:\n%s", x.place, p, x.words)
				break
			}
		}
	}
	for _, x := range not {
		if !used[x] {
			t.Errorf("tools/messages/not.txt: %q is not in the code any more. Take it out", x)
		}
	}
	// The code joins its texts from parts, so a message is still said when
	// parts of the code cover it. A few words may be a name or a number.
	slices.SortFunc(parts, func(a, b string) int { return len(b) - len(a) })
	name := strings.NewReplacer(brand.Title, "…", brand.Name, "…")
	for _, b := range bold {
		if slices.Contains(foreign, b) {
			continue
		}
		left := b
		for _, p := range parts {
			left = strings.ReplaceAll(left, p, "…")
		}
		for p := range strings.SplitSeq(name.Replace(left), "…") {
			if len(word.FindAllString(p, -1)) > 3 {
				t.Errorf("the handbook explains %q, but %q is not in the code any more", b, p)
			}
		}
	}
}

var (
	form   = regexp.MustCompile("(?m)^\\*\\*(`+)(.*?)`+\\*\\*\\\\?$")
	hole   = regexp.MustCompile(`%(\[\d+\])?[-+0-9]*[a-z]|Ctrl\+\] \S`)
	spaces = regexp.MustCompile(`\s+`)
	word   = regexp.MustCompile(`\pL{2,}`)
)

func plain(s string) string {
	s = hole.ReplaceAllString(strings.ReplaceAll(s, "%%", "\x00"), "…")
	s = strings.NewReplacer("\x00", "%", "*", "", "`", "").Replace(s)
	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}

// pieces are the parts of a text between what changes. Words that stand alone
// are left out.
func pieces(s string) (all []string) {
	for p := range strings.SplitSeq(s, "…") {
		if p = strings.TrimSpace(p); strings.Contains(p, " ") && word.MatchString(p) {
			all = append(all, p)
		}
	}
	return all
}

func explained(t *testing.T) (all []string) {
	files, _ := filepath.Glob(root + "/docs/handbook/messages-*.md")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range form.FindAllSubmatch(b, -1) {
			all = append(all, plain(string(m[2])))
		}
	}
	if len(all) < 100 {
		t.Fatalf("only %d messages found in the handbook", len(all))
	}
	return all
}

func notMessages(t *testing.T) (all []string) {
	b, err := os.ReadFile("not.txt")
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.Lines(string(b)) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "# ") {
			all = append(all, l)
		}
	}
	return all
}

func texts(t *testing.T) (all []text) {
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			switch rel {
			case ".git", "docs", "tools", "internal/fake", "internal/e2e", "internal/provider/contracttest":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		var look func(ast.Node) bool
		look = func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.ValueSpec:
				if n.Names[0].Name == "usage" { // what the program's help says
					return false
				}
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "MustCompile" {
					return false
				}
			case *ast.Field: // it can have a tag
				return false
			case ast.Expr:
				if !hasText(n) {
					return true
				}
				if s := plain(joined(n)); word.MatchString(s) {
					all = append(all, text{rel + ":" + strconv.Itoa(set.Position(n.Pos()).Line), s})
				}
				// What a call between the texts gets are texts of their own.
				ast.Inspect(n, func(n ast.Node) bool {
					if c, ok := n.(*ast.CallExpr); ok {
						ast.Inspect(c, look)
						return false
					}
					return true
				})
				return false
			}
			return true
		}
		ast.Inspect(f, look)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return append(all, packTexts(t)...)
}

// packTexts are what the mode packs say on the screen: all their texts but
// names, keys, colors and drawings.
func packTexts(t *testing.T) (all []text) {
	files, _ := filepath.Glob(root + "/internal/modes/packs/*.toml")
	for _, f := range files {
		var pack map[string]any
		if _, err := toml.DecodeFile(f, &pack); err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, f)
		var walk func(at string, v any)
		walk = func(at string, v any) {
			switch v := v.(type) {
			case string:
				if s := plain(v); word.MatchString(s) {
					all = append(all, text{rel + ":" + at, s})
				}
			case []any:
				for _, x := range v {
					walk(at, x)
				}
			case map[string]any:
				for k, x := range v {
					walk(at+"."+k, x)
				}
			}
		}
		for k, v := range pack {
			if k != "name" && k != "key" && k != "colors" && k != "creatures" {
				walk(k, v)
			}
		}
	}
	return all
}

// hasText says whether e is a string, or a sum with one in it.
func hasText(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		return e.Kind == token.STRING
	case *ast.BinaryExpr:
		return e.Op == token.ADD && (hasText(e.X) || hasText(e.Y))
	case *ast.ParenExpr:
		return hasText(e.X)
	}
	return false
}

func joined(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(e.Value); err == nil {
			return s
		}
	case *ast.BinaryExpr:
		return joined(e.X) + joined(e.Y)
	case *ast.ParenExpr:
		return joined(e.X)
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && x.Name == "brand" {
			switch e.Sel.Name {
			case "Name":
				return brand.Name
			case "Title":
				return brand.Title
			}
		}
	}
	return "%s"
}
