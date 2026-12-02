package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
)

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
			if result.unavailable != "" {
				return nil, fmt.Errorf("%s/%s: %s", result.repository, result.pkgver, result.unavailable)
			}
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

func (a app) selectPackages(index catalog, term string) error {
	results := search(index, term)
	if len(results) == 0 {
		return fmt.Errorf("no packages found for %q", term)
	}
	printSearch(results, true)
	in := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("Packages to install (e.g. 1 3-5, Enter to cancel): ")
		line, err := in.ReadString('\n')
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
		if os.Geteuid() == 0 {
			return fmt.Errorf("run vcn as a regular user; installation uses sudo")
		}
		return a.installSelected(index, selected)
	}
}

func (a app) installSelected(index catalog, selected []searchResult) error {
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
		args := append([]string{"xbps-install", "-R", location, "--"}, binaries[location]...)
		if err := invoke("", "sudo", args...); err != nil {
			return err
		}
	}
	for _, result := range selected {
		if result.recipe != nil {
			if err := a.build(index, *result.recipe, true); err != nil {
				return err
			}
		}
	}
	return nil
}
