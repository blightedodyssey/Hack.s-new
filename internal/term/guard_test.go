package term

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The hard rule is that Border-line never types into a tool. These are all the
// places that can send something to one, with how often each does. Somebody
// looked at each: only what the person pressed, pasted or did with the mouse
// goes in, and the reports every terminal gives.
//
// When this test fails, look at the new place in the same way. Can anything
// but the person's own input get there? If not, change this list.
//
// This finds mistakes, not somebody who hides a call on purpose. The tests
// that compare what really arrives, here and in cmd/borderline, are the other
// half.
var reviewed = map[string]int{
	// The person's input, on its way through the window to the tile.
	"ui.App.key: term.Tile.Key":     2,
	"ui.App.paste: term.Tile.Paste": 1,
	"ui.App.mouse: term.Tile.Mouse": 3, // pressed, moved, let go
	"ui.App.mouse: term.Tile.Wheel": 1,
	// The orchestrator's window runs in a service. The terminal that shows it
	// sends what Bubble Tea made of the person's input, and the service makes
	// the same of it again. Nothing else gets in there: the socket takes only
	// this user, and nothing that an agent started (internal/service/peer.go).
	"service.show.Update: makes tea.Key":             1,
	"service.show.Update: makes tea.Mouse":           4,
	"service.host.listen: makes tea.KeyPressMsg":     1,
	"service.host.listen: makes tea.PasteMsg":        1,
	"service.host.listen: makes tea.MouseClickMsg":   1,
	"service.host.listen: makes tea.MouseReleaseMsg": 1,
	"service.host.listen: makes tea.MouseMotionMsg":  1,
	"service.host.listen: makes tea.MouseWheelMsg":   1,
	// What the window asks of the terminal about the mouse, which is no input.
	"service.frame.view: makes tea.MouseMode": 1,
	// Only to look up the name of a key.
	"ui.keyName: makes tea.Key":           1,
	"ui.keyName: changes tea.KeyPressMsg": 1,
	// Which tile has the focus, for tools that asked for it.
	"ui.App.runCLI: term.Tile.Focus":   1,
	"ui.App.setAll: term.Tile.Focus":   1,
	"ui.App.setFocus: term.Tile.Focus": 2,

	// From the tile to the emulated terminal, which encodes it.
	"term.Tile.Key: cvt.SendKey":                   1,
	"term.Tile.Key: changes tea.KeyPressMsg":       2,
	"term.Tile.Paste: cvt.Paste":                   1,
	"term.Tile.Mouse: cvt.SendMouse":               4,
	"term.Tile.Wheel: term.Tile.Mouse":             1,
	"term.Tile.Wheel: cvt.SendKey":                 1,
	"term.Tile.Focus: cvt.Focus":                   1,
	"term.Tile.Focus: cvt.Blur":                    1,
	"term.Tile.pumpInput: term.inputQueue.put":     1,
	"term.Tile.writeInput: the pseudo-terminal":    1,
	"term.Tile.writeInput: os.File.Write":          1,
	"term.Start: the pseudo-terminal":              1, // is stored
	"term.Tile.pumpOutput: the pseudo-terminal":    1, // is read
	"term.Tile.pumpOutput: cvt.Write":              1, // what the tool draws
	"term.Tile.Resize: the pseudo-terminal":        1, // gets a new size
	"term.Tile.Close: the pseudo-terminal":         1, // is closed
	"term.inputQueue.put: the bytes on their way":  3,
	"term.inputQueue.take: the bytes on their way": 3,
}

func TestOnlyThePersonTypes(t *testing.T) {
	found := map[string]int{}
	where := map[string]token.Position{}
	program(t, func(fset *token.FileSet, info *types.Info, d ast.Decl, in string) {
		note := func(n ast.Node, what string) {
			k := in + ": " + what
			found[k]++
			where[k] = fset.Position(n.Pos())
		}
		ast.Inspect(d, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				what := sends(info.Uses[n])
				if what != "" && (!strings.HasPrefix(what, "os.") || strings.HasPrefix(in, "term.")) {
					note(n, what)
				}
			case *ast.CompositeLit:
				if m := message(info.TypeOf(n)); m != "" {
					note(n, "makes "+m)
				}
			case *ast.CallExpr: // T(x) and new(T)
				if m := message(info.TypeOf(n)); m != "" && (info.Types[n.Fun].IsType() || info.Types[n.Fun].IsBuiltin()) {
					note(n, "makes "+m)
				}
			case *ast.ValueSpec:
				if m := message(info.TypeOf(n.Type)); m != "" {
					note(n, "makes "+m)
				}
			case *ast.AssignStmt:
				for _, l := range n.Lhs {
					if f, ok := l.(*ast.SelectorExpr); ok && message(info.TypeOf(f.X)) != "" {
						note(n, "changes "+message(info.TypeOf(f.X)))
					}
				}
			}
			return true
		})
	})
	all := maps.Clone(reviewed)
	maps.Copy(all, found)
	for _, k := range slices.Sorted(maps.Keys(all)) {
		if found[k] != reviewed[k] {
			t.Errorf("%s: %d times, but %d were reviewed (%s). See the comment above the list in this file.", k, found[k], reviewed[k], where[k])
		}
	}
}

// sends names a method or field through which a tool can be given input.
func sends(o types.Object) string {
	if o == nil || o.Pkg() == nil {
		return ""
	}
	pkg := path.Base(o.Pkg().Path())
	switch o := o.(type) {
	case *types.Func:
		recv := o.Signature().Recv()
		if recv == nil {
			return ""
		}
		switch name := typeName(recv.Type()) + "." + o.Name(); {
		case slices.Contains([]string{"term.Tile.Key", "term.Tile.Paste", "term.Tile.Mouse", "term.Tile.Wheel", "term.Tile.Focus", "term.inputQueue.put"}, name):
			return name
		case pkg == "cvt" && slices.Contains([]string{"SendKey", "SendKeys", "SendText", "SendMouse", "Paste", "Focus", "Blur", "InputPipe", "Write", "WriteString"}, o.Name()):
			return "cvt." + o.Name()
		case strings.HasPrefix(name, "os.File.Write"):
			return name
		}
	case *types.Var:
		switch {
		case pkg == "term" && o.IsField() && o.Name() == "pty":
			return "the pseudo-terminal"
		case pkg == "term" && o.IsField() && o.Name() == "buf":
			return "the bytes on their way"
		}
	}
	return ""
}

// message names a type that stands for something the person did, or returns
// "". Bubble Tea makes those. Nobody else may.
func message(t types.Type) string {
	name := typeName(t)
	for _, p := range []string{"tea.Key", "tea.Paste", "tea.Mouse"} {
		if strings.HasPrefix(name, p) {
			return name
		}
	}
	return ""
}

// typeName is a type as "package.Name", also for a pointer to it.
func typeName(t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return ""
	}
	return n.Obj().Pkg().Name() + "." + n.Obj().Name()
}

// program reads everything Border-line itself is made of, with its types. name
// is the function, or "package.var" for what stands outside of one.
func program(t *testing.T, each func(fset *token.FileSet, info *types.Info, d ast.Decl, name string)) {
	t.Helper()
	list := exec.Command("go", "list", "-buildvcs=false", "-deps", "-export", "-f",
		`{{.ImportPath}}|{{.Export}}|{{with .Module}}{{.Main}}{{end}}|{{.Dir}}|{{join .GoFiles ","}}`, "./cmd/borderline")
	list.Dir = filepath.Join("..", "..")
	list.Stderr = os.Stderr
	out, err := list.Output()
	if err != nil {
		t.Fatalf("the program could not be built: %v", err)
	}
	exports := map[string]string{} // the compiled form of each package
	var own [][]string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(l, "|")
		exports[f[0]] = f[1]
		if f[2] == "true" {
			own = append(own, f)
		}
	}
	if len(own) < 10 {
		t.Fatalf("only %d packages were checked", len(own))
	}
	fset := token.NewFileSet()
	imports := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	for _, f := range own {
		var files []*ast.File
		for _, name := range strings.Split(f[4], ",") {
			file, err := parser.ParseFile(fset, filepath.Join(f[3], name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
		pkg, err := (&types.Config{Importer: imports}).Check(f[0], fset, files, info)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			for _, d := range file.Decls {
				name := pkg.Name() + ".var"
				if fn, ok := d.(*ast.FuncDecl); ok {
					name = pkg.Name() + "." + fn.Name.Name
					if fn.Recv != nil {
						name = typeName(info.TypeOf(fn.Recv.List[0].Type)) + "." + fn.Name.Name
					}
				}
				each(fset, info, d, name)
			}
		}
	}
}
