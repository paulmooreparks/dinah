package places

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// folderCalls are the calls that work out a folder of the person or of the
// system. Only this package may make them.
var folderCalls = map[string]map[string]bool{
	"os":      {"UserHomeDir": true, "UserConfigDir": true, "UserCacheDir": true},
	"windows": {"KnownFolderPath": true, "SHGetKnownFolderPath": true},
}

// folderVariables are the environment variables that give a folder of the
// person or of the system.
func folderVariable(name string) bool {
	switch name {
	case "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "HOMEDRIVE", "HOMEPATH", "PROGRAMFILES", "PROGRAMDATA":
		return true
	}
	return strings.HasPrefix(name, "XDG_")
}

// TestNoOneBesidesPlacesWorksOutAFolder lists every place in the repository's
// Go files, tests and platform files included, that asks the system for the
// person's folders or reads an environment variable that gives one. All of it
// goes through this package, so that a rule about where a program may read or
// write has one place to stand.
func TestNoOneBesidesPlacesWorksOutAFolder(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	places := filepath.Join(root, "internal", "places")
	var found []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "node_modules", ".dinah":
				return filepath.SkipDir
			}
			if path == places {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Obj != nil {
				return true
			}
			if folderCalls[pkg.Name][sel.Sel.Name] {
				found = append(found, rel+":"+strconv.Itoa(fset.Position(sel.Pos()).Line)+" "+pkg.Name+"."+sel.Sel.Name)
			}
			return true
		})
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "os" || (sel.Sel.Name != "Getenv" && sel.Sel.Name != "LookupEnv") {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if name, err := strconv.Unquote(lit.Value); err == nil && folderVariable(strings.ToUpper(name)) {
				found = append(found, rel+":"+strconv.Itoa(fset.Position(call.Pos()).Line)+" os."+sel.Sel.Name+"("+lit.Value+")")
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(found)
	if len(found) > 0 {
		t.Fatalf("%d places work out a folder besides internal/places; each should ask it:\n%s", len(found), strings.Join(found, "\n"))
	}
	if _, err := os.Stat(places); err != nil {
		t.Fatal(err)
	}
}
