package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const upstream = "https://github.com/void-linux/void-packages.git"

var catalogURL = "https://voidlinuxcn.github.io/source-packages/api/v1/packages.json"
var catalogCache = "packages.json"

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._-]*$`)
var validSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
var validVersion = regexp.MustCompile(`^[0-9][a-zA-Z0-9.+-]*_[0-9]+$`)

type recipe struct {
	Name        string   `json:"name"`
	Pkgbase     string   `json:"pkgbase"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Provider    string   `json:"provider"`
	Git         string   `json:"git"`
	Commit      string   `json:"commit"`
	Repository  string   `json:"repository"`
	Arch        []string `json:"arch"`
}

type catalog struct {
	Schema   int      `json:"schema"`
	Upstream string   `json:"upstream"`
	Packages []recipe `json:"packages"`
}

func decodeCatalog(data []byte) (catalog, error) {
	var c catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	if c.Schema != 1 || !validSHA.MatchString(c.Upstream) {
		return c, fmt.Errorf("invalid catalog schema or upstream commit")
	}
	names := make(map[string]bool)
	for _, p := range c.Packages {
		if !validName.MatchString(p.Name) || !validName.MatchString(p.Pkgbase) ||
			!validSHA.MatchString(p.Commit) || !validVersion.MatchString(p.Version) || names[p.Name] {
			return c, fmt.Errorf("invalid catalog entry %q", p.Name)
		}
		if !validRecipeOrigin(p, c.Upstream) {
			return c, fmt.Errorf("unexpected provider or Git URL for %s", p.Name)
		}
		if p.Repository != "" && !validName.MatchString(p.Repository) {
			return c, fmt.Errorf("invalid XBPS repository for %s", p.Name)
		}
		names[p.Name] = true
	}
	return c, nil
}

func validRecipeOrigin(p recipe, upstreamCommit string) bool {
	switch p.Provider {
	case "official":
		return p.Git == upstream && p.Commit == upstreamCommit
	case "community":
		repository := "/voidlinuxcn/pkg-" + p.Pkgbase + ".git"
		return p.Git == "https://github.com"+repository || p.Git == "https://gitlab.com"+repository
	default:
		return false
	}
}

func (c catalog) find(name string) (recipe, bool) {
	for _, p := range c.Packages {
		if p.Name == name {
			return p, true
		}
	}
	return recipe{}, false
}

type app struct{ cache, state string }

func newApp() (app, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return app{}, err
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return app{}, err
		}
		state = filepath.Join(home, ".local", "state")
	}
	return app{filepath.Join(cache, "vcn"), filepath.Join(state, "vcn")}, nil
}

func (a app) index(refresh bool) (catalog, error) {
	if path := os.Getenv("VCN_INDEX_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return catalog{}, err
		}
		return decodeCatalog(data)
	}
	if err := os.MkdirAll(a.cache, 0700); err != nil {
		return catalog{}, err
	}
	path := filepath.Join(a.cache, catalogCache)
	var cached catalog
	if !refresh {
		if data, err := os.ReadFile(path); err == nil {
			cached, err = decodeCatalog(data)
			if err != nil {
				cached = catalog{}
			} else if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < 6*time.Hour {
				return cached, nil
			}
		}
	}
	data, err := downloadCatalog()
	var current catalog
	if err == nil {
		current, err = decodeCatalog(data)
	}
	if err != nil {
		if cached.Schema != 0 {
			fmt.Fprintf(os.Stderr, "vcn: catalog refresh failed; using cached recipes: %v\n", err)
			return cached, nil
		}
		return current, err
	}
	return current, writeFile(path, data)
}

func downloadCatalog() ([]byte, error) {
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Get(catalogURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func writeFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".vcn-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
