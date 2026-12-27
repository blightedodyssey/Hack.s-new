package term

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// The hard rule is that harness never types into a tool. This test reads the
// source: only the key handler may hand something to a tile, and it can only
// hand on messages that came from the person's terminal, because nothing
// outside the tests makes such messages.
func TestOnlyThePersonTypes(t *testing.T) {
	root := filepath.Join("..", "..")
	files, seen := 0, map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			switch rel {
			case "internal/e2e", "internal/fake", ".git":
				return filepath.SkipDir // test tools, not part of the program
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files++
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if name := sel(n.Type); strings.HasPrefix(name, "tea.Key") || strings.HasPrefix(name, "tea.Paste") || strings.HasPrefix(name, "tea.Mouse") {
					t.Errorf("%s makes a %s, as if the person had typed it", fset.Position(n.Pos()), name)
				}
			case *ast.CallExpr:
				name := sel(n.Fun)
				switch last := name[strings.LastIndex(name, ".")+1:]; last {
				case "SendText", "SendKeys", "InputPipe":
					t.Errorf("%s calls %s, which types into a tool", fset.Position(n.Pos()), name)
				case "SendKey", "SendMouse":
					if rel != "internal/term/term.go" {
						t.Errorf("%s calls %s", fset.Position(n.Pos()), name)
					}
				case "KeyPressMsg", "PasteMsg":
					t.Errorf("%s converts something to %s", fset.Position(n.Pos()), name)
				case "Key", "Paste", "Wheel":
					if strings.HasSuffix(name, "tile."+last) {
						seen[rel+" "+last]++
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 20 {
		t.Fatalf("only %d files were checked", files)
	}
	want := map[string]int{"internal/ui/keys.go Key": 2, "internal/ui/keys.go Paste": 1, "internal/ui/mouse.go Wheel": 1}
	for k, n := range seen {
		if want[k] != n {
			t.Errorf("%s is called %d times, and %d were reviewed. Check that only the person's own input can get there, then update this test.", k, n, want[k])
		}
	}
}

func sel(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.SelectorExpr:
		return sel(e.X) + "." + e.Sel.Name
	case *ast.Ident:
		return e.Name
	}
	return "?."
}
