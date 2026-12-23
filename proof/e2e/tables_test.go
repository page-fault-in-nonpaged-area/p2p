package e2e

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

var (
	quoted     = regexp.MustCompile("`([^`]+)`")
	statesForm = regexp.MustCompile("`([0-9a-z]{4}-[0-9]{3}-[0-9a-z]{2})`")
)

func tableOf(t testing.TB, document, header string) [][]string {
	t.Helper()
	content, err := os.ReadFile(contracts + document)
	if err != nil {
		t.Fatal(err)
	}
	_, below, found := strings.Cut(string(content), "\n"+header)
	if !found {
		t.Fatalf("%s has no table that begins with %s", document, header)
	}
	var rows [][]string
	for line := range strings.Lines(below) {
		cells := strings.Split(strings.Trim(line, "|\n "), " | ")
		switch {
		case strings.HasPrefix(line, "|---"):
		case strings.HasPrefix(line, "| "):
			rows = append(rows, cells)
		case len(rows) > 0:
			return rows
		}
	}
	return rows
}

func words(cell string) []string { return found(quoted, cell) }

func statesIn(cell string) []string { return found(statesForm, cell) }

func found(form *regexp.Regexp, cell string) []string {
	var all []string
	for _, match := range form.FindAllStringSubmatch(cell, -1) {
		all = append(all, match[1])
	}
	return all
}
