// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package commands

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The contract names the code of each warning that the engine makes. A code that a variable
// holds is seen only for the settings of Home Manager.
func TestTheContractNamesEachWarningCode(t *testing.T) {
	contract, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "contracts", "cli-json-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, folder := range []string{".", filepath.Join("..", "discovery"), filepath.Join("..", "hmregistry")} {
		names, err := filepath.Glob(filepath.Join(folder, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		constants, settings, codes := map[string]string{}, map[string]bool{}, []ast.Expr{}
		for _, name := range names {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.ValueSpec:
					for i, value := range node.Values {
						if literal, ok := value.(*ast.BasicLit); ok && literal.Kind == token.STRING {
							constants[node.Names[i].Name], _ = strconv.Unquote(literal.Value)
						}
					}
				case *ast.BasicLit:
					if text, _ := strconv.Unquote(node.Value); folder != "." && strings.HasPrefix(text, "settings_") {
						settings[text] = true
					}
				case *ast.CompositeLit:
					codes = append(codes, codesIn(node)...)
				}
				return true
			})
		}
		// A table, a variable or an answer holds the codes about the settings of Home Manager.
		for text := range settings {
			codes = append(codes, &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(text)})
		}
		for _, code := range codes {
			text := ""
			switch code := code.(type) {
			case *ast.BasicLit:
				text, _ = strconv.Unquote(code.Value)
			case *ast.Ident:
				text = constants[code.Name]
			}
			if text == "" {
				continue
			}
			seen++
			if !strings.Contains(string(contract), "`"+text+"`") {
				t.Errorf("cli-json-contract.md does not name the warning %s", text)
			}
		}
	}
	if seen < 50 {
		t.Errorf("%d codes found, so this proves little", seen)
	}
}

// codesIn gives the codes of a warning, or of the warnings in a list.
func codesIn(literal *ast.CompositeLit) (codes []ast.Expr) {
	kind, warnings := literal.Type, []ast.Expr{literal}
	if list, ok := kind.(*ast.ArrayType); ok {
		kind, warnings = list.Elt, literal.Elts
	}
	if name, ok := kind.(*ast.Ident); !ok || name.Name != "CommandWarning" && name.Name != "Warning" {
		if name, ok := kind.(*ast.SelectorExpr); !ok || name.Sel.Name != "Warning" {
			return nil
		}
	}
	for _, warning := range warnings {
		warning, ok := warning.(*ast.CompositeLit)
		if !ok || warning != literal && warning.Type != nil {
			continue
		}
		for _, element := range warning.Elts {
			if field, ok := element.(*ast.KeyValueExpr); ok {
				if name, ok := field.Key.(*ast.Ident); ok && name.Name == "Code" {
					codes = append(codes, field.Value)
				}
			}
		}
	}
	return codes
}
