package systems

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sharedRecords are the types whose values one store hands to every reader
// (round 1299): refdata's GetItem and GetSkill answer the loaded table's own
// record, equipment's Get the kept worn set. A write through one would change
// what everybody else reads.
var sharedRecords = map[string]bool{
	"refdata.Item": true, "refdata.Skill": true, "equipment.Equipped": true,
}

// sharedWriters are the files that may: they make the records.
var sharedWriters = map[string]bool{
	"internal/refdata/stack.go":       true, // withStackSize, on a copy
	"internal/equipment/equipment.go": true, // Equipped.SetInstance
	"internal/equipment/memstore.go":  true, // its own rows
	"internal/equipment/sqlstore.go":  true, // rows being read, and Amend's clone
}

type listedPkg struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
	Module                  *struct{ Main bool }
}

// TestSharedRecordsAreNotWritten looks, with the compiler's own types, for
// code outside the tests that writes into a record it was only given to read.
func TestSharedRecordsAreNotWritten(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles,Module", "./...")
	cmd.Dir, cmd.Stderr = root, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	exports, ours := map[string]string{}, []listedPkg{}
	for dec := json.NewDecoder(strings.NewReader(string(out))); ; {
		var p listedPkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[p.ImportPath] = p.Export
		if p.Module != nil && p.Module.Main {
			ours = append(ours, p)
		}
	}
	if len(ours) < 100 {
		t.Fatalf("only %d packages listed", len(ours))
	}
	open := func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) }
	found := 0
	for _, p := range ours {
		fset := token.NewFileSet()
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
		conf := types.Config{Importer: importer.ForCompiler(fset, "gc", open)}
		if _, err := conf.Check(p.ImportPath, fset, files, info); err != nil {
			t.Fatalf("%s: %v", p.ImportPath, err)
		}
		for _, w := range recordWrites(files, info) {
			at := fset.Position(w)
			file, _ := filepath.Rel(root, at.Filename)
			if found++; !sharedWriters[filepath.ToSlash(file)] {
				t.Errorf("%s:%d writes into a record every reader shares: change a copy (cp := *it, slices.Clone)", file, at.Line)
			}
		}
	}
	if found == 0 {
		t.Error("not even the stores' own writes were found: the test sees nothing")
	}
}

// recordWrites is where files write into a shared record: through a pointer to
// one, into an element of a list of them, or into a list one holds.
func recordWrites(files []*ast.File, info *types.Info) (at []token.Pos) {
	record := func(t types.Type) bool {
		n, ok := types.Unalias(t).(*types.Named)
		return ok && n.Obj().Pkg() != nil && sharedRecords[n.Obj().Pkg().Name()+"."+n.Obj().Name()]
	}
	pointer := func(e ast.Expr) bool {
		tv := info.Types[e]
		if tv.Type == nil {
			return false
		}
		p, ok := tv.Type.Underlying().(*types.Pointer)
		return ok && record(p.Elem())
	}
	list := func(e ast.Expr) bool {
		tv := info.Types[e]
		if tv.Type == nil {
			return false
		}
		s, ok := tv.Type.Underlying().(*types.Slice)
		return ok && record(s.Elem())
	}
	// held is a list or map in a field of a record, a copied one included.
	held := func(e ast.Expr) bool {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		if !ok || info.Types[sel.X].Type == nil || info.Types[e].Type == nil {
			return false
		}
		switch info.Types[e].Type.Underlying().(type) {
		case *types.Slice, *types.Map:
			return record(info.Types[sel.X].Type) || pointer(sel.X)
		}
		return false
	}
	var into func(e ast.Expr) bool
	into = func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.ParenExpr:
			return into(x.X)
		case *ast.StarExpr:
			return pointer(x.X)
		case *ast.SelectorExpr:
			return pointer(x.X) || into(x.X)
		case *ast.IndexExpr:
			return list(x.X) || held(x.X) || into(x.X)
		case *ast.SliceExpr:
			return list(x.X) || held(x.X) || into(x.X)
		}
		return false
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					if into(l) {
						at = append(at, l.Pos())
					}
				}
			case *ast.IncDecStmt:
				if into(x.X) {
					at = append(at, x.Pos())
				}
			case *ast.CallExpr:
				if len(x.Args) == 0 || !(list(x.Args[0]) || held(x.Args[0])) {
					break
				}
				switch name := types.ExprString(x.Fun); {
				case name == "copy", name == "clear", name == "delete", strings.HasPrefix(name, "sort."),
					strings.HasPrefix(name, "slices.Sort"), name == "slices.Reverse", name == "slices.Delete",
					name == "slices.DeleteFunc", name == "slices.Compact", name == "slices.Insert", name == "slices.Replace":
					at = append(at, x.Pos())
				}
			}
			return true
		})
	}
	return at
}
