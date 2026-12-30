package domain

import (
	"fmt"
	"sort"
	"strings"
)

func OrderedResources(resources []Declaration) ([]Declaration, error) {
	pending := map[string]Declaration{}
	for _, r := range resources {
		pending[r.Address()] = r
	}
	done := map[string]bool{}
	out := []Declaration{}
	for len(pending) > 0 {
		ready := []string{}
		for addr, r := range pending {
			ok := true
			for _, dep := range r.Dependencies {
				if !done[dep] {
					ok = false
				}
			}
			if ok {
				ready = append(ready, addr)
			}
		}
		if len(ready) == 0 {
			return nil, fmt.Errorf("resource dependency cycle: %s", dependencyCycle(pending))
		}
		sort.Strings(ready)
		for _, a := range ready {
			out = append(out, pending[a])
			delete(pending, a)
			done[a] = true
		}
	}
	return out, nil
}

func dependencyCycle(pending map[string]Declaration) string {
	visited := map[string]int{}
	stack := []string{}
	var visit func(string) string
	visit = func(addr string) string {
		if visited[addr] == 1 {
			start := 0
			for stack[start] != addr {
				start++
			}
			chain := append(append([]string(nil), stack[start:]...), addr)
			parts := make([]string, 0, len(chain))
			for i, a := range chain[:len(chain)-1] {
				r := pending[a]
				span, ok := r.DependencyRanges[chain[i+1]]
				if !ok {
					span = r.Source
				}
				parts = append(parts, fmt.Sprintf("%s (%s)", a, span.String()))
			}
			return strings.Join(append(parts, addr), " -> ")
		}
		if visited[addr] == 2 {
			return ""
		}
		r, ok := pending[addr]
		if !ok {
			return ""
		}
		visited[addr] = 1
		stack = append(stack, addr)
		deps := append([]string(nil), r.Dependencies...)
		sort.Strings(deps)
		for _, dep := range deps {
			if cycle := visit(dep); cycle != "" {
				return cycle
			}
		}
		stack = stack[:len(stack)-1]
		visited[addr] = 2
		return ""
	}
	names := make([]string, 0, len(pending))
	for addr := range pending {
		names = append(names, addr)
	}
	sort.Strings(names)
	for _, addr := range names {
		if cycle := visit(addr); cycle != "" {
			return cycle
		}
	}
	return "unresolved dependencies"
}
