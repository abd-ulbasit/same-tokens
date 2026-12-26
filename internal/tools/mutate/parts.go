package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// part is part k of n of the changes of a package. The zero value is all of them.
type part struct{ k, n int }

// maxParts is far above what check.yml uses. It stops a slip such as 1/400.
const maxParts = 16

// parsePart reads "K/N", 1 <= K <= N <= 16, written without signs, spaces or zeros in front.
func parsePart(text string) (part, error) {
	first, second, _ := strings.Cut(text, "/")
	k, errK := strconv.Atoi(first)
	n, errN := strconv.Atoi(second)
	if errK != nil || errN != nil || k < 1 || k > n || n > maxParts || text != fmt.Sprintf("%d/%d", k, n) {
		return part{}, fmt.Errorf("the part is %q: it must be K/N with 1 <= K <= N <= %d", text, maxParts)
	}
	return part{k, n}, nil
}

// of returns the changes of the part: change number i, from 0, belongs to part i mod n + 1.
// So the changes of one file are spread over the parts, and each change is in exactly one.
func (p part) of(all []mutation) []mutation {
	if p.n == 0 {
		return all
	}
	var mine []mutation
	for i, m := range all {
		if i%p.n == p.k-1 {
			mine = append(mine, m)
		}
	}
	return mine
}

// holds reports whether one of the changes has this key.
func holds(changes []mutation, key string) bool {
	return slices.ContainsFunc(changes, func(m mutation) bool { return m.key == key })
}

// entriesFor drops the entries of the list that another part judges: those that are the key
// of a change of the package, but of none in mine. An entry that matches no change of the
// whole package stays, so that every part fails on it.
func entriesFor(allowed []string, all, mine []mutation) []string {
	return slices.DeleteFunc(slices.Clone(allowed), func(key string) bool {
		return holds(all, key) && !holds(mine, key)
	})
}
