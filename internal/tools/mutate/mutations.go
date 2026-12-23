package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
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
	token.MUL: {token.QUO}, token.QUO: {token.MUL},
	token.ADD_ASSIGN: {token.SUB_ASSIGN}, token.SUB_ASSIGN: {token.ADD_ASSIGN},
}

type file struct {
	path, function string
	source         []byte
	set            *token.FileSet
	swaps          map[string]string // constant to the next one of its kind
	seen           map[string]int
	found          []mutation
}

// mutationsOf returns every changed version of the files of one package, in a fixed order.
func mutationsOf(paths []string, sources [][]byte) ([]mutation, error) {
	set := token.NewFileSet()
	trees := make([]*ast.File, len(paths))
	for i, path := range paths {
		tree, err := parser.ParseFile(set, path, sources[i], parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", path, err)
		}
		trees[i] = tree
	}
	swaps := constantSwaps(trees)
	var found []mutation
	for i, tree := range trees {
		f := &file{path: paths[i], source: sources[i], set: set, swaps: swaps, seen: map[string]int{}}
		for _, declaration := range tree.Decls {
			f.function = "top level"
			if function, ok := declaration.(*ast.FuncDecl); ok {
				f.function = function.Name.Name
			} else if general, ok := declaration.(*ast.GenDecl); ok && general.Tok == token.IMPORT {
				continue
			}
			ast.Inspect(declaration, f.visit)
		}
		found = append(found, f.found...)
	}
	return found, nil
}

// constantSwaps pairs each constant with the next one declared in the same block
// with the same type, so that a rule that answers with the wrong one is noticed.
func constantSwaps(trees []*ast.File) map[string]string {
	swaps := map[string]string{}
	for _, tree := range trees {
		for _, declaration := range tree.Decls {
			general, ok := declaration.(*ast.GenDecl)
			if !ok || general.Tok != token.CONST {
				continue
			}
			for _, names := range constantsByType(general) {
				for i, name := range names {
					if len(names) > 1 {
						swaps[name] = names[(i+1)%len(names)]
					}
				}
			}
		}
	}
	return swaps
}

func constantsByType(block *ast.GenDecl) map[string][]string {
	groups := map[string][]string{}
	kind := ""
	for _, spec := range block.Specs {
		value := spec.(*ast.ValueSpec)
		// A line with neither type nor value repeats the line above, as with iota.
		if value.Type != nil {
			kind = types.ExprString(value.Type)
		} else if len(value.Values) > 0 {
			kind = "untyped"
			if literal, ok := value.Values[0].(*ast.BasicLit); ok {
				kind = "untyped " + literal.Kind.String()
			}
		}
		for _, name := range value.Names {
			if name.Name != "_" {
				groups[kind] = append(groups[kind], name.Name)
			}
		}
	}
	return groups
}

func (f *file) visit(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Field:
		return false // struct tags and array sizes in types are not rules
	case *ast.ValueSpec:
		for _, value := range n.Values { // not the names being declared
			ast.Inspect(value, f.visit)
		}
		return false
	case *ast.SelectorExpr:
		ast.Inspect(n.X, f.visit) // the name after the dot is not our constant
		return false
	case *ast.BlockStmt:
		f.remove(n.List)
	case *ast.CaseClause:
		f.remove(n.Body)
	case *ast.CommClause:
		f.remove(n.Body)
	case *ast.BinaryExpr:
		f.operator(n.OpPos, n.Op)
	case *ast.AssignStmt:
		f.operator(n.TokPos, n.Tok)
	case *ast.IfStmt:
		text := f.text(n.Cond)
		f.change(n.Cond, "("+text+") || true", "condition always true")
		f.change(n.Cond, "("+text+") && false", "condition never true")
	case *ast.UnaryExpr:
		if n.Op == token.NOT || n.Op == token.SUB {
			f.splice(n.OpPos, n.OpPos+1, "", n.Op.String()+" removed")
		}
	case *ast.BasicLit:
		f.literal(n)
	case *ast.Ident:
		f.name(n)
	}
	return true
}

func (f *file) operator(at token.Pos, old token.Token) {
	for _, other := range operators[old] {
		f.splice(at, at+token.Pos(len(old.String())), other.String(), old.String()+" becomes "+other.String())
	}
}

func (f *file) name(n *ast.Ident) {
	other, ok := f.swaps[n.Name]
	if n.Name == "true" || n.Name == "false" {
		other, ok = map[string]string{"true": "false", "false": "true"}[n.Name], true
	}
	if ok {
		f.change(n, other, n.Name+" becomes "+other)
	}
}

func (f *file) literal(n *ast.BasicLit) {
	switch n.Kind {
	case token.INT, token.FLOAT:
		for _, step := range []string{"+1", "-1"} {
			other := "(" + n.Value + step + ")"
			f.change(n, other, n.Value+" becomes "+other)
		}
	case token.STRING:
		if n.Value != `""` {
			f.change(n, `""`, n.Value+` becomes ""`)
		}
	}
}

// remove stops statements from running. They stay in the file, so that an import
// or a variable used nowhere else does not stop the change from compiling.
func (f *file) remove(statements []ast.Stmt) {
	for _, statement := range statements {
		switch s := statement.(type) {
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE {
				continue
			}
		case *ast.ReturnStmt:
			if len(s.Results) > 0 {
				continue
			}
		case *ast.BranchStmt:
			if s.Tok == token.FALLTHROUGH {
				continue
			}
		case *ast.IncDecStmt, *ast.ExprStmt:
		default:
			continue
		}
		f.change(statement, "if false { "+f.text(statement)+" }", "statement removed")
	}
}

func (f *file) text(n ast.Node) string {
	return string(f.source[f.set.Position(n.Pos()).Offset:f.set.Position(n.End()).Offset])
}

func (f *file) change(n ast.Node, text, what string) {
	f.splice(n.Pos(), n.End(), text, what)
}

// splice records the file with the bytes from "from" to "to" replaced.
func (f *file) splice(from, to token.Pos, text, what string) {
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
