// Command check-driver-port-names enforces platform-neutral names on the
// driver port. It parses the non-test Go files of one package directory and
// fails when an exported interface method name, or a field name of the
// Capabilities struct, contains a platform word. The downstream agent must
// never learn which platform it drives, so a port name that names a platform
// is a leak even when the behavior behind it is neutral.
//
// Usage: go run check-driver-port-names.go <driver-package-dir>
//
// The match is a case-sensitive substring test, so a word such as Ios also
// rejects an identifier that merely contains it. Only names are checked,
// never doc comments, types, or tags. A package that holds no Driver
// interface or no Capabilities struct fails, because a gate that scans
// nothing proves nothing.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
)

var platformWords = []string{
	"iOS", "IOS", "Ios", "Android", "Xcui", "XCUI", "XCTest", "Adb",
	"Simulator", "Emulator", "UIKit", "Accessibility", "Flutter",
}

func platformWord(name string) string {
	for _, w := range platformWords {
		if strings.Contains(name, w) {
			return w
		}
	}
	return ""
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: check-driver-port-names <driver-package-dir>")
		os.Exit(2)
	}
	dir := os.Args[1]
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "driver port names gate FAILED:", err)
		os.Exit(1)
	}

	var violations []string
	report := func(pos token.Pos, kind, name, word string) {
		p := fset.Position(pos)
		violations = append(violations, fmt.Sprintf("%s:%d: %s %s names the platform word %s", p.Filename, p.Line, kind, name, word))
	}

	sawDriver, sawCapabilities := false, false
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.TYPE {
					continue
				}
				for _, spec := range gen.Specs {
					ts := spec.(*ast.TypeSpec)
					switch t := ts.Type.(type) {
					case *ast.InterfaceType:
						if ts.Name.Name == "Driver" {
							sawDriver = true
						}
						for _, m := range t.Methods.List {
							for _, n := range m.Names {
								if !n.IsExported() {
									continue
								}
								if w := platformWord(n.Name); w != "" {
									report(n.Pos(), "method "+ts.Name.Name+".", n.Name, w)
								}
							}
						}
					case *ast.StructType:
						if ts.Name.Name != "Capabilities" {
							continue
						}
						sawCapabilities = true
						for _, f := range t.Fields.List {
							for _, n := range f.Names {
								if w := platformWord(n.Name); w != "" {
									report(n.Pos(), "field Capabilities.", n.Name, w)
								}
							}
						}
					}
				}
			}
		}
	}

	if !sawDriver || !sawCapabilities {
		fmt.Fprintf(os.Stderr, "driver port names gate FAILED: %s holds no Driver interface or no Capabilities struct\n", dir)
		os.Exit(1)
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, v)
		}
		fmt.Fprintln(os.Stderr, "driver port names gate FAILED: rename the port member to a platform-neutral name.")
		os.Exit(1)
	}
	fmt.Println("driver port names gate passed")
}
