package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// resolveRef maps a user-supplied reference (name, full ID or unique ID prefix)
// to a container.
func resolveRef(items []item, ref string) (item, error) {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "/")
	if ref == "" {
		return item{}, errors.New("empty container reference")
	}
	for _, it := range items {
		if it.Name == ref || it.ID == ref {
			return it, nil
		}
	}
	var hits []item
	for _, it := range items {
		if strings.HasPrefix(it.ID, ref) {
			hits = append(hits, it)
		}
	}
	switch len(hits) {
	case 0:
		return item{}, fmt.Errorf("no such container: %q", ref)
	case 1:
		return hits[0], nil
	default:
		names := make([]string, 0, len(hits))
		for _, h := range hits {
			names = append(names, displayName(h))
		}
		return item{}, fmt.Errorf("ambiguous reference %q matches %d containers (%s)",
			ref, len(hits), strings.Join(names, ", "))
	}
}

// parseSelection parses "1,3-5", "2 4" or "all" into sorted, unique, 0-based indices.
func parseSelection(s string, n int) ([]int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return nil, errors.New("nothing selected")
	}
	picked := make(map[int]bool)
	if s == "all" || s == "a" {
		for i := 0; i < n; i++ {
			picked[i] = true
		}
	} else {
		tokens := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
		if len(tokens) == 0 {
			return nil, errors.New("nothing selected")
		}
		for _, tok := range tokens {
			loStr, hiStr, isRange := strings.Cut(tok, "-")
			lo, err := strconv.Atoi(loStr)
			if err != nil {
				return nil, fmt.Errorf("invalid selection %q", tok)
			}
			hi := lo
			if isRange {
				hi, err = strconv.Atoi(hiStr)
				if err != nil {
					return nil, fmt.Errorf("invalid selection %q", tok)
				}
			}
			if lo < 1 || hi < lo || hi > n {
				return nil, fmt.Errorf("selection %q out of range (1-%d)", tok, n)
			}
			for i := lo; i <= hi; i++ {
				picked[i-1] = true
			}
		}
	}
	out := make([]int, 0, len(picked))
	for i := range picked {
		out = append(out, i)
	}
	sort.Ints(out)
	return out, nil
}
