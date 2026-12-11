package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var input = bufio.NewReader(os.Stdin)

func readInput() (string, error) {
	return input.ReadString('\n')
}

func selectResults(line string, results []searchResult) ([]searchResult, error) {
	var selected []searchResult
	seen := make(map[string]int)
	for _, token := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		start, end, isRange := strings.Cut(token, "-")
		if !isRange {
			end = start
		}
		first, firstErr := strconv.Atoi(start)
		last, lastErr := strconv.Atoi(end)
		if firstErr != nil || lastErr != nil || first < 1 || last < first || last > len(results) {
			return nil, fmt.Errorf("invalid selection %q (choose numbers from 1 to %d)", token, len(results))
		}
		for n := first; n <= last; n++ {
			result := results[n-1]
			name := result.pkgver
			if pos := strings.LastIndexByte(result.pkgver, '-'); pos >= 0 {
				name = result.pkgver[:pos]
			}
			if result.recipe != nil {
				name = result.recipe.Name
			}
			if previous, ok := seen[name]; ok {
				if previous != n {
					return nil, fmt.Errorf("choose only one result for %s (selected %d and %d)", name, previous, n)
				}
				continue
			}
			seen[name] = n
			selected = append(selected, result)
		}
	}
	return selected, nil
}

func (a app) selectPackages(index catalog, term string, results []searchResult) error {
	if len(results) == 0 {
		return fmt.Errorf("no packages found for %q", term)
	}
	printSearch(results, true)
	for {
		fmt.Print("Packages to install (e.g. 1 3-5, Enter to cancel): ")
		line, err := readInput()
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		selected, selectionErr := selectResults(line, results)
		if selectionErr != nil {
			if err != nil {
				return selectionErr
			}
			fmt.Fprintln(os.Stderr, "vcn:", selectionErr)
			continue
		}
		if len(selected) == 0 {
			return nil
		}
		return a.installSelected(index, selected, nil)
	}
}

func (a app) installSelected(index catalog, selected []searchResult, flags []string) error {
	dryRun := slices.Contains(flags, "-n")
	if !dryRun && os.Geteuid() == 0 && slices.ContainsFunc(selected, func(result searchResult) bool { return result.recipe != nil }) {
		return fmt.Errorf("run vcn as a regular user when building recipes")
	}
	var locations []string
	binaries := make(map[string][]string)
	for _, result := range selected {
		if result.recipe != nil {
			continue
		}
		if len(binaries[result.location]) == 0 {
			locations = append(locations, result.location)
		}
		binaries[result.location] = append(binaries[result.location], result.pkgver)
	}
	for _, location := range locations {
		args := slices.Clone(flags)
		if location != "" {
			args = append(args, "--repository", location)
		}
		args = append(args, "--")
		if err := invokeXBPS("xbps-install", append(args, binaries[location]...)...); err != nil {
			return err
		}
	}
	for _, result := range selected {
		if result.recipe == nil {
			continue
		}
		if dryRun {
			fmt.Printf("%s-%s local build\n", result.recipe.Name, result.recipe.Version)
			continue
		}
		if err := a.build(index, *result.recipe, true, flags); err != nil {
			return err
		}
	}
	return nil
}
