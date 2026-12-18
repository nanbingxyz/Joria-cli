package platform

import (
	"path/filepath"
	"slices"
	"strings"
)

func parseOpenFiles(output string) []string {
	results := []string{}
	for field := range strings.SplitSeq(output, "\x00") {
		name, ok := strings.CutPrefix(strings.TrimLeft(field, "\n"), "n")
		if ok && filepath.IsAbs(name) && filepath.Base(name) == "joria.db" {
			results = append(results, name)
		}
	}
	slices.Sort(results)
	return slices.Compact(results)
}
