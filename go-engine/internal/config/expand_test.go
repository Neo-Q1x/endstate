// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Expand gives what os.Expand gives, and asks for the same variables in the same order.
func TestExpandIsOsExpand(t *testing.T) {
	texts := []string{"", "$", "$$", "${", "${}", "$${", "${a", "${$}", "${${a}", "a$1b}", "${a}${b", "é${a}$é", "$a/${b_1}/c$"}
	const signs = "${}a1*%_"
	random := rand.New(rand.NewSource(1))
	for range 1_000_000 {
		text := make([]byte, random.Intn(12))
		for i := range text {
			text[i] = signs[random.Intn(len(signs))]
		}
		texts = append(texts, string(text))
	}
	for _, text := range texts {
		expand := func(with func(string, func(string) string) string) (expanded string, asked []string) {
			expanded = with(text, func(name string) string {
				asked = append(asked, name)
				return "<" + name + "$a>"
			})
			return expanded, asked
		}
		want, wantAsked := expand(os.Expand)
		if got, asked := expand(Expand); got != want || !slices.Equal(asked, wantAsked) {
			t.Fatalf("Expand(%q) = %q with %q, want %q with %q", text, got, asked, want, wantAsked)
		}
	}
}

// Every text is expanded by Expand. Only one text that is fixed in the engine is not.
func TestOnlyConfigExpandsVariables(t *testing.T) {
	const fixed = `commands/bootstrap_windows.go: os.ExpandEnv("${LOCALAPPDATA}\\Endstate\\bin")`
	files, found := 0, []string{}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name = strings.TrimPrefix(filepath.ToSlash(name), "internal/")
		if name == "config/expand_test.go" { // compares Expand with os.Expand
			return nil
		}
		files++
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		library := ""
		for _, imported := range file.Imports {
			if of, _ := strconv.Unquote(imported.Path.Value); of == "os" {
				if library = "os"; imported.Name != nil {
					library = imported.Name.Name
				}
			}
		}
		arguments := map[ast.Expr][]ast.Expr{}
		ast.Inspect(file, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				arguments[call.Fun] = call.Args
			}
			selected, ok := node.(*ast.SelectorExpr)
			if !ok || selected.Sel.Name != "Expand" && selected.Sel.Name != "ExpandEnv" {
				return true
			}
			if of, ok := selected.X.(*ast.Ident); !ok || library == "" || of.Name != library {
				return true
			}
			use := name + ": os." + selected.Sel.Name
			if given := arguments[selected]; len(given) == 1 {
				if text, ok := given[0].(*ast.BasicLit); ok {
					use += "(" + text.Value + ")"
				}
			}
			found = append(found, use)
			return true
		})
		return nil
	})
	if err != nil || files < 100 {
		t.Fatal(files, err)
	}
	if !slices.Equal(found, []string{fixed}) {
		t.Errorf("os.Expand and os.ExpandEnv are in\n%s\nwant only\n%s", strings.Join(found, "\n"), fixed)
	}
}
