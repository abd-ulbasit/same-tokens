package judge_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The fields a results file had before milestone 5, and those it adds, each with
// its type: a name that one type has is new in another.
var (
	oldFields = fieldsOf(
		"File: Name SHA256",
		"Head: Format System Processor Command Files QuestionsSHA256 Questions Length Servers",
		"Server: Start Memory Limit Build Info Backend LargestStep SharedMemory Streams",
		"Counters: Start Calls Read Cached Written Pushed Lost Drafts",
		"Answer: Question Sent Tokens Cached",
		"Run: Situation Cut Load Seconds Before After Answers Problem",
		"Kill: Question Cut Start Received Counts Cached Final Signal PortClosed Before After Rest Problem",
		"Record: Head Cuts Runs Kills",
		"Speed: Head Rounds",
		"Round: Limit Run")
	// The last two lines are the price file, which the design adds and no
	// reader of today's two kinds takes.
	addedFields = fieldsOf(
		"Head: Speaks Unsaid",
		"Server: Broken",
		"Counters: Counted",
		"Counted: Asked Rows",
		"Answer: Scores Start",
		"Kill: Scores Marked",
		"Price: Head Switch Rounds",
		"PriceRound: Fast Run",
		// The server's log of its steps, and what the processor has: vLLM alone.
		"Head: Features",
		"Counters: Steps",
		"Steps: Lines Odd Reads Context Next",
		"FirstHalf: Before After",
		"Kill: First")
)

func fieldsOf(lines ...string) (all []string) {
	for _, line := range lines {
		name, fields, _ := strings.Cut(line, ": ")
		for _, field := range strings.Fields(fields) {
			all = append(all, name+"."+field)
		}
	}
	return all
}

// Every field of every struct of package record must be old or in the list of
// new ones. The source is read, so that a type behind a nil pointer or in an
// empty list is seen as any other, and nobody has to fill anything in.
func TestNoFieldIsForgotten(t *testing.T) {
	found := recordFields(t)
	for _, field := range found {
		if !slices.Contains(oldFields, field) && !slices.Contains(addedFields, field) {
			t.Errorf("the record has a field %q that is neither old nor in the list of new ones: the frozen verdicts must be shown it", field)
		}
	}
	for _, field := range oldFields {
		if !slices.Contains(found, field) {
			t.Errorf("no field %q was seen: this test no longer reads every type", field)
		}
	}
}

func recordFields(t *testing.T) (all []string) {
	t.Helper()
	files, err := filepath.Glob("../record/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("finding the files of package record: %d files, %v", len(files), err)
	}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok {
				all = append(all, structFields(spec.Name.Name, spec.Type)...)
			}
			return true
		})
	}
	return all
}

// structFields names the fields of a type, also of a struct without a name inside
// it. A tag that gives a field another key counts as another field.
func structFields(name string, of ast.Expr) (all []string) {
	ast.Inspect(of, func(n ast.Node) bool {
		s, ok := n.(*ast.StructType)
		if !ok {
			return true
		}
		for _, field := range s.Fields.List {
			renamed := ""
			if field.Tag != nil && !strings.HasPrefix(field.Tag.Value, "`json:\",") {
				renamed = " " + field.Tag.Value
			}
			names := field.Names
			if len(names) == 0 { // embedded: it goes by the name of its type
				if ident, ok := field.Type.(*ast.Ident); ok {
					names = []*ast.Ident{ident}
				} else {
					all = append(all, name+".(embedded)")
				}
			}
			for _, one := range names {
				all = append(all, name+"."+one.Name+renamed)
				all = append(all, structFields(name+"."+one.Name, field.Type)...)
			}
		}
		return false
	})
	return all
}
