package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type installRequest struct {
	names        []string
	repositories []string
	native       []string
	nativeInfo   bool
	sync         bool
	upgrade      bool
	source       bool
	dryRun       bool
	yes          bool
	force        int
}

func parseInstall(args []string) (installRequest, error) {
	var req installRequest
	original := args
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "--":
			req.names = append(req.names, args...)
			args = nil
		case arg == "--source":
			req.source = true
		case arg == "--repository" || arg == "-R" || strings.HasPrefix(arg, "--repository="):
			_, value, hasValue := strings.Cut(arg, "=")
			if !hasValue && len(args) > 0 {
				value, args = args[0], args[1:]
			}
			if value == "" {
				return req, fmt.Errorf("%s requires a repository URL or path", arg)
			}
			req.repositories = append(req.repositories, value)
		case arg == "--sync":
			req.sync = true
		case arg == "--update":
			req.upgrade = true
		case arg == "--dry-run":
			req.dryRun = true
		case arg == "--yes":
			req.yes = true
		case arg == "--force":
			req.force++
		case strings.HasPrefix(arg, "--"):
			name, _, inline := strings.Cut(arg, "=")
			switch name {
			case "--config", "--cachedir", "--rootdir":
				if !inline && len(args) > 0 {
					args = args[1:]
				}
			case "--automatic", "--debug", "--download-only", "--ignore-file-conflicts",
				"--ignore-conf-repos", "--memory-sync", "--reproducible", "--staging", "--unpack-only", "--verbose":
			case "--version":
				req.nativeInfo = true
			default:
				return req, fmt.Errorf("unsupported option %s", arg)
			}
			req.native = original
		case strings.HasPrefix(arg, "-"):
			short := arg[1:]
			for len(short) > 0 {
				flag := short[0]
				short = short[1:]
				switch flag {
				case 'S':
					req.sync = true
				case 'u':
					req.upgrade = true
				case 'n':
					req.dryRun = true
				case 'y':
					req.yes = true
				case 'f':
					req.force++
				case 'A', 'd', 'D', 'I', 'i', 'M', 'U', 'v':
					req.native = original
				case 'V':
					req.native = original
					req.nativeInfo = true
				case 'C', 'c', 'r':
					req.native = original
					if short == "" && len(args) > 0 {
						args = args[1:]
					}
					short = ""
				case 'R':
					value := short
					if value == "" && len(args) > 0 {
						value, args = args[0], args[1:]
					}
					if value == "" {
						return req, fmt.Errorf("-R requires a repository URL or path")
					}
					req.repositories = append(req.repositories, value)
					short = ""
				default:
					return req, fmt.Errorf("unsupported option -%c", flag)
				}
			}
		default:
			req.names = append(req.names, arg)
		}
	}
	if req.native != nil {
		if req.source {
			return req, fmt.Errorf("--source cannot be combined with XBPS-only install options")
		}
		return req, nil
	}
	if req.source && (len(req.names) == 0 || req.upgrade || len(req.repositories) > 0) {
		return req, fmt.Errorf("--source requires package names and cannot be combined with --update or --repository")
	}
	if len(req.names) == 0 && !req.upgrade && !req.sync {
		return req, fmt.Errorf("missing package name")
	}
	for _, name := range req.names {
		if validName.MatchString(name) {
			continue
		}
		if req.source || name == "" || strings.HasPrefix(name, "-") || !strings.ContainsAny(name, "<>") {
			return req, fmt.Errorf("invalid package name or expression %q", name)
		}
	}
	return req, nil
}

func (req installRequest) flags() []string {
	var flags []string
	if req.dryRun {
		flags = append(flags, "-n")
	}
	if req.yes {
		flags = append(flags, "-y")
	}
	for i := 0; i < req.force; i++ {
		flags = append(flags, "-f")
	}
	return flags
}

func (req installRequest) nativeArgs() []string {
	flags := req.flags()
	if req.sync {
		if req.dryRun {
			flags = append(flags, "-M")
		} else {
			flags = append(flags, "-S")
		}
	}
	if req.upgrade {
		flags = append(flags, "-u")
	}
	for _, repo := range req.repositories {
		flags = append(flags, "--repository", repo)
	}
	return append(flags, append([]string{"--"}, req.names...)...)
}

func invokeXBPS(name string, args ...string) error {
	if os.Geteuid() == 0 || slices.Contains(args, "-n") || slices.Contains(args, "--dry-run") ||
		slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		return invoke("", name, args...)
	}
	return invoke("", "sudo", append([]string{name}, args...)...)
}

func (a app) install(req installRequest) error {
	if req.native != nil {
		if req.dryRun || req.nativeInfo {
			return invoke("", "xbps-install", req.native...)
		}
		return invokeXBPS("xbps-install", req.native...)
	}
	flags := req.flags()
	if req.upgrade || len(req.repositories) > 0 || len(req.names) == 0 ||
		slices.ContainsFunc(req.names, func(name string) bool { return strings.ContainsAny(name, "<>") || isPkgver(name) }) {
		if err := invokeXBPS("xbps-install", req.nativeArgs()...); err != nil {
			return err
		}
		if !req.upgrade || len(req.names) > 0 || len(req.repositories) > 0 {
			return nil
		}
		index, err := a.index(req.sync && !req.dryRun)
		if err != nil {
			return fmt.Errorf("source updates could not be checked: %w", err)
		}
		return a.upgrade(index, flags)
	}
	if req.sync && !req.dryRun {
		if err := invokeXBPS("xbps-install", "-S"); err != nil {
			return err
		}
	}
	var index catalog
	var selected []searchResult
	lookupFlags := []string(nil)
	if req.sync && req.dryRun {
		lookupFlags = []string{"-M"}
		flags = append(flags, "-M")
	}
	var repos []binaryRepository
	if !req.source {
		repos, _ = binaryRepositories(lookupFlags)
	}
	for _, name := range req.names {
		if !req.source {
			candidates := binaryCandidates(repos, lookupFlags, name)
			if len(candidates) > 0 {
				result, err := chooseBinary(name, candidates, req.yes || req.dryRun)
				if err != nil {
					return err
				}
				selected = append(selected, result)
				continue
			}
			if nativeExists(name) {
				selected = append(selected, searchResult{pkgver: name})
				continue
			}
		}
		if index.Schema == 0 {
			var err error
			index, err = a.index(req.sync && !req.dryRun)
			if err != nil {
				return err
			}
		}
		p, ok := index.find(name)
		if !ok {
			return fmt.Errorf("package %s not found in XBPS repositories or the source catalog", name)
		}
		selected = append(selected, searchResult{recipe: &p})
	}
	return a.installSelected(index, selected, flags)
}

func isPkgver(value string) bool {
	_, _, ok := strings.Cut(value, "_")
	return ok && command("", "xbps-uhelper", "getpkgversion", value).Run() == nil
}

func chooseBinary(name string, candidates []searchResult, noninteractive bool) (searchResult, error) {
	best := []searchResult{candidates[0]}
	for _, candidate := range candidates[1:] {
		order, err := compareVersions(strings.TrimPrefix(candidate.pkgver, name+"-"), strings.TrimPrefix(best[0].pkgver, name+"-"))
		if err != nil {
			return searchResult{}, err
		}
		switch order {
		case 1:
			best = []searchResult{candidate}
		case 0:
			best = append(best, candidate)
		}
	}
	for _, candidate := range candidates {
		if !slices.Contains(best, candidate) {
			fmt.Fprintf(os.Stderr, "vcn: %s/%s is newer than %s/%s; using the newer version.\n",
				best[0].repository, best[0].pkgver, candidate.repository, candidate.pkgver)
		}
	}
	if len(best) == 1 {
		return best[0], nil
	}
	if noninteractive || !isTerminal(os.Stdin) {
		fmt.Fprintf(os.Stderr, "vcn: %s is available from multiple repositories; using %s (configuration order).\n", best[0].pkgver, best[0].repository)
		return best[0], nil
	}
	for i, candidate := range best {
		fmt.Fprintf(os.Stderr, "%d) %s/%s\n", i+1, candidate.repository, candidate.pkgver)
	}
	for {
		fmt.Fprint(os.Stderr, "Select repository [1]: ")
		line, err := readInput()
		if err != nil {
			return searchResult{}, err
		}
		if strings.TrimSpace(line) == "" {
			return best[0], nil
		}
		selected, err := selectResults(line, best)
		if err == nil && len(selected) == 1 {
			return selected[0], nil
		}
		fmt.Fprintln(os.Stderr, "vcn: choose one repository by number")
	}
}

func compareVersions(first, second string) (int, error) {
	if first == second {
		return 0, nil
	}
	err := command("", "xbps-uhelper", "cmpver", first, second).Run()
	if err == nil {
		return 0, nil
	}
	var status *exec.ExitError
	if errors.As(err, &status) {
		switch status.ExitCode() {
		case 1:
			return 1, nil
		case 255:
			return -1, nil
		}
	}
	return 0, fmt.Errorf("compare XBPS versions %s and %s: %w", first, second, err)
}
