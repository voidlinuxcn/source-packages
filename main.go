package main

import (
	"fmt"
	"os"
	"strings"
)

const help = `vcn query -Rs TERM         Search XBPS and local-build recipes
vcn query -R NAME          Show a package
vcn install [-S] NAME      Install a package
vcn install --source NAME  Build and install the catalog recipe
vcn install -Su            Upgrade XBPS and previously installed catalog packages
vcn build NAME             Build a catalog recipe without installing
vcn sync                   Refresh the catalog`

type request struct {
	command string
	name    string
	search  bool
	sync    bool
	upgrade bool
	source  bool
}

func parse(args []string) (request, error) {
	req := request{command: args[0]}
	for _, arg := range args[1:] {
		if arg == "--source" && req.command == "install" {
			req.source = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			for _, flag := range strings.TrimPrefix(arg, "-") {
				switch {
				case req.command == "query" && flag == 'R':
				case req.command == "query" && flag == 's':
					req.search = true
				case req.command == "install" && flag == 'S':
					req.sync = true
				case req.command == "install" && flag == 'u':
					req.upgrade = true
				default:
					return req, fmt.Errorf("unsupported option %s", arg)
				}
			}
			continue
		}
		if req.name != "" {
			return req, fmt.Errorf("expected a single package or search term")
		}
		req.name = arg
	}
	switch req.command {
	case "query", "build":
		if req.name == "" {
			return req, fmt.Errorf("missing package or search term")
		}
	case "install":
		if req.upgrade && (req.name != "" || req.source) {
			return req, fmt.Errorf("-u updates the installed system and tracked recipes; supply no package name")
		}
		if !req.upgrade && req.name == "" {
			return req, fmt.Errorf("missing package name")
		}
	case "sync":
		if req.name != "" {
			return req, fmt.Errorf("sync takes no arguments")
		}
	default:
		return req, fmt.Errorf("unknown command %q", req.command)
	}
	if !req.search && req.name != "" && !validName.MatchString(req.name) {
		return req, fmt.Errorf("invalid package name %q", req.name)
	}
	return req, nil
}

func main() {
	if len(os.Args) == 1 || os.Args[1] == "--help" || os.Args[1] == "-h" {
		fmt.Println(help)
		return
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "vcn:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	req, err := parse(args)
	if err != nil {
		return err
	}
	app, err := newApp()
	if err != nil {
		return err
	}

	if req.command == "install" {
		if os.Geteuid() == 0 {
			return fmt.Errorf("run vcn as a regular user; installation uses sudo")
		}
		if req.upgrade {
			flags := "-u"
			if req.sync {
				flags = "-Su"
			}
			if err := invoke("", "sudo", "xbps-install", flags); err != nil {
				return err
			}
		} else {
			if req.sync {
				if err := invoke("", "sudo", "xbps-install", "-S"); err != nil {
					return err
				}
			}
			if !req.source && nativeExists(req.name) {
				return invoke("", "sudo", "xbps-install", req.name)
			}
		}
	}
	if req.command == "query" && !req.search && nativeExists(req.name) {
		return invoke("", "xbps-query", "-R", req.name)
	}
	index, err := app.index(req.sync || req.upgrade || req.command == "sync")
	if err != nil {
		return err
	}
	switch {
	case req.command == "sync":
		fmt.Printf("Catalog refreshed (%d recipes).\n", len(index.Packages))
	case req.command == "query" && req.search:
		if hasCommand("xbps-query") {
			// XBPS returns nonzero if the search has no matches.
			_ = invoke("", "xbps-query", "-Rs", req.name)
		}
		arch, _ := capture("", "xbps-uhelper", "arch")
		term := strings.ToLower(req.name)
		for _, p := range index.Packages {
			if strings.Contains(strings.ToLower(p.Name+" "+p.Description), term) {
				fmt.Printf("[local/%s] %s-%s %s [%s]\n", p.Provider, p.Name, p.Version, p.Description, compatibility(p, arch))
			}
		}
	case req.upgrade:
		return app.upgrade(index)
	default:
		p, ok := index.find(req.name)
		if !ok {
			return fmt.Errorf("no catalog recipe for %s", req.name)
		}
		if req.command == "query" {
			arch, _ := capture("", "xbps-uhelper", "arch")
			fmt.Printf("Name: %s\nVersion: %s\nDescription: %s\nArchitecture: %s\nCompatibility: %s\nProvider: %s\nGit: %s\nCommit: %s\n",
				p.Name, p.Version, p.Description, strings.Join(p.Arch, " "), compatibility(p, arch), p.Provider, p.Git, p.Commit)
			return nil
		}
		return app.build(index, p, req.command == "install")
	}
	return nil
}

func compatibility(p recipe, arch string) string {
	if arch == "" {
		return "local XBPS architecture unknown"
	}
	if supportsArch(p.Arch, arch) {
		return "architecture matches " + arch
	}
	return "not supported on " + arch
}
