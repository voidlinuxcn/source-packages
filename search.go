package main

import (
	"fmt"
	"os"
	"strings"
)

type searchResult struct {
	status      string
	pkgver      string
	description string
}

func search(index catalog, term string) {
	query := command("", "xbps-query", "-Rs", term)
	query.Stderr = os.Stderr
	// XBPS can return a nonzero status when there are no repository results.
	output, _ := query.Output()
	var results []searchResult
	for _, line := range strings.Split(string(output), "\n") {
		status, rest, _ := strings.Cut(line, " ")
		pkgver, description, _ := strings.Cut(strings.TrimSpace(rest), " ")
		if (status == "[*]" || status == "[-]") && pkgver != "" {
			results = append(results, searchResult{status, pkgver, strings.TrimSpace(description)})
		}
	}

	term = strings.ToLower(term)
	var recipes []recipe
	for _, p := range index.Packages {
		if strings.Contains(strings.ToLower(p.Name+"-"+p.Version+" "+p.Description), term) {
			recipes = append(recipes, p)
		}
	}
	if len(recipes) > 0 {
		arch, _ := capture("", "xbps-uhelper", "arch")
		list, _ := capture("", "xbps-query", "-l")
		installed := make(map[string]bool)
		for _, line := range strings.Split(list, "\n") {
			if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "ii" {
				installed[fields[1]] = true
			}
		}
		for _, p := range recipes {
			pkgver := p.Name + "-" + p.Version
			status := "[-]"
			if installed[pkgver] {
				status = "[*]"
			}
			description := p.Description + " [source/" + p.Provider + ", " + compatibility(p, arch) + "]"
			results = append(results, searchResult{status, pkgver, description})
		}
	}

	width := 0
	for _, result := range results {
		width = max(width, len(result.pkgver))
	}
	for _, result := range results {
		fmt.Printf("%s %-*s %s\n", result.status, width, result.pkgver, result.description)
	}
}
