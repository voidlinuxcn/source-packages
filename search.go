package main

import (
	"fmt"
	"hash/crc32"
	"hash/fnv"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

type searchResult struct {
	status       string
	repository   string
	pkgver       string
	description  string
	location     string
	recipe       *recipe
	archMismatch bool
}

func binaryRepositories(flags []string) ([]binaryRepository, error) {
	args := append(slices.Clone(flags), "-dvL")
	output, err := command("", "xbps-query", args...).CombinedOutput()
	return parseRepositories(string(output)), err
}

func binarySearch(term string) ([]searchResult, error) {
	repos, err := binaryRepositories(nil)
	var results []searchResult
	for _, repo := range repos {
		if repo.count <= 0 {
			continue
		}
		// Query each index on its own to preserve matches from different repositories.
		query := command("", "xbps-query", "-i", "--repository", repo.location, "-Rs", "--", term)
		query.Stderr = os.Stderr
		output, queryErr := query.Output()
		if err == nil {
			err = queryErr
		}
		for _, line := range strings.Split(string(output), "\n") {
			status, rest, _ := strings.Cut(line, " ")
			pkgver, description, _ := strings.Cut(strings.TrimSpace(rest), " ")
			if (status == "[*]" || status == "[-]") && pkgver != "" {
				results = append(results, searchResult{
					status: status, repository: repo.name, pkgver: pkgver,
					description: strings.TrimSpace(description), location: repo.location,
				})
			}
		}
	}
	return results, err
}

func binaryCandidates(repos []binaryRepository, flags []string, name string) []searchResult {
	var results []searchResult
	for _, repo := range repos {
		if repo.count <= 0 {
			continue
		}
		args := append(slices.Clone(flags), "-i", "--repository", repo.location, "-p", "pkgver", "--", name)
		pkgver, err := capture("", "xbps-query", args...)
		if err == nil && strings.HasPrefix(pkgver, name+"-") {
			results = append(results, searchResult{repository: repo.name, pkgver: pkgver, location: repo.location})
		}
	}
	return results
}

func sourceSearch(index catalog, term string) []searchResult {
	var recipes []recipe
	term = strings.ToLower(term)
	for _, p := range index.Packages {
		if strings.Contains(strings.ToLower(p.Name+"-"+p.Version+" "+p.Description), term) {
			recipes = append(recipes, p)
		}
	}
	if len(recipes) == 0 {
		return nil
	}
	arch, _ := capture("", "xbps-uhelper", "arch")
	list, _ := capture("", "xbps-query", "-l")
	installed := make(map[string]bool)
	for _, line := range strings.Split(list, "\n") {
		if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "ii" {
			installed[fields[1]] = true
		}
	}
	var results []searchResult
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
		results = append(results, searchResult{
			status: status, repository: repository, pkgver: pkgver, description: p.Description,
			recipe: &p, archMismatch: arch == "" || !supportsArch(p.Arch, arch),
		})
	}
	return results
}

func (a app) searchPackages(term string, interactive bool) error {
	results, binaryErr := binarySearch(term)
	index, catalogErr := a.index(false)
	if catalogErr == nil {
		results = append(results, sourceSearch(index, term)...)
	}
	if binaryErr != nil {
		fmt.Fprintf(os.Stderr, "vcn: XBPS search incomplete: %v\n", binaryErr)
	}
	if catalogErr != nil {
		fmt.Fprintf(os.Stderr, "vcn: source catalog unavailable: %v\n", catalogErr)
	}
	if interactive {
		return a.selectPackages(index, term, results)
	}
	printSearch(results, false)
	return nil
}

func printSearch(results []searchResult, numbered bool) {
	width := 0
	for _, result := range results {
		width = max(width, len(result.repository)+1+len(result.pkgver))
	}
	colored := searchColors()
	for i, result := range results {
		if numbered {
			fmt.Printf("%*d  ", len(strconv.Itoa(len(results))), i+1)
		}
		repository, description := result.repository, result.description
		if colored {
			repository = fmt.Sprintf("\x1b[%dm%s\x1b[0m", repositoryColor(repository), repository)
		}
		if result.archMismatch {
			mark := "!"
			if colored {
				mark = "\x1b[33m!\x1b[0m"
			}
			description += " " + mark
		}
		fmt.Printf("%s %s/%-*s %s\n", result.status, repository, width-len(result.repository)-1, result.pkgver, description)
	}
}

func searchColors() bool {
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && isTerminal(os.Stdout)
}

func isTerminal(file *os.File) bool {
	var terminal syscall.Termios
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&terminal)))
	return err == 0
}

func repositoryColor(repository string) int {
	// Keep color assignments stable and the standard repository labels distinct.
	palette := [...]int{32, 34, 35, 36, 37, 90, 92, 94, 95, 96}
	return palette[crc32.Update(34, crc32.IEEETable, []byte(repository))%uint32(len(palette))]
}

func repositoryHash(value string) uint32 {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(value))
	return hash.Sum32()
}
