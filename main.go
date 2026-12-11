package main

import (
	"fmt"
	"os"
	"strings"
)

var version = "development"

const help = `vcn TERM                              Search and select packages to install
vcn search TERM                       Search XBPS repositories and local-build recipes
vcn show [--source] NAME              Show a binary package or local-build recipe
vcn query [XBPS options]              Run xbps-query (e.g. -s, -Rs, -R, -L)
vcn install [-Snyf] NAME...            Install packages
vcn install [-Snyf] --source NAME...   Build and install catalog recipes
vcn install [-Snyf] -u                Upgrade XBPS and tracked recipes
vcn install --repository URL NAME...  Use XBPS repository selection
vcn remove [XBPS options] NAME...      Run xbps-remove
vcn build NAME                        Build a catalog recipe without installing
vcn sync                              Refresh the source catalog
vcn --version                         Show the vcn version`

type request struct {
	command string
	name    string
	args    []string
	install installRequest
}

func parse(args []string) (request, error) {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		return request{command: "help"}, nil
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-V") {
		return request{command: "version"}, nil
	}
	req := request{command: args[0], args: args[1:]}
	switch req.command {
	case "install":
		if len(req.args) == 1 && (req.args[0] == "-h" || req.args[0] == "--help") {
			req.command = "help"
			return req, nil
		}
		var err error
		req.install, err = parseInstall(req.args)
		return req, err
	case "query", "remove":
		return req, nil
	case "sync":
		if len(req.args) != 0 {
			return req, fmt.Errorf("sync takes no arguments")
		}
	case "show", "search", "build":
		if len(req.args) == 1 && (req.args[0] == "-h" || req.args[0] == "--help") {
			req.command = "help"
			return req, nil
		}
		if req.command == "show" && len(req.args) == 2 && req.args[0] == "--source" {
			req.install.source = true
			req.args = req.args[1:]
		}
		if len(req.args) != 1 || req.args[0] == "" {
			return req, fmt.Errorf("%s requires one package name or search term", req.command)
		}
		req.name = req.args[0]
		if req.command != "search" && !validName.MatchString(req.name) {
			return req, fmt.Errorf("invalid package name %q", req.name)
		}
	default:
		if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
			return req, fmt.Errorf("expected a single search term or a command")
		}
		req.command, req.name = "select", args[0]
	}
	return req, nil
}

func main() {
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
	switch req.command {
	case "help":
		fmt.Println(help)
		return nil
	case "version":
		fmt.Println("vcn", version)
		return nil
	case "query":
		return invoke("", "xbps-query", req.args...)
	case "remove":
		return invokeXBPS("xbps-remove", req.args...)
	case "show":
		if !req.install.source && nativeExists(req.name) {
			return invoke("", "xbps-query", "-R", "--", req.name)
		}
	}
	app, err := newApp()
	if err != nil {
		return err
	}
	switch req.command {
	case "install":
		return app.install(req.install)
	case "search", "select":
		return app.searchPackages(req.name, req.command == "select")
	}
	index, err := app.index(req.command == "sync")
	if err != nil {
		return err
	}
	if req.command == "sync" {
		fmt.Printf("Catalog refreshed (%d recipes).\n", len(index.Packages))
		return nil
	}
	p, ok := index.find(req.name)
	if !ok {
		return fmt.Errorf("no catalog recipe for %s", req.name)
	}
	if req.command == "show" {
		arch, _ := capture("", "xbps-uhelper", "arch")
		fmt.Printf("Name: %s\nVersion: %s\nDescription: %s\nArchitecture: %s\nCompatibility: %s\nProvider: %s\nGit: %s\nCommit: %s\n",
			p.Name, p.Version, p.Description, strings.Join(p.Arch, " "), compatibility(p, arch), p.Provider, p.Git, p.Commit)
		return nil
	}
	return app.build(index, p, false, nil)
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
