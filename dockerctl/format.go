package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
)

func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func displayName(it item) string {
	if it.Name != "" {
		return it.Name
	}
	return shortID(it.ID)
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 3 {
		return string(r[:max])
	}
	return string(r[:max-3]) + "..."
}

// joinPorts de-duplicates (Docker reports IPv4 and IPv6 bindings separately).
func joinPorts(ports []string) string {
	seen := make(map[string]bool, len(ports))
	var out []string
	for _, p := range ports {
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return strings.Join(out, ", ")
}

func sortItems(items []item) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ID < items[j].ID
	})
}

// filterItems keeps containers whose name or image contains sub (case-insensitive),
// whose state equals state (if given), and which are running (if onlyRunning).
func filterItems(items []item, sub, state string, onlyRunning bool) []item {
	sub = strings.ToLower(strings.TrimSpace(sub))
	state = strings.ToLower(strings.TrimSpace(state))
	var out []item
	for _, it := range items {
		if onlyRunning && it.State != "running" {
			continue
		}
		if state != "" && strings.ToLower(it.State) != state {
			continue
		}
		if sub != "" &&
			!strings.Contains(strings.ToLower(it.Name), sub) &&
			!strings.Contains(strings.ToLower(it.Image), sub) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func printTable(w io.Writer, items []item, numbered bool) {
	tw := tabwriter.NewWriter(w, 0, 8, 2, ' ', 0)
	if numbered {
		fmt.Fprint(tw, "#\t")
	}
	fmt.Fprintln(tw, "ID\tNAME\tIMAGE\tSTATE\tSTATUS\tPORTS")
	for i, it := range items {
		if numbered {
			fmt.Fprintf(tw, "%d\t", i+1)
		}
		ports := it.Ports
		if ports == "" {
			ports = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			shortID(it.ID), displayName(it), truncate(it.Image, 40), it.State, it.Status, truncate(ports, 40))
	}
	tw.Flush()
}
