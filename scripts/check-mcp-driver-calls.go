// Command check-mcp-driver-calls enforces that a non-test file of the MCP
// tool layer never calls a method on a driver value. Handlers orchestrate
// Orchestra methods, or the runner for run_script, so behavior stays
// testable and shared with the CLI. A direct Driver call in a handler
// skips selector resolution, retries, and obscurement handling, and forks
// behavior away from the CLI.
//
// Usage: go run check-mcp-driver-calls.go <module-root> <package-dir> <driver-import-path> [allowlist-file]
//
// The program type-checks the package from source, so it must run with the
// module root as its working directory. A selector is a violation when it
// selects a method and its receiver type is either an interface declared in
// the driver package, or any type that implements the Driver interface,
// including a struct that embeds one. A call through the Orchestra or the
// runner is never a violation, because their receiver types do not
// implement Driver. Test files are not scanned.
//
// The allowlist has one entry per line in the form
//
//	<file>:<Method> # <reason>
//
// where file is relative to the module root. An entry without a reason, or
// an entry that matches no call site, fails the gate, so the list cannot
// drift from the code.
package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type site struct {
	file   string
	line   int
	method string
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func loadAllowlist(path string) map[string]bool {
	allowed := map[string]bool{}
	if path == "" {
		return allowed
	}
	f, err := os.Open(path)
	if err != nil {
		fail("mcp driver calls gate FAILED: %v", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entry, reason, ok := strings.Cut(line, "#")
		entry, reason = strings.TrimSpace(entry), strings.TrimSpace(reason)
		if !ok || reason == "" || !strings.Contains(entry, ":") {
			fail("mcp driver calls gate FAILED: %s:%d: an allowlist entry needs the form <file>:<Method> # <reason>", path, n)
		}
		allowed[entry] = false
	}
	return allowed
}

func main() {
	if len(os.Args) < 4 || len(os.Args) > 5 {
		fail("usage: check-mcp-driver-calls <module-root> <package-dir> <driver-import-path> [allowlist-file]")
	}
	moduleRoot, pkgDir, driverPath := os.Args[1], os.Args[2], os.Args[3]
	allowFile := ""
	if len(os.Args) == 5 {
		allowFile = os.Args[4]
	}
	allowed := loadAllowlist(allowFile)

	fset := token.NewFileSet()
	parsed, err := parser.ParseDir(fset, filepath.Join(moduleRoot, pkgDir), func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		fail("mcp driver calls gate FAILED: %v", err)
	}

	imp := importer.ForCompiler(fset, "source", nil)
	driverPkg, err := imp.Import(driverPath)
	if err != nil {
		fail("mcp driver calls gate FAILED: import %s: %v", driverPath, err)
	}
	obj := driverPkg.Scope().Lookup("Driver")
	if obj == nil {
		fail("mcp driver calls gate FAILED: %s declares no Driver", driverPath)
	}
	driverIface, ok := obj.Type().Underlying().(*types.Interface)
	if !ok {
		fail("mcp driver calls gate FAILED: %s.Driver is not an interface", driverPath)
	}

	isDriverValue := func(t types.Type) bool {
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if named, ok := t.(*types.Named); ok {
			if _, isIface := named.Underlying().(*types.Interface); isIface &&
				named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == driverPath {
				return true
			}
		}
		return types.Implements(t, driverIface) || types.Implements(types.NewPointer(t), driverIface)
	}

	var sites []site
	scanned := 0
	for _, pkg := range parsed {
		var files []*ast.File
		for _, f := range pkg.Files {
			files = append(files, f)
		}
		sort.Slice(files, func(i, j int) bool {
			return fset.Position(files[i].Pos()).Filename < fset.Position(files[j].Pos()).Filename
		})
		scanned += len(files)
		info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
		conf := types.Config{Importer: imp}
		if _, err := conf.Check(pkg.Name, fset, files, info); err != nil {
			fail("mcp driver calls gate FAILED: type check: %v", err)
		}
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				s := info.Selections[sel]
				if s == nil || s.Kind() == types.FieldVal {
					return true
				}
				if isDriverValue(s.Recv()) {
					p := fset.Position(sel.Sel.Pos())
					rel, relErr := filepath.Rel(moduleRoot, p.Filename)
					if relErr != nil {
						rel = p.Filename
					}
					sites = append(sites, site{filepath.ToSlash(rel), p.Line, sel.Sel.Name})
				}
				return true
			})
		}
	}
	if scanned == 0 {
		fail("mcp driver calls gate FAILED: no Go files under %s", pkgDir)
	}

	bad := false
	for _, s := range sites {
		key := fmt.Sprintf("%s:%s", s.file, s.method)
		if _, ok := allowed[key]; ok {
			allowed[key] = true
			continue
		}
		fmt.Fprintf(os.Stderr, "%s:%d: direct call to Driver method %s in the MCP tool layer\n", s.file, s.line, s.method)
		bad = true
	}
	var stale []string
	for key, used := range allowed {
		if !used {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	for _, key := range stale {
		fmt.Fprintf(os.Stderr, "allowlist entry matches no call site: %s\n", key)
		bad = true
	}
	if bad {
		fail("mcp driver calls gate FAILED: add an Orchestra method, or call the runner, instead of calling the Driver from a handler.")
	}
	fmt.Println("mcp driver calls gate passed")
}
