package places

import (
	"encoding/json"
	"errors"
	"fmt"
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

// Import paths whose calls work out a folder of the person or of the system, or
// read the person's account. The scan matches the import path of the package
// that a name stands for, so an import with another name is found too.
const (
	osPath       = "os"
	execPath     = "os/exec"
	windowsPath  = "golang.org/x/sys/windows"
	registryPath = "golang.org/x/sys/windows/registry"
)

// folderCalls are the calls, by import path, that only this package may make.
var folderCalls = map[string]map[string]bool{
	osPath:      {"UserHomeDir": true, "UserConfigDir": true, "UserCacheDir": true},
	windowsPath: {"KnownFolderPath": true, "SHGetKnownFolderPath": true},
}

// folderVariable says whether an environment variable gives a folder of the
// person or of the system, or the search path for programs.
func folderVariable(name string) bool {
	switch name {
	case "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "HOMEDRIVE", "HOMEPATH", "PROGRAMFILES", "PROGRAMDATA", "PATH":
		return true
	}
	return strings.HasPrefix(name, "XDG_")
}

// allowed lists, by file, what may stay outside this package, each with the
// reason. A registry file that reads the account must still ask AccountState
// first, and the scan checks that it does.
var allowed = map[string]struct {
	what, reason, requires string
}{
	"internal/terminals/service.go":                       {"os/exec.LookPath", "starts a system shell, which reads none of the person's state", ""},
	"internal/terminals/shells.go":                        {"os/exec.LookPath", "looks for the system's shells", ""},
	"cmd/dinah-desktop/terminal_shells.go":                {"os/exec.LookPath", "looks for the system's shells", ""},
	"cmd/dinah-desktop/document_register_windows.go":      {"registry", "writes the Classes entries that make a document application open a file; it reads no folder", ""},
	"cmd/dinah-desktop/document_register_windows_test.go": {"registry", "uses a key of its own", ""},
	"internal/agents/desktop_windows.go":                  {"registry", "reads the installed programs' names, after asking the guard", "places.AccountState("},
	"internal/programs/user_path_windows.go":              {"registry", "edits the person's PATH, after asking the guard", "places.AccountState("},
	"internal/agents/discover_windows.go":                 {"Environ(", "reads the account's search path, after asking the guard", "places.AccountState("},
	"internal/terminals/service_windows_test.go":          {"os/exec.LookPath", "looks for the system's shells", ""},
}

// systemTools are programs that the system or the toolchain provides. A lookup
// of one by its name reads none of the person's state, so it keeps exec.LookPath.
// A program of an agent, such as codex, claude or devin, goes through
// places.LookPath.
var systemTools = map[string]bool{
	"node": true, "node.exe": true, "go": true, "git": true,
	"cmd.exe": true, "powershell.exe": true, "pwsh": true, "bash": true, "sh": true,
}

// skipped says whether a folder is not scanned: what is not source, tools/,
// which is not shipped, and this package.
// A product that builds on this repository keeps the allowance for its own files in a file called places-allow.json in
// a folder of its own, so that this list holds only what the platform itself does. The file is a JSON array of
// {"file", "what", "reason", "requires"} objects, with the same meanings as the entries of allowed above, and
// "file" is a path from the repository root that lies inside the folder that holds the file. An entry for a file
// outside that folder, an entry with no reason, and a field the scan does not know are refused, so a product can
// allow only its own files and must say why.
type allowance struct{ what, reason, requires string }

func productAllowance(root string) (map[string]allowance, error) {
	out := map[string]allowance{}
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipped(root, file) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "places-allow.json" {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var entries []struct {
			File     string `json:"file"`
			What     string `json:"what"`
			Reason   string `json:"reason"`
			Requires string `json:"requires"`
		}
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&entries); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		folder, _ := filepath.Rel(root, filepath.Dir(file))
		folder = filepath.ToSlash(folder)
		for _, e := range entries {
			if e.File == "" || e.What == "" || e.Reason == "" {
				return fmt.Errorf("%s: an entry needs a file, what it does and a reason", file)
			}
			if filepath.ToSlash(filepath.Clean(e.File)) != e.File || folder != "." && !strings.HasPrefix(e.File, folder+"/") {
				return fmt.Errorf("%s: %s is not inside the folder that holds the list", file, e.File)
			}
			if _, dup := out[e.File]; dup {
				return errors.New(file + ": " + e.File + " is allowed twice")
			}
			out[e.File] = allowance{e.What, e.Reason, e.Requires}
		}
		return nil
	})
	return out, err
}

func skipped(root, path string) bool {
	switch filepath.Base(path) {
	case ".git", "vendor", "node_modules", ".dinah":
		return true
	}
	rel, _ := filepath.Rel(root, path)
	rel = filepath.ToSlash(rel)
	return rel == "tools" || rel == "internal/places"
}

// TestNoOneBesidesPlacesWorksOutAFolder lists every place in the repository's
// Go files, tests and platform files included, that asks the system for the
// person's folders, the search path or the account, or reads an environment
// variable that gives one. All of it goes through this package, so that a rule
// about where a program may read or write has one place to stand. tools/ is not
// shipped and is not scanned.
func TestNoOneBesidesPlacesWorksOutAFolder(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	extra, err := productAllowance(root)
	if err != nil {
		t.Fatal(err)
	}
	allowedFor := func(rel string) (allowance, bool) {
		if a, ok := allowed[rel]; ok {
			return allowance{a.what, a.reason, a.requires}, true
		}
		a, ok := extra[rel]
		return a, ok
	}
	var found []string
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipped(root, file) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		source, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, file)
		rel = filepath.ToSlash(rel)
		names := importNames(source)
		flag := func(pos token.Pos, what string) {
			if a, ok := allowedFor(rel); ok && strings.HasPrefix(what, a.what) {
				return
			}
			found = append(found, rel+":"+strconv.Itoa(fset.Position(pos).Line)+" "+what)
		}
		ast.Inspect(source, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				x, ok := n.X.(*ast.Ident)
				if !ok || x.Obj != nil {
					return true
				}
				imported := names[x.Name]
				switch {
				case folderCalls[imported][n.Sel.Name]:
					flag(n.Pos(), imported+"."+n.Sel.Name)
				case imported == registryPath:
					flag(n.Pos(), "registry."+n.Sel.Name)
				case imported == windowsPath && n.Sel.Name == "CreateEnvironmentBlock":
					flag(n.Pos(), imported+"."+n.Sel.Name)
				}
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if x, isName := sel.X.(*ast.Ident); isName && names[x.Name] == execPath && sel.Sel.Name == "LookPath" {
					if lit, ok := firstArgument(n).(*ast.BasicLit); !ok || lit.Kind != token.STRING || !systemTools[unquoted(lit.Value)] {
						flag(n.Pos(), "os/exec.LookPath")
					}
				}
				// Environ(false) on a process token reads the account's own environment.
				if x, isName := sel.X.(*ast.Ident); sel.Sel.Name == "Environ" && len(n.Args) == 1 && (!isName || names[x.Name] != osPath) {
					flag(n.Pos(), "Environ(...) on the account's token")
				}
				x, ok := sel.X.(*ast.Ident)
				if !ok || len(n.Args) != 1 || names[x.Name] != osPath || (sel.Sel.Name != "Getenv" && sel.Sel.Name != "LookupEnv") {
					return true
				}
				lit, ok := n.Args[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				if name, err := strconv.Unquote(lit.Value); err == nil && folderVariable(strings.ToUpper(name)) {
					flag(n.Pos(), "os."+sel.Sel.Name+"("+lit.Value+")")
				}
			}
			return true
		})
		if a, ok := allowedFor(rel); ok && a.requires != "" {
			if data, err := os.ReadFile(file); err != nil || !strings.Contains(string(data), a.requires) {
				found = append(found, rel+" must call "+a.requires+") before it reads the account")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(found)
	if len(found) > 0 {
		t.Fatalf("%d places work out a folder, the search path or the account besides internal/places; each should ask it:\n%s", len(found), strings.Join(found, "\n"))
	}
}

// importNames maps the name each import has in the file to its import path.
func importNames(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = path
	}
	return names
}

func firstArgument(call *ast.CallExpr) ast.Expr {
	if len(call.Args) == 0 {
		return nil
	}
	return call.Args[0]
}

func unquoted(literal string) string {
	s, err := strconv.Unquote(literal)
	if err != nil {
		return ""
	}
	return s
}

// A product keeps the allowance for its own files in a places-allow.json in a folder of its own, and the scan reads it.
func TestAProductAllowsItsOwnFilesInAListInItsOwnFolder(t *testing.T) {
	write := func(root, rel, body string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	write(root, "kit/places-allow.json", `[{"file":"kit/tools/shell.go","what":"os/exec.LookPath","reason":"looks for the system shell","requires":""}]`)
	got, err := productAllowance(root)
	if err != nil || len(got) != 1 || got["kit/tools/shell.go"].what != "os/exec.LookPath" || got["kit/tools/shell.go"].reason == "" {
		t.Fatalf("a list in a product folder was not read: %+v, %v", got, err)
	}
	refused := map[string]string{
		"a file outside the folder": `[{"file":"internal/agents/x.go","what":"registry","reason":"because"}]`,
		"an entry with no reason":   `[{"file":"kit/x.go","what":"registry","reason":""}]`,
		"a field the scan lacks":    `[{"file":"kit/x.go","what":"registry","reason":"because","other":1}]`,
		"a file allowed twice":      `[{"file":"kit/x.go","what":"registry","reason":"a"},{"file":"kit/x.go","what":"registry","reason":"b"}]`,
		"a path that climbs out":    `[{"file":"kit/../internal/x.go","what":"registry","reason":"because"}]`,
	}
	for name, body := range refused {
		dir := t.TempDir()
		write(dir, "kit/places-allow.json", body)
		if _, err := productAllowance(dir); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
