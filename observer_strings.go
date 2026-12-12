package main

import (
	"sort"
	"strconv"
	"strings"
)

func mergeStringSets(base, extra []string) []string {
	items := make([]string, 0, len(base)+len(extra))
	items = append(items, base...)
	return uniqueSortedStrings(append(items, extra...))
}

func uniqueSortedStrings(items []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func mapKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
