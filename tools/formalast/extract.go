// SPDX-License-Identifier: MPL-2.0

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
)

type (
	// BatchRequest describes files on disk and inline Go sources to parse.
	BatchRequest struct {
		Paths   []string          `json:"paths,omitempty"`
		Sources map[string]string `json:"sources,omitempty"`
	}

	// BatchResponse holds extracted AST metadata keyed by the requested path or source name.
	BatchResponse struct {
		Files map[string]FileInfo `json:"files"`
	}

	// FileInfo contains declarations extracted from a single Go source file.
	FileInfo struct {
		Functions     []FuncInfo `json:"functions"`
		Types         []TypeInfo `json:"types"`
		Values        []string   `json:"values"`
		TestFunctions []string   `json:"test_functions"`
		Error         string     `json:"error,omitempty"`
	}

	// FuncInfo describes a top-level Go function or method declaration.
	FuncInfo struct {
		Receiver      string `json:"receiver"`
		Name          string `json:"name"`
		StartLine     int    `json:"start_line"`
		EndLine       int    `json:"end_line"`
		BodyStartLine int    `json:"body_start_line"`
		BodyEndLine   int    `json:"body_end_line"`
		BodyStartByte int    `json:"body_start_byte"`
		BodyEndByte   int    `json:"body_end_byte"`
		IsTest        bool   `json:"is_test"`
	}

	// TypeInfo describes a top-level Go type declaration and its named members.
	TypeInfo struct {
		Name    string   `json:"name"`
		Kind    string   `json:"kind"`
		Members []string `json:"members,omitempty"`
	}
)

// ExtractBatch parses all requested paths and inline sources into a deterministic response.
func ExtractBatch(req BatchRequest) BatchResponse {
	files := make(map[string]FileInfo, len(req.Paths)+len(req.Sources))
	for _, path := range req.Paths {
		info, err := ExtractFile(path)
		if err != nil {
			files[path] = FileInfo{Error: err.Error()}
			continue
		}
		files[path] = info
	}
	for name, src := range req.Sources {
		info, err := ExtractSource(name, []byte(src))
		if err != nil {
			files[name] = FileInfo{Error: err.Error()}
			continue
		}
		files[name] = info
	}
	return BatchResponse{Files: files}
}

// ExtractFile reads and parses a Go source file from disk.
func ExtractFile(path string) (FileInfo, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return FileInfo{}, fmt.Errorf("read %s: %w", path, err)
	}
	return ExtractSource(path, src)
}

// ExtractSource parses a Go source buffer and extracts declarations and spans.
func ExtractSource(filename string, src []byte) (FileInfo, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if err != nil {
		return FileInfo{}, fmt.Errorf("parse %s: %w", filename, err)
	}

	info := FileInfo{
		Functions:     []FuncInfo{},
		Types:         []TypeInfo{},
		Values:        []string{},
		TestFunctions: []string{},
	}

	for _, decl := range file.Decls {
		switch node := decl.(type) {
		case *ast.FuncDecl:
			fn := extractFuncInfo(fset, node)
			info.Functions = append(info.Functions, fn)
			if fn.IsTest {
				info.TestFunctions = append(info.TestFunctions, fn.Name)
			}
		case *ast.GenDecl:
			extractGenDecl(node, &info)
		}
	}

	slices.Sort(info.Values)
	slices.Sort(info.TestFunctions)
	return info, nil
}

func extractFuncInfo(fset *token.FileSet, decl *ast.FuncDecl) FuncInfo {
	recv := extractReceiver(decl.Recv)
	name := decl.Name.Name
	startLine := fset.PositionFor(decl.Pos(), false).Line
	endLine := fset.PositionFor(decl.End(), false).Line

	var bodyStartLine, bodyEndLine, bodyStartByte, bodyEndByte int
	if decl.Body != nil {
		bodyStartLine = fset.PositionFor(decl.Body.Lbrace, false).Line
		bodyEndLine = fset.PositionFor(decl.Body.Rbrace, false).Line
		bodyStartByte = fset.PositionFor(decl.Body.Lbrace, false).Offset
		bodyEndByte = fset.PositionFor(decl.Body.Rbrace, false).Offset + 1
		endLine = bodyEndLine
	}

	isTest := recv == "" && strings.HasPrefix(name, "Test") && decl.Type.TypeParams == nil

	return FuncInfo{
		Receiver:      recv,
		Name:          name,
		StartLine:     startLine,
		EndLine:       endLine,
		BodyStartLine: bodyStartLine,
		BodyEndLine:   bodyEndLine,
		BodyStartByte: bodyStartByte,
		BodyEndByte:   bodyEndByte,
		IsTest:        isTest,
	}
}

func extractReceiver(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	return unwrapReceiverType(recv.List[0].Type)
}

func unwrapReceiverType(expr ast.Expr) string {
	for {
		switch node := expr.(type) {
		case *ast.StarExpr:
			expr = node.X
		case *ast.IndexExpr:
			expr = node.X
		case *ast.IndexListExpr:
			expr = node.X
		case *ast.ParenExpr:
			expr = node.X
		case *ast.Ident:
			return node.Name
		case *ast.SelectorExpr:
			return node.Sel.Name
		default:
			return ""
		}
	}
}

func extractGenDecl(decl *ast.GenDecl, info *FileInfo) {
	if decl.Tok == token.TYPE {
		for _, spec := range decl.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			info.Types = append(info.Types, extractTypeInfo(ts))
		}
		return
	}
	if decl.Tok != token.CONST && decl.Tok != token.VAR {
		return
	}
	for _, spec := range decl.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for _, ident := range vs.Names {
			if ident.Name != "_" {
				info.Values = append(info.Values, ident.Name)
			}
		}
	}
}

func extractTypeInfo(ts *ast.TypeSpec) TypeInfo {
	kind := "named"
	if ts.Assign.IsValid() {
		kind = "alias"
	}
	var members []string
	switch typ := ts.Type.(type) {
	case *ast.StructType:
		kind = "struct"
		if typ.Fields != nil {
			members = extractFieldNames(typ.Fields.List)
		}
	case *ast.InterfaceType:
		kind = "interface"
		if typ.Methods != nil {
			members = extractFieldNames(typ.Methods.List)
		}
	}
	return TypeInfo{
		Name:    ts.Name.Name,
		Kind:    kind,
		Members: members,
	}
}

func extractFieldNames(fields []*ast.Field) []string {
	var names []string
	for _, field := range fields {
		for _, ident := range field.Names {
			if ident.Name != "_" {
				names = append(names, ident.Name)
			}
		}
	}
	return names
}
