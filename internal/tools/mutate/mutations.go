package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
)

// mutation is one file with one place changed.
type mutation struct {
	key    string // file, function, change and line, so that it outlives edits elsewhere
	path   string
	source []byte
}

// For a comparison: the version that moves the edge, and the opposite one.
var operators = map[token.Token][]token.Token{
	token.LSS: {token.LEQ, token.GEQ}, token.LEQ: {token.LSS, token.GTR},
	token.GTR: {token.GEQ, token.LEQ}, token.GEQ: {token.GTR, token.LSS},
	token.EQL: {token.NEQ}, token.NEQ: {token.EQL},
	token.LAND: {token.LOR}, token.LOR: {token.LAND},
	token.ADD: {token.SUB}, token.SUB: {token.ADD},
	token.MUL: {token.QUO}, token.QUO: {token.MUL}, token.REM: {token.MUL},
	token.ADD_ASSIGN: {token.SUB_ASSIGN}, token.SUB_ASSIGN: {token.ADD_ASSIGN},
	token.MUL_ASSIGN: {token.QUO_ASSIGN}, token.QUO_ASSIGN: {token.MUL_ASSIGN},
	token.INC: {token.DEC}, token.DEC: {token.INC},
}

type file struct {
	path, function string
	source         []byte
	set            *token.FileSet
	seen           map[string]int
	found          []mutation
}

// mutations returns every changed version of one source file, in a fixed order.
func mutations(path string, source []byte) ([]mutation, error) {
	f := &file{path: path, source: source, set: token.NewFileSet(), seen: map[string]int{}}
	tree, err := parser.ParseFile(f.set, path, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	for _, declaration := range tree.Decls {
		f.function = "top level"
		if function, ok := declaration.(*ast.FuncDecl); ok {
			f.function = function.Name.Name
		} else if general, ok := declaration.(*ast.GenDecl); ok && general.Tok == token.IMPORT {
			continue
		}
		ast.Inspect(declaration, f.visit)
	}
	return f.found, nil
}

func (f *file) visit(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Field:
		return false // struct tags and array sizes in types are not rules
	case *ast.BinaryExpr:
		f.operator(n.OpPos, n.Op)
	case *ast.AssignStmt:
		f.operator(n.TokPos, n.Tok)
		if n.Tok != token.DEFINE {
			f.remove(n)
		}
	case *ast.IncDecStmt:
		f.operator(n.TokPos, n.Tok)
		f.remove(n)
	case *ast.ExprStmt:
		f.remove(n)
	case *ast.BranchStmt:
		f.remove(n)
	case *ast.ReturnStmt:
		if len(n.Results) == 0 {
			f.remove(n)
		}
	case *ast.IfStmt:
		text := f.text(n.Cond)
		f.change(n.Cond.Pos(), n.Cond.End(), "("+text+") || true", "condition always true")
		f.change(n.Cond.Pos(), n.Cond.End(), "("+text+") && false", "condition never true")
	case *ast.UnaryExpr:
		if n.Op == token.NOT || n.Op == token.SUB {
			f.change(n.OpPos, n.OpPos+1, "", n.Op.String()+" removed")
		}
	case *ast.BasicLit:
		f.literal(n)
	case *ast.Ident:
		if other, ok := map[string]string{"true": "false", "false": "true"}[n.Name]; ok {
			f.change(n.Pos(), n.End(), other, n.Name+" becomes "+other)
		}
	}
	return true
}

func (f *file) operator(at token.Pos, old token.Token) {
	for _, other := range operators[old] {
		f.change(at, at+token.Pos(len(old.String())), other.String(), old.String()+" becomes "+other.String())
	}
}

func (f *file) literal(n *ast.BasicLit) {
	switch n.Kind {
	case token.INT, token.FLOAT:
		for _, step := range []string{"+1", "-1"} {
			other := "(" + n.Value + step + ")"
			f.change(n.Pos(), n.End(), other, n.Value+" becomes "+other)
		}
	case token.STRING:
		if n.Value != `""` {
			f.change(n.Pos(), n.End(), `""`, n.Value+` becomes ""`)
		}
	}
}

func (f *file) remove(n ast.Stmt) {
	f.change(n.Pos(), n.End(), "", "statement removed")
}

func (f *file) text(n ast.Node) string {
	return string(f.source[f.set.Position(n.Pos()).Offset:f.set.Position(n.End()).Offset])
}

// change records the file with the bytes from "from" to "to" replaced.
func (f *file) change(from, to token.Pos, text, what string) {
	start, end := f.set.Position(from).Offset, f.set.Position(to).Offset
	first := bytes.LastIndexByte(f.source[:start], '\n') + 1
	line, _, _ := bytes.Cut(f.source[first:], []byte("\n"))
	key := fmt.Sprintf("%s %s: %s in: %s", f.path, f.function,
		strings.ReplaceAll(what, "\n", " "), strings.TrimSpace(string(line)))
	// Equal lines in one function would otherwise share one reason.
	f.seen[key]++
	if f.seen[key] > 1 {
		key = fmt.Sprintf("%s (#%d)", key, f.seen[key])
	}
	f.found = append(f.found, mutation{key: key, path: f.path,
		source: slices.Concat(f.source[:start], []byte(text), f.source[end:])})
}
