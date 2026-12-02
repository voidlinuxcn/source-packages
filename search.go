package main

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

type searchResult struct {
	status      string
	repository  string
	pkgver      string
	description string
}

func binarySearch(term string) []searchResult {
	repositories, _ := capture("", "xbps-query", "-L")
	var results []searchResult
	for _, line := range strings.Split(repositories, "\n") {
		count, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(count); err != nil || n <= 0 {
			continue
		}
		location, _, _ := strings.Cut(rest, " (")
		repository := repositoryName(location)
		// XBPS does not print the origin of a search result. Query each configured
		// index on its own to preserve matches from different repositories.
		query := command("", "xbps-query", "-i", "--repository", location, "-Rs", "--", term)
		query.Stderr = os.Stderr
		output, _ := query.Output()
		for _, line := range strings.Split(string(output), "\n") {
			status, rest, _ := strings.Cut(line, " ")
			pkgver, description, _ := strings.Cut(strings.TrimSpace(rest), " ")
			if (status == "[*]" || status == "[-]") && pkgver != "" {
				results = append(results, searchResult{status, repository, pkgver, strings.TrimSpace(description)})
			}
		}
	}
	return results
}

func search(index catalog, term string) {
	results := binarySearch(term)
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
			repository := "community"
			if p.Provider == "official" {
				repository = "restricted"
			}
			description := p.Description + " [" + compatibility(p, arch) + "]"
			results = append(results, searchResult{status, repository, pkgver, description})
		}
	}

	width := 0
	for _, result := range results {
		width = max(width, len(result.repository)+1+len(result.pkgver))
	}
	colored := searchColors()
	for _, result := range results {
		repository := result.repository
		if colored {
			repository = fmt.Sprintf("\x1b[%dm%s\x1b[0m", repositoryColor(repository), repository)
		}
		fmt.Printf("%s %s/%-*s %s\n", result.status, repository, width-len(result.repository)-1, result.pkgver, result.description)
	}
}

func repositoryName(location string) string {
	u, err := url.Parse(location)
	if err != nil {
		return "xbps"
	}
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	host := u.Hostname()
	if host == "gitlab.com" && len(parts) >= 4 && strings.Join(parts[:3], "/") == "api/v4/projects" {
		project, _ := url.PathUnescape(parts[3])
		switch strings.ToLower(project) {
		case "89690577", "pickaxehit/linux-zhiyu-pkgs":
			return "zhiyu"
		case "89736315", "voidlinuxcn/repository":
			return "voidlinuxcn"
		}
		project = strings.ReplaceAll(project, "/", "-")
		if validName.MatchString(project) {
			return "gitlab-" + project
		}
	}
	if host == "github.com" && len(parts) >= 2 {
		switch strings.ToLower(strings.Join(parts[:2], "/")) {
		case "pickaxehit/linux-zhiyu-pkgs":
			return "zhiyu"
		case "voidlinuxcn/repository":
			return "voidlinuxcn"
		}
		if validName.MatchString(parts[1]) {
			return parts[1]
		}
	}
	for i, part := range parts {
		if part == "current" {
			switch tail := strings.Join(parts[i+1:], "/"); tail {
			case "", "aarch64", "armv6l", "armv7l", "musl":
				return "main"
			case "multilib/nonfree":
				return "multilib-nonfree"
			case "nonfree", "debug", "multilib":
				return tail
			}
		}
	}
	leaf := path.Base(u.Path)
	if validName.MatchString(leaf) {
		if host != "" && validName.MatchString(host) {
			return host + "-" + leaf
		}
		return leaf
	}
	if validName.MatchString(host) {
		return host
	}
	return "xbps"
}

func searchColors() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	var terminal syscall.Termios
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, os.Stdout.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&terminal)))
	return err == 0
}

func repositoryColor(repository string) int {
	colors := map[string]int{
		"main": 36, "nonfree": 33, "multilib": 32, "multilib-nonfree": 93, "debug": 94,
		"voidlinuxcn": 96, "zhiyu": 95, "restricted": 35, "community": 92,
	}
	if color, ok := colors[repository]; ok {
		return color
	}
	fallback := [...]int{31, 37, 91, 97}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(repository))
	return fallback[hash.Sum32()%uint32(len(fallback))]
}
